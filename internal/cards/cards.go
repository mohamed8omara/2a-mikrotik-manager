// Package cards defines the packages (باقات) and the card-code generator.
package cards

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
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
// 1 GB / 3h / 10 EGP. Sizes are decimal (500,000,000 and 1,000,000,000 bytes)
// to match what the ISP bills and what the customer expects from "500 ميجا".
func DefaultPackages() []Package {
	return []Package{
		{
			ID:          "p500",
			Title:       "500 ميجا / ساعتين",
			Profile:     "hs-500m-2h",
			LimitBytes:  500 * 1000 * 1000,
			LimitUptime: "2h",
			PriceEGP:    5,
			RateLimit:   "2M/2M",
		},
		{
			ID:          "p1g",
			Title:       "1 جيجا / 3 ساعات",
			Profile:     "hs-1g-3h",
			LimitBytes:  1000 * 1000 * 1000,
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
		mb = 1000 * 1000
		gb = 1000 * mb
	)
	switch {
	case b >= gb:
		v := float64(b) / gb
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d جيجا", int64(v))
		}
		return fmt.Sprintf("%.1f جيجا", v)
	case b >= mb:
		v := float64(b) / mb
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d ميجا", int64(v))
		}
		return fmt.Sprintf("%.1f ميجا", v)
	default:
		return fmt.Sprintf("%d بايت", b)
	}
}

// ParseUptime reads a RouterOS uptime string ("2h", "3h30m", "01:30:00").
func ParseUptime(u string) time.Duration {
	u = strings.TrimSpace(u)
	if u == "" {
		return 0
	}
	if strings.Contains(u, ":") {
		parts := strings.Split(u, ":")
		var d time.Duration
		mults := []time.Duration{time.Hour, time.Minute, time.Second}
		offset := len(mults) - len(parts)
		for i, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil {
				return d
			}
			d += time.Duration(n) * mults[offset+i]
		}
		return d
	}
	var d time.Duration
	num := ""
	for _, r := range u {
		switch {
		case r >= '0' && r <= '9':
			num += string(r)
		case r == 'w' || r == 'd' || r == 'h' || r == 'm' || r == 's':
			n, err := strconv.Atoi(num)
			if err != nil {
				return d
			}
			num = ""
			switch r {
			case 'w':
				d += time.Duration(n) * 7 * 24 * time.Hour
			case 'd':
				d += time.Duration(n) * 24 * time.Hour
			case 'h':
				d += time.Duration(n) * time.Hour
			case 'm':
				d += time.Duration(n) * time.Minute
			case 's':
				d += time.Duration(n) * time.Second
			}
		}
	}
	return d
}

// FormatUptime writes a duration the way RouterOS reads it ("2h30m").
func FormatUptime(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	h := int(d / time.Hour)
	m := int((d % time.Hour) / time.Minute)
	out := ""
	if h > 0 {
		out += strconv.Itoa(h) + "h"
	}
	if m > 0 || out == "" {
		out += strconv.Itoa(m) + "m"
	}
	return out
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
