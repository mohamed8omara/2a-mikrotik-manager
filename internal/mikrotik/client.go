package mikrotik

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds everything needed to reach the router over api-ssl.
type Config struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
	// CAFile is a PEM file holding the router's certificate or the CA that
	// signed it. Preferred: the client verifies the chain properly.
	CAFile string `json:"ca_file"`
	// FingerprintSHA256 pins the certificate by SHA-256 fingerprint instead of
	// a CA file. The connection is refused if it does not match.
	FingerprintSHA256 string `json:"fingerprint_sha256"`
	// ServerName overrides the name checked against the certificate.
	ServerName string `json:"server_name"`
	TimeoutSec int    `json:"timeout_sec"`
}

func (c Config) port() int {
	if c.Port == 0 {
		return 8729
	}
	return c.Port
}

func (c Config) timeout() time.Duration {
	if c.TimeoutSec <= 0 {
		return 10 * time.Second
	}
	return time.Duration(c.TimeoutSec) * time.Second
}

func (c Config) address() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.port()))
}

// VerifyError is returned when the certificate setup is incomplete or fails.
var ErrNoVerification = errors.New("لا يوجد إعداد للتحقق من شهادة الراوتر: حدد ملف CA أو بصمة الشهادة")

func normalizeFingerprint(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, ":", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// buildTLS builds a verifying TLS configuration. There is deliberately no
// "skip verification" switch: either a CA file or a pinned fingerprint is
// required.
func buildTLS(c Config) (*tls.Config, string, error) {
	if c.CAFile != "" {
		pem, err := os.ReadFile(c.CAFile)
		if err != nil {
			return nil, "", fmt.Errorf("قراءة ملف الشهادة: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, "", fmt.Errorf("ملف الشهادة لا يحتوي شهادة صالحة: %s", c.CAFile)
		}
		name := c.ServerName
		if name == "" {
			name = c.Host
		}
		return &tls.Config{
			RootCAs:    pool,
			ServerName: name,
			MinVersion: tls.VersionTLS12,
		}, "شهادة موثقة من ملف CA", nil
	}
	if fp := normalizeFingerprint(c.FingerprintSHA256); fp != "" {
		if len(fp) != 64 {
			return nil, "", fmt.Errorf("بصمة الشهادة لازم تكون 64 حرف hex (SHA-256)")
		}
		return &tls.Config{
			MinVersion: tls.VersionTLS12,
			// The chain is not checked against public roots because the router
			// uses its own certificate; the exact certificate is pinned below.
			InsecureSkipVerify: true,
			VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
				if len(raw) == 0 {
					return errors.New("الراوتر لم يرسل شهادة")
				}
				sum := sha256.Sum256(raw[0])
				got := hex.EncodeToString(sum[:])
				if got != fp {
					return fmt.Errorf("بصمة شهادة الراوتر لا تطابق المحفوظة (المتوقع %s، وصل %s)", fp[:12]+"…", got[:12]+"…")
				}
				return nil
			},
		}, "بصمة الشهادة مطابقة (SHA-256)", nil
	}
	return nil, "", ErrNoVerification
}

// Client talks to RouterOS 6 over the binary API on api-ssl (8729).
type Client struct {
	cfg      Config
	conn     net.Conn
	rd       *bufio.Reader
	info     *Info
	verified string
}

// Dial connects, verifies the certificate, logs in, and reads the device info.
func Dial(ctx context.Context, c Config) (*Client, error) {
	if c.Host == "" {
		return nil, errors.New("عنوان الراوتر غير محدد")
	}
	tlsCfg, verified, err := buildTLS(c)
	if err != nil {
		return nil, err
	}
	d := &net.Dialer{Timeout: c.timeout()}
	conn, err := tls.DialWithDialer(d, "tcp", c.address(), tlsCfg)
	if err != nil {
		return nil, fmt.Errorf("فشل الاتصال بـ %s: %s", c.address(), DescribeTLSFailure(err))
	}
	cl := &Client{cfg: c, conn: conn, rd: bufio.NewReader(conn), verified: verified}
	if err := cl.login(); err != nil {
		conn.Close()
		return nil, err
	}
	info, err := cl.readInfo(ctx)
	if err != nil {
		conn.Close()
		return nil, err
	}
	cl.info = info
	return cl, nil
}

func (c *Client) setDeadline() {
	c.conn.SetDeadline(time.Now().Add(c.cfg.timeout()))
}

func (c *Client) send(words ...string) error {
	c.setDeadline()
	return writeSentence(c.conn, words...)
}

// readReply reads sentences until a terminating one arrives.
func (c *Client) readReply() (Reply, error) {
	c.setDeadline()
	var all []string
	for {
		words, err := readSentence(c.rd)
		if err != nil {
			return Reply{}, err
		}
		if len(words) == 0 {
			continue
		}
		all = append(all, words...)
		last := words[len(words)-1]
		if last == "!done" || last == "!trap" || last == "!fatal" {
			return decodeReply(all), nil
		}
	}
}

func (c *Client) login() error {
	if err := c.send("/login", "=name="+c.cfg.User, "=password="+c.cfg.Password); err != nil {
		return err
	}
	rep, err := c.readReply()
	if err != nil {
		return err
	}
	if rep.Trap || rep.Fatal {
		return fmt.Errorf("رفض الراوتر تسجيل الدخول: %s", trapMessage(rep))
	}
	if ch := rep.Attributes["ret"]; ch != "" {
		// RouterOS older than 6.43: challenge/response login.
		resp, err := loginResponse(c.cfg.Password, ch)
		if err != nil {
			return err
		}
		if err := c.send("/login", "=name="+c.cfg.User, "=response="+resp); err != nil {
			return err
		}
		rep, err = c.readReply()
		if err != nil {
			return err
		}
		if rep.Trap || rep.Fatal {
			return fmt.Errorf("رفض الراوتر تسجيل الدخول (challenge): %s", trapMessage(rep))
		}
	}
	return nil
}

func trapMessage(rep Reply) string {
	msg := rep.Attributes["message"]
	if msg == "" {
		msg = "سبب غير معروف"
	}
	return msg
}

// run executes one command and returns the reply.
func (c *Client) run(words ...string) (Reply, error) {
	if err := c.send(words...); err != nil {
		return Reply{}, err
	}
	return c.readReply()
}

func (c *Client) Mode() string { return "router" }

func (c *Client) Close() error {
	if c.conn != nil {
		_ = c.send("/quit")
		return c.conn.Close()
	}
	return nil
}

func (c *Client) readInfo(ctx context.Context) (*Info, error) {
	info := &Info{
		Mode:       "router",
		Transport:  fmt.Sprintf("api-ssl :%d", c.cfg.port()),
		VerifiedBy: c.verified,
		Address:    c.cfg.address(),
	}
	if rep, err := c.run("/system/identity/print"); err == nil && len(rep.Records) > 0 {
		info.Identity = rep.Records[0]["name"]
	}
	if rep, err := c.run("/system/resource/print"); err == nil && len(rep.Records) > 0 {
		info.Version = rep.Records[0]["version"]
		info.BoardName = rep.Records[0]["board-name"]
		info.Uptime = rep.Records[0]["uptime"]
	}
	if rep, err := c.run("/ip/hotspot/user/print"); err == nil {
		info.HotspotUsers = len(rep.Records)
	}
	return info, nil
}

func (c *Client) Test(ctx context.Context) (*Info, error) {
	info, err := c.readInfo(ctx)
	if err != nil {
		return nil, err
	}
	c.info = info
	return info, nil
}

func (c *Client) EnsureProfile(ctx context.Context, name, rateLimit string) error {
	rep, err := c.run("/ip/hotspot/user/profile/print", "?name="+name)
	if err != nil {
		return err
	}
	if len(rep.Records) == 0 {
		words := []string{"/ip/hotspot/user/profile/add", "=name=" + name, "=shared-users=1"}
		if rateLimit != "" {
			words = append(words, "=rate-limit="+rateLimit)
		}
		r, err := c.run(words...)
		if err != nil {
			return err
		}
		if r.Trap {
			return fmt.Errorf("إنشاء البروفايل %s: %s", name, trapMessage(r))
		}
		return nil
	}
	if rateLimit != "" {
		r, err := c.run("/ip/hotspot/user/profile/set", "=.id="+rep.Records[0][".id"], "=rate-limit="+rateLimit, "=shared-users=1")
		if err != nil {
			return err
		}
		if r.Trap {
			return fmt.Errorf("تحديث البروفايل %s: %s", name, trapMessage(r))
		}
	}
	return nil
}

func (c *Client) AddUser(ctx context.Context, u HotspotUser) error {
	words := []string{
		"/ip/hotspot/user/add",
		"=name=" + u.Name,
		"=password=" + u.Password,
		"=profile=" + u.Profile,
	}
	if u.LimitBytesTotal > 0 {
		words = append(words, "=limit-bytes-total="+strconv.FormatInt(u.LimitBytesTotal, 10))
	}
	if u.LimitUptime != "" {
		words = append(words, "=limit-uptime="+u.LimitUptime)
	}
	if u.Comment != "" {
		words = append(words, "=comment="+u.Comment)
	}
	rep, err := c.run(words...)
	if err != nil {
		return err
	}
	if rep.Trap || rep.Fatal {
		return fmt.Errorf("كتابة الكارت %s على الراوتر: %s", u.Name, trapMessage(rep))
	}
	return nil
}

func (c *Client) ListUsers(ctx context.Context) ([]HotspotUser, error) {
	rep, err := c.run("/ip/hotspot/user/print")
	if err != nil {
		return nil, err
	}
	if rep.Trap {
		return nil, fmt.Errorf("قراءة الكروت من الراوتر: %s", trapMessage(rep))
	}
	out := make([]HotspotUser, 0, len(rep.Records))
	for _, r := range rep.Records {
		bytesTotal, _ := strconv.ParseInt(r["limit-bytes-total"], 10, 64)
		in, _ := strconv.ParseInt(r["bytes-in"], 10, 64)
		outBytes, _ := strconv.ParseInt(r["bytes-out"], 10, 64)
		out = append(out, HotspotUser{
			Name:            r["name"],
			Password:        r["password"],
			Profile:         r["profile"],
			LimitBytesTotal: bytesTotal,
			LimitUptime:     r["limit-uptime"],
			Comment:         r["comment"],
			Disabled:        r["disabled"] == "true",
			BytesIn:         in,
			BytesOut:        outBytes,
			Uptime:          r["uptime"],
		})
	}
	return out, nil
}

func (c *Client) findUserID(name string) (string, error) {
	rep, err := c.run("/ip/hotspot/user/print", "?name="+name)
	if err != nil {
		return "", err
	}
	if len(rep.Records) == 0 {
		return "", fmt.Errorf("الكارت %s غير موجود على الراوتر", name)
	}
	return rep.Records[0][".id"], nil
}

func (c *Client) RemoveUser(ctx context.Context, name string) error {
	id, err := c.findUserID(name)
	if err != nil {
		return err
	}
	rep, err := c.run("/ip/hotspot/user/remove", "=.id="+id)
	if err != nil {
		return err
	}
	if rep.Trap {
		return fmt.Errorf("حذف الكارت %s: %s", name, trapMessage(rep))
	}
	return nil
}

func (c *Client) SetUserDisabled(ctx context.Context, name string, disabled bool) error {
	id, err := c.findUserID(name)
	if err != nil {
		return err
	}
	v := "false"
	if disabled {
		v = "true"
	}
	rep, err := c.run("/ip/hotspot/user/set", "=.id="+id, "=disabled="+v)
	if err != nil {
		return err
	}
	if rep.Trap {
		return fmt.Errorf("تعديل الكارت %s: %s", name, trapMessage(rep))
	}
	return nil
}

// SetUserLimits rewrites the hard limits of one card (used when extending it).
func (c *Client) SetUserLimits(ctx context.Context, name string, limitBytes int64, limitUptime string) error {
	id, err := c.findUserID(name)
	if err != nil {
		return err
	}
	words := []string{"/ip/hotspot/user/set", "=.id=" + id}
	if limitBytes > 0 {
		words = append(words, "=limit-bytes-total="+strconv.FormatInt(limitBytes, 10))
	}
	if limitUptime != "" {
		words = append(words, "=limit-uptime="+limitUptime)
	}
	rep, err := c.run(words...)
	if err != nil {
		return err
	}
	if rep.Trap {
		return fmt.Errorf("تعديل حدود الكارت %s: %s", name, trapMessage(rep))
	}
	return nil
}

func (c *Client) ActiveSessions(ctx context.Context) ([]ActiveSession, error) {
	rep, err := c.run("/ip/hotspot/active/print")
	if err != nil {
		return nil, err
	}
	if rep.Trap {
		return nil, fmt.Errorf("قراءة المتصلين: %s", trapMessage(rep))
	}
	out := make([]ActiveSession, 0, len(rep.Records))
	for _, r := range rep.Records {
		in, _ := strconv.ParseInt(r["bytes-in"], 10, 64)
		o, _ := strconv.ParseInt(r["bytes-out"], 10, 64)
		out = append(out, ActiveSession{
			User:     r["user"],
			Address:  r["address"],
			MAC:      r["mac-address"],
			Uptime:   r["uptime"],
			BytesIn:  in,
			BytesOut: o,
			Profile:  r["profile"],
		})
	}
	return out, nil
}
