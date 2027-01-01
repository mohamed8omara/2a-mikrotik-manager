// Package discovery finds MikroTik routers on the network the laptop is on.
//
// Two independent ways are used, because either one alone misses common cases:
//
//   - MNDP (MikroTik Neighbor Discovery Protocol) on UDP 5678: the same
//     protocol WinBox uses. It only crosses one layer-2 segment, and only when
//     the router has discovery enabled and the firewall lets the broadcast in.
//   - A short TCP sweep of this machine's own /24 on the MikroTik ports
//     (8291 WinBox, 8729 api-ssl, 8728 api). This still works when MNDP is off,
//     but it never leaves the local subnet.
//
// Neither method can find a router on a different network (for example a router
// on 192.168.88.1 while the laptop is on the shop network 192.168.1.x). For that
// the user has to type the address; SubnetHint explains it in that case.
package discovery

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MNDPPort is the UDP port MikroTik's discovery protocol answers on.
const MNDPPort = 5678

// Ports we treat as a sign of a MikroTik device during the TCP sweep.
var sweepPorts = []int{8291, 8729, 8728}

// Device is one router found on the network.
type Device struct {
	Address     string `json:"address"`
	MAC         string `json:"mac"`
	Identity    string `json:"identity"`
	Version     string `json:"version"`
	Board       string `json:"board"`
	Platform    string `json:"platform"`
	Uptime      string `json:"uptime"`
	Source      string `json:"source"` // "mndp" or "port"
	OpenPorts   []int  `json:"open_ports,omitempty"`
	Fingerprint string `json:"fingerprint_sha256,omitempty"`
	CertSubject string `json:"certificate_subject,omitempty"`
	// Current marks the address the program is configured to use right now.
	Current bool `json:"current"`
	// Saved marks the address the user connected to last time. It is tried
	// before anything else, and it may well sit on another subnet.
	Saved bool `json:"saved"`
}

// Local is one IPv4 network this machine is connected to.
type Local struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Mask      string `json:"mask"`
	Network   string `json:"network"`
	Broadcast string `json:"broadcast"`
}

// Result is what the search screen shows.
type Result struct {
	Devices    []Device `json:"devices"`
	Local      []Local  `json:"local"`
	Note       string   `json:"note"`
	Scanned    int      `json:"scanned_hosts"`
	DurationMS int64    `json:"duration_ms"`
}

// LocalIPv4 lists the IPv4 networks this machine is on.
func LocalIPv4() []Local {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []Local
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil {
				continue
			}
			ones, bits := ipnet.Mask.Size()
			if bits != 32 || ones == 0 {
				continue
			}
			base := ip4.Mask(ipnet.Mask)
			out = append(out, Local{
				Name:      ifc.Name,
				Address:   ip4.String(),
				Mask:      net.IP(ipnet.Mask).String(),
				Network:   (&net.IPNet{IP: base, Mask: ipnet.Mask}).String(),
				Broadcast: broadcast(base, ipnet.Mask).String(),
			})
		}
	}
	return out
}

func broadcast(netIP net.IP, mask net.IPMask) net.IP {
	ip := binary.BigEndian.Uint32(netIP.To4())
	m := binary.BigEndian.Uint32(mask)
	out := make(net.IP, 4)
	binary.BigEndian.PutUint32(out, ip|^m)
	return out
}

