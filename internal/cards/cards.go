// Package cards defines the packages (باقات) and the card-code generator.
package cards

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Package is one hotspot offer. The profile carries the shared settings
// (speed, shared-users); the hard limits are written on each user when the
// card is created.
type Package struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Profile     string `json:"profile"`
	LimitBytes  int64  `json:"limit_bytes_total"`
	LimitUptime string `json:"limit_uptime"`
	PriceEGP    int    `json:"price_egp"`
	RateLimit   string `json:"rate_limit"`
}

// DefaultPackages are the two offers محمد set: 500 MB / 2h / 5 EGP and
// 1 GB / 3h / 10 EGP. Sizes are binary (MiB/GiB).
func DefaultPackages() []Package {
	return []Package{
		{
			ID:          "p500",
			Title:       "500 ميجا / ساعتين",
			Profile:     "hs-500m-2h",
			LimitBytes:  500 * 1024 * 1024,
			LimitUptime: "2h",
			PriceEGP:    5,
			RateLimit:   "2M/2M",
		},
		{
			ID:          "p1g",
			Title:       "1 جيجا / 3 ساعات",
			Profile:     "hs-1g-3h",
			LimitBytes:  1024 * 1024 * 1024,
			LimitUptime: "3h",
			PriceEGP:    10,
			RateLimit:   "2M/2M",
		},
	}
}

// LoadPackages reads packages.json, creating it with the defaults if missing.
func LoadPackages(path string) ([]Package, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		def := DefaultPackages()
		out, _ := json.MarshalIndent(def, "", "  ")
		if err := os.WriteFile(path, out, 0o644); err != nil {
			return nil, err
		}
		return def, nil
	}
	if err != nil {
		return nil, err
	}
	var pkgs []Package
	if err := json.Unmarshal(b, &pkgs); err != nil {
		return nil, fmt.Errorf("ملف الباقات تالف (%s): %w", path, err)
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("ملف الباقات فاضي: %s", path)
	}
	return pkgs, nil
}

// CodeAlphabet leaves out 0 O 1 I L so a customer reading a printed card
// cannot confuse characters when typing.
const CodeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// CodeLength is the number of characters in a card code.
const CodeLength = 8

// GenerateCode returns a random card code. The code is both the hotspot
// username and the password, so the customer types it once.
func GenerateCode() (string, error) {
	buf := make([]byte, CodeLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, CodeLength)
	for i, b := range buf {
		out[i] = CodeAlphabet[int(b)%len(CodeAlphabet)]
	}
	return string(out), nil
}

// SpacedCode inserts a thin space every 4 characters for large display.
func SpacedCode(code string) string {
	if len(code) <= 4 {
		return code
	}
	var sb strings.Builder
	for i, r := range code {
		if i > 0 && i%4 == 0 {
			sb.WriteRune(' ')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// FormatBytes renders a byte count the way the shop talks about it.
func FormatBytes(b int64) string {
	const (
		mib = 1024 * 1024
		gib = 1024 * mib
	)
	switch {
	case b >= gib && b%gib == 0:
		return fmt.Sprintf("%d جيجا", b/gib)
	case b >= mib:
		v := float64(b) / mib
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d ميجا", int64(v))
		}
		return fmt.Sprintf("%.1f ميجا", v)
	default:
		return fmt.Sprintf("%d بايت", b)
	}
}

// UptimeLabel turns RouterOS uptime ("2h", "3h", "01:30:00") into Arabic.
func UptimeLabel(u string) string {
	switch strings.TrimSpace(u) {
	case "1h":
		return "ساعة"
	case "2h":
		return "ساعتين"
	case "3h":
		return "3 ساعات"
	case "4h":
		return "4 ساعات"
	case "6h":
		return "6 ساعات"
	case "12h":
		return "12 ساعة"
	case "1d":
		return "يوم"
	}
	return u
}
