// Package config stores the program settings in data/config.json.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"2a-hotspot-cards/internal/mikrotik"
)

type Config struct {
	// Mode is "mock" (no router) or "router" (real api-ssl connection).
	Mode   string          `json:"mode"`
	Router mikrotik.Config `json:"router"`
}

func Default() Config {
	return Config{
		Mode: "mock",
		Router: mikrotik.Config{
			Host:       "192.168.88.1",
			Port:       8729,
			User:       "2a-cards",
			TimeoutSec: 10,
		},
	}
}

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
		c.Mode = "mock"
	}
	if c.Router.Port == 0 {
		c.Router.Port = 8729
	}
	if c.Router.TimeoutSec == 0 {
		c.Router.TimeoutSec = 10
	}
	return c, nil
}

func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