// Discover looks for routers for at most budget. MNDP runs first, then the TCP
// sweep fills in devices whose MNDP did not answer.
func Discover(ctx context.Context, budget time.Duration, known ...string) Result {
	start := time.Now()
	if budget <= 0 {
		budget = 6 * time.Second
	}
	locals := LocalIPv4()
	res := Result{Local: locals, Devices: []Device{}}

	seen := map[string]bool{}
	add := func(d Device) {
		key := d.MAC
		if key == "" {
			key = d.Address
		}
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		res.Devices = append(res.Devices, d)
	}

	// The address the user already uses comes first: it is often on another
	// subnet (a router on 5.5.5.1 while the laptop is on 192.168.1.x), where
	// neither broadcast nor the /24 sweep can reach it.
	for _, k := range known {
		k = strings.TrimSpace(k)
		if k == "" || ctx.Err() != nil {
			continue
		}
		if d := probeHost(ctx, k, 1200*time.Millisecond); d != nil {
			d.Saved = true
			add(*d)
		}
	}

	mndpBudget := budget / 2
	if mndpBudget < 2*time.Second {
		mndpBudget = 2 * time.Second
	}
	if mndpBudget > 4*time.Second {
		mndpBudget = 4 * time.Second
	}
	if ctx.Err() == nil {
		for _, d := range mndp(mndpBudget, locals) {
			add(d)
		}
	}

	if left := budget - time.Since(start); left > 700*time.Millisecond && ctx.Err() == nil {
		hosts, devs := sweep(ctx, locals, left)
		res.Scanned = hosts
		for _, d := range devs {
			add(d)
		}
	}

	sort.Slice(res.Devices, func(i, j int) bool {
		return lessIP(res.Devices[i].Address, res.Devices[j].Address)
	})
	if len(res.Devices) == 0 {
		res.Note = emptyNote(locals)
		for _, k := range known {
			if strings.TrimSpace(k) != "" {
				res.Note = "آخر عنوان استخدمته (" + strings.TrimSpace(k) + ") مردّش، ومفيش راوتر تاني على " +
					strings.Join(networks(locals), " و ") + ". اتأكد إن الراوتر شغال وإن اللابتوب على شبكته، أو اكتب العنوان تحت."
				break
			}
		}
	}
	res.DurationMS = time.Since(start).Milliseconds()
	return res
}

func lessIP(a, b string) bool {
	ia, ib := net.ParseIP(a).To4(), net.ParseIP(b).To4()
	if ia == nil || ib == nil {
		return a < b
	}
	return binary.BigEndian.Uint32(ia) < binary.BigEndian.Uint32(ib)
}

func networks(locals []Local) []string {
	out := make([]string, 0, len(locals))
	for _, l := range locals {
		out = append(out, l.Network)
	}
	return out
}

func emptyNote(locals []Local) string {
	if len(locals) == 0 {
		return "اللابتوب مش متصل بأي شبكة. وصّل كابل الشبكة أو الواي فاي الأول، وبعدين دوّر تاني."
	}
	nets := make([]string, 0, len(locals))
	for _, l := range locals {
		nets = append(nets, l.Network)
	}
	return "مفيش راوتر رد على " + strings.Join(nets, " و ") + ". " +
		"أشهر سبب: الراوتر على شبكة تانية غير شبكة اللابتوب (مثلًا الراوتر 192.168.88.1 واللابتوب على شبكة المحل) — " +
		"في الحالة دي البحث مش هيلاقيه، واكتب عنوان الراوتر في خانة «عنوان الراوتر» تحت. " +
		"ولو اللابتوب والراوتر على نفس الشبكة ومفيش نتيجة: اتأكد إن MNDP شغّال على الراوتر وإن عزل الأجهزة (AP isolation) مقفول."
}

type mndpConn struct {
	conn  *net.UDPConn
	local *Local
}

