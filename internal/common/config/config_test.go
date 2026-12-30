package config

import (
	"os"
	"testing"
	"time"
)

var allVars = []string{
	"OCAPPS_OPENCLOUD_URL", "OCAPPS_LISTEN_ADDR", "OCAPPS_DATA_DIR", "DATA_DIR",
	"OCAPPS_LOG_LEVEL", "OCAPPS_AUTH_MODE", "OCAPPS_PHOTOS_ENABLED",
	"OCAPPS_PHOTOS_USER", "OC_APP_TOKEN", "OCAPPS_PHOTOS_APP_TOKEN", "OCAPPS_PHOTOS_TOKEN", "MEMORIES_TOKEN",
	"OCAPPS_PHOTOS_USERS", "OCAPPS_PHOTOS_SCAN_ROOT", "SCAN_ROOT",
	"OCAPPS_PHOTOS_SCAN_SPACE", "OCAPPS_PHOTOS_SCAN_SPACES", "OCAPPS_PHOTOS_SCAN_EVERY", "SCAN_EVERY",
	"OCAPPS_PHOTOS_CACHE_DIR",
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range allVars {
		if v, ok := os.LookupEnv(k); ok {
			t.Cleanup(func() { _ = os.Setenv(k, v) })
		}
		_ = os.Unsetenv(k)
	}
}

func baseEnv(t *testing.T) {
	t.Helper()
	clearEnv(t)
	t.Setenv("OCAPPS_DATA_DIR", t.TempDir())
	t.Setenv("OCAPPS_AUTH_MODE", "local")
}

func TestDefaults(t *testing.T) {
	baseEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.ListenAddr != DefaultListenAddr || c.LogLevel != DefaultLogLevel {
		t.Fatalf("defaults: %+v", c.Common)
	}
	if c.Photos.ScanRoot != DefaultScanRoot || c.Photos.ScanEvery != DefaultScanEvery {
		t.Fatalf("photos defaults: %+v", c.Photos)
	}
	if !c.PhotosEnabled {
		t.Fatal("photos enabled by default")
	}
	if c.PhotosDataDir != c.DataDir+"/photos" {
		t.Fatalf("photos data dir: %s", c.PhotosDataDir)
	}
}

func TestOpenCloudURLRequired(t *testing.T) {
	baseEnv(t)
	t.Setenv("OCAPPS_AUTH_MODE", "opencloud")
	if _, err := Load(); err == nil {
		t.Fatal("opencloud auth without URL must fail")
	}
}

func TestInvalidAuthMode(t *testing.T) {
	baseEnv(t)
	t.Setenv("OCAPPS_AUTH_MODE", "bogus")
	if _, err := Load(); err == nil {
		t.Fatal("invalid auth mode must fail")
	}
}

func TestPhotosUsers(t *testing.T) {
	baseEnv(t)
	t.Setenv("OCAPPS_PHOTOS_USERS", "alice:tok1, bob:tok2")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Photos.Users) != 2 || c.Photos.Users[1].User != "bob" {
		t.Fatalf("users: %+v", c.Photos.Users)
	}

	t.Setenv("OCAPPS_PHOTOS_USERS", "broken")
	c, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.ModuleErr("photos") == nil {
		t.Fatal("malformed users must register a module error")
	}
}

func TestInvalidScanEvery(t *testing.T) {
	for _, raw := range []string{"0s", "-5m", "nope"} {
		baseEnv(t)
		t.Setenv("OCAPPS_PHOTOS_SCAN_EVERY", raw)
		c, err := Load()
		if err != nil {
			t.Fatalf("Load(%q): %v", raw, err)
		}
		if c.ModuleErr("photos") == nil {
			t.Fatalf("SCAN_EVERY=%q must register a module error", raw)
		}
	}
}

func TestScanSpaces(t *testing.T) {
	baseEnv(t)
	t.Setenv("OCAPPS_PHOTOS_SCAN_SPACES", "personal,abc,abc")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Photos.ScanSpaces) != 2 {
		t.Fatalf("scan spaces: %v", c.Photos.ScanSpaces)
	}
}

func TestTokenWithoutUser(t *testing.T) {
	baseEnv(t)
	t.Setenv("OCAPPS_PHOTOS_TOKEN", "secret")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.ModuleErr("photos") == nil {
		t.Fatal("token without user must register a module error")
	}
}

func TestScanEveryDuration(t *testing.T) {
	baseEnv(t)
	t.Setenv("OCAPPS_PHOTOS_SCAN_EVERY", "90s")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Photos.ScanEvery != 90*time.Second {
		t.Fatalf("scan every: %s", c.Photos.ScanEvery)
	}
}
