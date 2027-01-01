// Package config stores the program settings in data/config.json.
//
// The router password is never written in clear text: on Windows it is
// encrypted with DPAPI (tied to the logged-on Windows user) and kept in
// password_enc. On other platforms it is kept in memory only and has to be
// typed again after a restart.
package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"2a-hotspot-cards/internal/mikrotik"
	"2a-hotspot-cards/internal/secret"
)

type Config struct {
	// Mode is "mock" (no router) or "router" (real api-ssl connection).
	Mode   string          `json:"mode"`
	Router mikrotik.Config `json:"router"`
	// PasswordEnc is the DPAPI-protected router password (base64).
	PasswordEnc string `json:"password_enc,omitempty"`
	// PackageCapBytes is the internet quota bought per month (reports and
	// calculator). Default 300 GB.
	PackageCapBytes int64 `json:"package_cap_bytes"`
	// LowQuotaPercent is the remaining-quota threshold that raises the warning.
	LowQuotaPercent int `json:"low_quota_percent"`
}

func Default() Config {
	return Config{
		// A fresh install looks for a real router: the connect screen drives
		// the search, and the demo mode is a deliberate choice in "متقدم".
		Mode: "router",
		Router: mikrotik.Config{
			Host:       "",
			Port:       8729,
			User:       "",
			TimeoutSec: 10,
		},
		PackageCapBytes: int64(300) * 1000 * 1000 * 1000,
		LowQuotaPercent: 15,
	}
}

// Load reads the settings. A plain-text password written by an older version is
// migrated: encrypted on Windows, dropped from disk elsewhere (it stays in
// memory for this run only).
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := Default()
		if err := Save(path, c); err != nil {
			return c, err
		}
		return c, nil
	}
	if err != nil {
		return Default(), err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Default(), err
	}
	if c.Mode != "router" && c.Mode != "mock" {
		c.Mode = "router"
	}
	if c.Router.Port == 0 {
		c.Router.Port = 8729
	}
	if c.Router.TimeoutSec == 0 {
		c.Router.TimeoutSec = 10
	}
	if c.PackageCapBytes == 0 {
		c.PackageCapBytes = int64(300) * 1000 * 1000 * 1000
	}
	if c.LowQuotaPercent == 0 {
		c.LowQuotaPercent = 15
	}

	// Migrate a legacy clear-text password. It is encrypted when the platform
	// has a secret store; either way the file is rewritten without it, so the
	// clear password never stays on disk.
	if c.Router.Password != "" && c.PasswordEnc == "" {
		if blob, err := secret.Protect([]byte(c.Router.Password)); err == nil {
			c.PasswordEnc = base64.StdEncoding.EncodeToString(blob)
		}
		_ = Save(path, c) // Save never writes the password field
	}
	return c, nil
}

// Save writes the settings without ever putting the password in the file.
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	c.Router.Password = ""
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// DecryptPassword returns the stored router password, or "" when nothing is
// stored (or the blob belongs to another Windows user).
func DecryptPassword(c Config) (string, error) {
	if c.PasswordEnc == "" {
		return "", nil
	}
	blob, err := base64.StdEncoding.DecodeString(c.PasswordEnc)
	if err != nil {
		return "", err
	}
	plain, err := secret.Unprotect(blob)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// SetPassword stores the password the safe way. When the platform has no secret
// store, the returned config keeps the password in memory only.
func SetPassword(c Config, password string) (Config, error) {
	if password == "" {
		return c, nil
	}
	c.Router.Password = password
	blob, err := secret.Protect([]byte(password))
	if err != nil {
		c.PasswordEnc = ""
		return c, err
	}
	c.PasswordEnc = base64.StdEncoding.EncodeToString(blob)
	return c, nil
}