// mndp broadcasts a discovery request on every interface and collects the
// answers for the given window.
func mndp(budget time.Duration, locals []Local) []Device {
	deadline := time.Now().Add(budget)
	var conns []mndpConn
	for i := range locals {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(locals[i].Address), Port: 0})
		if err != nil {
			continue
		}
		conns = append(conns, mndpConn{conn: c, local: &locals[i]})
	}
	if len(conns) == 0 {
		if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0}); err == nil {
			conns = append(conns, mndpConn{conn: c})
		}
	}
	if len(conns) == 0 {
		return nil
	}

	req := []byte{0, 0, 0, 0} // MNDP request
	for _, cc := range conns {
		targets := []string{"255.255.255.255:5678"}
		if cc.local != nil && cc.local.Broadcast != "" && cc.local.Broadcast != "255.255.255.255" {
			targets = append(targets, net.JoinHostPort(cc.local.Broadcast, strconv.Itoa(MNDPPort)))
		}
		for _, t := range targets {
			addr, err := net.ResolveUDPAddr("udp4", t)
			if err != nil {
				continue
			}
			_, _ = cc.conn.WriteToUDP(req, addr)
		}
	}

	ch := make(chan Device, 64)
	var wg sync.WaitGroup
	for _, cc := range conns {
		wg.Add(1)
		go func(c *net.UDPConn) {
			defer wg.Done()
			buf := make([]byte, 4096)
			for {
				_ = c.SetReadDeadline(deadline)
				n, src, err := c.ReadFromUDP(buf)
				if err != nil {
					return
				}
				d, ok := parseMNDP(buf[:n])
				if !ok {
					continue
				}
				if d.Address == "" && src != nil {
					d.Address = src.IP.String()
				}
				d.Source = "mndp"
				ch <- d
			}
		}(cc.conn)
	}
	go func() {
		wg.Wait()
		close(ch)
	}()

	var out []Device
	seen := map[string]bool{}
	for d := range ch {
		key := d.MAC
		if key == "" {
			key = d.Address
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	for _, cc := range conns {
		_ = cc.conn.Close()
	}
	return out
}

// parseMNDP decodes one MNDP packet: a 4-byte header followed by TLVs
// (type uint16 LE, length uint16 LE, value).
func parseMNDP(b []byte) (Device, bool) {
	if len(b) < 8 {
		return Device{}, false
	}
	var d Device
	tlvs := 0
	for i := 4; i+4 <= len(b); {
		t := int(binary.LittleEndian.Uint16(b[i:]))
		l := int(binary.LittleEndian.Uint16(b[i+2:]))
		i += 4
		if l < 0 || i+l > len(b) {
			break
		}
		v := b[i : i+l]
		i += l
		tlvs++
		switch t {
		case 1: // MAC address
			if l == 6 {
				d.MAC = net.HardwareAddr(v).String()
			}
		case 5: // identity
			d.Identity = cleanText(v)
		case 6: // RouterOS version
			d.Version = cleanText(v)
		case 7: // platform
			d.Platform = cleanText(v)
		case 8: // uptime, uint32 seconds
			if l == 4 {
				d.Uptime = formatUptime(time.Duration(binary.LittleEndian.Uint32(v)) * time.Second)
			}
		case 11: // board name
			d.Board = cleanText(v)
		case 17: // IPv4 address(es)
			if l >= 4 && l%4 == 0 {
				for j := 0; j+4 <= l; j += 4 {
					ip := net.IP(v[j : j+4])
					if !ip.IsUnspecified() {
						d.Address = ip.String()
					}
				}
			}
		}
	}
	if tlvs == 0 {
		return Device{}, false
	}
	if d.Identity == "" && d.Version == "" && d.MAC == "" && d.Board == "" {
		return Device{}, false
	}
	return d, true
}

func cleanText(v []byte) string {
	return strings.TrimSpace(strings.Trim(string(v), "\x00"))
}

func formatUptime(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%d يوم %d ساعة", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d ساعة %d دقيقة", hours, mins)
	default:
		return fmt.Sprintf("%d دقيقة", mins)
	}
}

