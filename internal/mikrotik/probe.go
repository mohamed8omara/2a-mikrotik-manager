package mikrotik

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"time"
)

// CertInfo is what the router presents on api-ssl, read without sending any
// credentials and without trusting it yet.
type CertInfo struct {
	FingerprintSHA256 string   `json:"fingerprint_sha256"`
	Subject           string   `json:"subject"`
	Issuer            string   `json:"issuer"`
	NotBefore         string   `json:"not_before"`
	NotAfter          string   `json:"not_after"`
	DNSNames          []string `json:"dns_names"`
	IPAddresses       []string `json:"ip_addresses"`
	TLSVersion        string   `json:"tls_version"`
	Cipher            string   `json:"cipher"`
	SelfSigned        bool     `json:"self_signed"`
	Warnings          []string `json:"warnings"`
	Address           string   `json:"address"`
}

// Probe opens a TLS handshake to api-ssl and returns the certificate the device
// presents. It deliberately does not log in, so it can be used to check a new
// or unfamiliar router (including a clone) before anything is trusted or
// written.
func Probe(ctx context.Context, c Config) (*CertInfo, error) {
	if c.Host == "" {
		return nil, fmt.Errorf("عنوان الراوتر غير محدد")
	}
	var leaf *x509.Certificate
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS10, // probing must work even on an old build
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
	d := &net.Dialer{Timeout: c.timeout()}
	conn, err := tls.DialWithDialer(d, "tcp", c.address(), cfg)
	if err != nil {
		return nil, fmt.Errorf("فشل الاتصال بـ %s: %w", c.address(), err)
	}
	defer conn.Close()
	st := conn.ConnectionState()
	if leaf == nil && len(st.PeerCertificates) > 0 {
		leaf = st.PeerCertificates[0]
	}
	if leaf == nil {
		return nil, fmt.Errorf("الراوتر فتح الاتصال بس مفيش شهادة — تأكد إن api-ssl متظبط على شهادة")
	}
	sum := sha256.Sum256(leaf.Raw)
	info := &CertInfo{
		FingerprintSHA256: hex.EncodeToString(sum[:]),
		Subject:           leaf.Subject.String(),
		Issuer:            leaf.Issuer.String(),
		NotBefore:         leaf.NotBefore.Format("2006-01-02 15:04"),
		NotAfter:          leaf.NotAfter.Format("2006-01-02 15:04"),
		DNSNames:          leaf.DNSNames,
		TLSVersion:        tlsVersionName(st.Version),
		Cipher:            tls.CipherSuiteName(st.CipherSuite),
		Address:           c.address(),
	}
	for _, ip := range leaf.IPAddresses {
		info.IPAddresses = append(info.IPAddresses, ip.String())
	}
	info.SelfSigned = leaf.Issuer.String() == leaf.Subject.String()

	now := time.Now()
	switch {
	case now.After(leaf.NotAfter):
		info.Warnings = append(info.Warnings,
			"تاريخ الشهادة منتهي حسب ساعة اللاب. غالبًا ساعة الراوتر غلط — استخدم البصمة بدل ملف CA، وظبط وقت الراوتر.")
	case now.Before(leaf.NotBefore):
		info.Warnings = append(info.Warnings,
			"الشهادة لسه ما بدأتش حسب ساعة اللاب. غالبًا ساعة الراوتر أو اللاب مش مضبوطة — استخدم البصمة بدل ملف CA.")
	}
	if st.Version < tls.VersionTLS12 {
		info.Warnings = append(info.Warnings, fmt.Sprintf(
			"الراوتر اتفق على %s، والبرنامج بيطلب TLS 1.2 على الأقل في الاتصال العادي. حدّث RouterOS أو غيّر إعداد الشهادة.",
			tlsVersionName(st.Version)))
	}
	if info.SelfSigned {
		info.Warnings = append(info.Warnings,
			"الشهادة موقّعة من الراوتر نفسه. ينفع تحطها كملف CA، أو تعتمد البصمة — البصمة مش بتتأثر بساعة الراوتر.")
	}
	return info, nil
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	}
	return fmt.Sprintf("0x%04x", v)
}

// DescribeTLSFailure turns a handshake error into an actionable sentence.
func DescribeTLSFailure(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "protocol version"):
		return "الراوتر رفض إصدار TLS المطلوب. البرنامج بيكلم api-ssl بـ TLS 1.2 على الأقل — حدّث RouterOS أو ظبط الشهادة."
	case strings.Contains(msg, "certificate has expired"), strings.Contains(msg, "not yet valid"):
		return "الشهادة تاريخها مش مطابق لساعة اللاب (ساعة الراوتر غالبًا غلط). استخدم البصمة بدل ملف CA، وظبط وقت الراوتر."
	case strings.Contains(msg, "connection refused"):
		return "الراوتر رفض الاتصال على البورت ده — خدمة api-ssl غالبًا مقفولة أو البورت مختلف."
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "i/o timeout"),
		strings.Contains(msg, "timed out"), strings.Contains(msg, "deadline exceeded"),
		strings.Contains(msg, "unreachable"), strings.Contains(msg, "network is down"):
		return "مش لاقي الراوتر على العنوان ده — اتأكد إن اللاب على شبكة الإدارة وإن العنوان صح."
	}
	return msg
}
