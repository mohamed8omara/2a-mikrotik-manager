package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveNeverWritesPassword(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	c := Default()
	c.Mode = "router"
	c.Router.Password = "SuperSecret123"
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "SuperSecret123") {
		t.Fatalf("password written to disk:\n%s", b)
	}
}

func TestLoadLegacyPlaintextDoesNotPersist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := `{"mode":"router","router":{"host":"10.0.0.1","port":8729,"user":"u","password":"LegacyPass"}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	// the password stays usable for this run
	if c.Router.Password != "LegacyPass" && c.PasswordEnc == "" {
		t.Fatalf("legacy password lost: %+v", c)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "LegacyPass") {
		t.Fatalf("legacy password still on disk:\n%s", b)
	}
}

func TestDefaultsAreFilled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"mode":"router"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Router.Port != 8729 || c.PackageCapBytes == 0 || c.LowQuotaPercent == 0 {
		t.Fatalf("defaults missing: %+v", c)
	}
}

func TestDefaultWaitsForARealRouter(t *testing.T) {
	c := Default()
	if c.Mode != "router" {
		t.Errorf("a fresh install must look for a real router, got mode %q", c.Mode)
	}
	if c.Router.Host != "" {
		t.Errorf("no address should be assumed, got %q", c.Router.Host)
	}
	if c.Router.Port != 8729 {
		t.Errorf("port = %d", c.Router.Port)
	}
}

func TestUnknownModeFallsBackToRouter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"mode":"weird"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "router" {
		t.Errorf("mode = %q, want router", c.Mode)
	}
}