// sweep dials every host on this machine's own /24 on the MikroTik ports.
func sweep(ctx context.Context, locals []Local, budget time.Duration) (int, []Device) {
	var hosts []string
	seen := map[string]bool{}
	for _, l := range locals {
		ip := net.ParseIP(l.Address).To4()
		mask := net.IPMask(net.ParseIP(l.Mask).To4())
		if ip == nil || mask == nil {
			continue
		}
		ones, bits := mask.Size()
		if bits != 32 || ones < 24 {
			continue // only /24 or narrower: keeps the sweep under a second
		}
		base := binary.BigEndian.Uint32(ip.Mask(mask))
		size := uint32(1) << uint(32-ones)
		for i := uint32(1); i+1 < size; i++ {
			b := make(net.IP, 4)
			binary.BigEndian.PutUint32(b, base+i)
			s := b.String()
			if s == l.Address || seen[s] {
				continue
			}
			seen[s] = true
			hosts = append(hosts, s)
		}
	}
	if len(hosts) == 0 {
		return 0, nil
	}

	timeout := 400 * time.Millisecond
	if budget < 2*time.Second {
		timeout = 250 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	var mu sync.Mutex
	var found []Device
	sem := make(chan struct{}, 96)
	var wg sync.WaitGroup
	for _, h := range hosts {
		wg.Add(1)
		sem <- struct{}{}
		go func(h string) {
			defer wg.Done()
			defer func() { <-sem }()
			if d := probeHost(ctx, h, timeout); d != nil {
				mu.Lock()
				found = append(found, *d)
				mu.Unlock()
			}
		}(h)
	}
	wg.Wait()
	return len(hosts), found
}

func probeHost(ctx context.Context, ip string, timeout time.Duration) *Device {
	dialer := &net.Dialer{Timeout: timeout}
	var open []int
	for _, p := range sweepPorts {
		c, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(p)))
		if err != nil {
			continue
		}
		_ = c.Close()
		open = append(open, p)
	}
	if len(open) == 0 {
		return nil
	}
	dev := &Device{Address: ip, OpenPorts: open, Source: "port"}
	if hasPort(open, 8729) {
		if fp, subj := readCert(ctx, ip, timeout); fp != "" {
			dev.Fingerprint = fp
			dev.CertSubject = subj
		}
	}
	return dev
}

func hasPort(ports []int, p int) bool {
	for _, v := range ports {
		if v == p {
			return true
		}
	}
	return false
}

// readCert reads the certificate api-ssl presents, without trusting it and
// without sending any credentials. It is only used to show the fingerprint.
func readCert(ctx context.Context, ip string, timeout time.Duration) (string, string) {
	var leaf *x509.Certificate
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS10,
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) > 0 {
				if crt, err := x509.ParseCertificate(raw[0]); err == nil {
					leaf = crt
				}
			}
			return nil
		},
	}
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := tls.DialWithDialer(dialer, "tcp", net.JoinHostPort(ip, "8729"), cfg)
	if err != nil {
		return "", ""
	}
	defer conn.Close()
	if leaf == nil {
		if st := conn.ConnectionState(); len(st.PeerCertificates) > 0 {
			leaf = st.PeerCertificates[0]
		}
	}
	if leaf == nil {
		return "", ""
	}
	sum := sha256.Sum256(leaf.Raw)
	return hex.EncodeToString(sum[:]), leaf.Subject.CommonName
}

// SubnetHint returns an explanation when host is outside every network this
// machine is on, and "" when the address is local (or unreadable).
func SubnetHint(host string) string {
	host = strings.TrimSpace(host)
	ip := net.ParseIP(host).To4()
	if ip == nil {
		return ""
	}
	locals := LocalIPv4()
	if len(locals) == 0 {
		return "اللابتوب مش متصل بأي شبكة — وصّل الكابل أو الواي فاي"
	}
	for _, l := range locals {
		lip := net.ParseIP(l.Address).To4()
		mask := net.IPMask(net.ParseIP(l.Mask).To4())
		if lip == nil || mask == nil {
			continue
		}
		if ip.Mask(mask).Equal(lip.Mask(mask)) {
			return ""
		}
	}
	nets := make([]string, 0, len(locals))
	for _, l := range locals {
		nets = append(nets, l.Network)
	}
	return "اللابتوب على " + strings.Join(nets, " و ") + " والراوتر " + host +
		" برّه الشبكة دي — إما توصّل اللابتوب على شبكة الراوتر، أو تكتب عنوان الراوتر الصح"
}
