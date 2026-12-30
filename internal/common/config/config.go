package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultListenAddr = "127.0.0.1:8077"
	DefaultDataDir    = "/var/lib/ocphotos"
	DefaultLogLevel   = "info"
	DefaultAuthMode   = "opencloud"

	DefaultScanRoot  = "Fotos"
	DefaultScanEvery = 5 * time.Minute
)

type Common struct {
	OpenCloudURL  string
	ListenAddr    string
	DataDir       string
	LogLevel      string
	AuthMode      string
	PhotosEnabled bool
	PhotosDataDir string
}

type AppUser struct {
	User  string
	Token string
}

type PhotosConfig struct {
	User       string
	AppToken   string
	Users      []AppUser
	Token      string
	ScanRoot   string
	ScanSpaces []string
	ScanSpace  string
	ScanEvery  time.Duration
	CacheDir   string
	DB         string
}

type LegacyUse struct {
	Legacy string
	New    string
}

type Config struct {
	Common
	Photos PhotosConfig

	Legacy []LegacyUse

	moduleErrs map[string]error
}

func (c *Config) ModuleErr(module string) error {
	if c.moduleErrs == nil {
		return nil
	}
	return c.moduleErrs[module]
}

type loader struct {
	used []LegacyUse
}

func (l *loader) lookup(key string) (string, bool) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return "", false
	}
	return v, true
}

func (l *loader) lookupNew(key string) (string, bool) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return "", false
	}
	return v, true
}

func (l *loader) warnLegacy(legacy, nueva string) {
	for _, u := range l.used {
		if u.Legacy == legacy {
			return
		}
	}
	l.used = append(l.used, LegacyUse{Legacy: legacy, New: nueva})
	if nueva == "" {
		slog.Warn("removed legacy env var, ignoring it", "legacy", legacy)
	} else {
		slog.Warn("legacy env var in use, migrate to OCAPPS_*", "legacy", legacy, "new", nueva)
	}
}

func scanRootOrDefault(v string) string {
	if strings.TrimSpace(v) == "" {
		return DefaultScanRoot
	}
	return strings.TrimSpace(v)
}

func (l *loader) get(nueva, legacy, def string) string {
	if v, ok := l.lookupNew(nueva); ok {
		return v
	}
	if legacy != "" {
		if v, ok := l.lookup(legacy); ok {
			l.warnLegacy(legacy, nueva)
			return v
		}
	}
	return def
}

func (l *loader) dur(nueva, legacy string, def time.Duration) (time.Duration, error) {
	raw, src := "", ""
	if v, ok := l.lookupNew(nueva); ok {
		raw, src = v, nueva
	} else if legacy != "" {
		if v, ok := l.lookup(legacy); ok {
			l.warnLegacy(legacy, nueva)
			raw, src = v, legacy
		}
	}
	if raw == "" {
		return def, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return def, fmt.Errorf("%s invalid (%q): %w", src, raw, err)
	}
	return d, nil
}

func (l *loader) boolVar(nueva string, def bool) (bool, error) {
	raw, ok := l.lookupNew(nueva)
	if !ok || raw == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return def, fmt.Errorf("%s invalid (%q): %w", nueva, raw, err)
	}
	return b, nil
}

func Load() (*Config, error) {
	l := &loader{}
	c := &Config{moduleErrs: map[string]error{}}

	c.AuthMode = l.get("OCAPPS_AUTH_MODE", "", DefaultAuthMode)
	switch c.AuthMode {
	case "opencloud", "local":
	default:
		return nil, fmt.Errorf("invalid OCAPPS_AUTH_MODE: %q (opencloud|local)", c.AuthMode)
	}

	c.OpenCloudURL = loadOpenCloudURL(l)

	c.ListenAddr = DefaultListenAddr
	if v, ok := l.lookupNew("OCAPPS_LISTEN_ADDR"); ok {
		c.ListenAddr = v
	}
	if c.ListenAddr == "" {
		return nil, fmt.Errorf("OCAPPS_LISTEN_ADDR cannot be empty")
	}

	c.DataDir = l.get("OCAPPS_DATA_DIR", "DATA_DIR", DefaultDataDir)
	c.PhotosDataDir = moduleDataDir(l, c.DataDir, "photos", "DATA_DIR")

	c.LogLevel = l.get("OCAPPS_LOG_LEVEL", "", DefaultLogLevel)
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return nil, fmt.Errorf("invalid OCAPPS_LOG_LEVEL: %q (debug|info|warn|error)", c.LogLevel)
	}

	var err error
	if c.PhotosEnabled, err = l.boolVar("OCAPPS_PHOTOS_ENABLED", true); err != nil {
		return nil, err
	}

	c.Photos = PhotosConfig{
		User:      l.get("OCAPPS_PHOTOS_USER", "OC_USER", ""),
		AppToken:  l.get("OCAPPS_PHOTOS_APP_TOKEN", "OC_APP_TOKEN", ""),
		Token:     l.get("OCAPPS_PHOTOS_TOKEN", "MEMORIES_TOKEN", ""),
		ScanRoot:  scanRootOrDefault(l.get("OCAPPS_PHOTOS_SCAN_ROOT", "SCAN_ROOT", DefaultScanRoot)),
		ScanSpace: strings.TrimSpace(l.get("OCAPPS_PHOTOS_SCAN_SPACE", "", "")),
		CacheDir:  l.get("OCAPPS_PHOTOS_CACHE_DIR", "", ""),
		DB:        l.get("OCAPPS_PHOTOS_DB", "", ""),
	}
	var photosErrs []error
	var usersErr error
	c.Photos.Users, usersErr = parsePhotosUsers(l.get("OCAPPS_PHOTOS_USERS", "", ""))
	if usersErr != nil {
		photosErrs = append(photosErrs, usersErr)
	}
	if raw := l.get("OCAPPS_PHOTOS_SCAN_SPACES", "", ""); strings.TrimSpace(raw) != "" {
		c.Photos.ScanSpaces = parseScanSpaces(raw)
	} else if c.Photos.ScanSpace != "" {
		c.Photos.ScanSpaces = []string{c.Photos.ScanSpace}
		slog.Warn("OCAPPS_PHOTOS_SCAN_SPACE is deprecated: use OCAPPS_PHOTOS_SCAN_SPACES (a comma separated list, \"personal\" for the personal drive)",
			"space", c.Photos.ScanSpace)
	}
	if c.PhotosEnabled && c.Photos.Token != "" && c.Photos.User == "" {
		photosErrs = append(photosErrs, fmt.Errorf("OCAPPS_PHOTOS_TOKEN (deprecated) requires OCAPPS_PHOTOS_USER to map the token to the legacy owner"))
	}
	if c.Photos.User != "" && c.Photos.AppToken != "" && !photosUserListed(c.Photos.Users, c.Photos.User) {
		slog.Warn("OCAPPS_PHOTOS_USER + OCAPPS_PHOTOS_APP_TOKEN are deprecated for the background scan: use OCAPPS_PHOTOS_USERS",
			"user", c.Photos.User)
		c.Photos.Users = append(c.Photos.Users, AppUser{User: c.Photos.User, Token: c.Photos.AppToken})
	}
	if c.Photos.ScanEvery, err = l.dur("OCAPPS_PHOTOS_SCAN_EVERY", "SCAN_EVERY", DefaultScanEvery); err != nil {
		photosErrs = append(photosErrs, err)
	} else if c.Photos.ScanEvery <= 0 {
		photosErrs = append(photosErrs, fmt.Errorf("OCAPPS_PHOTOS_SCAN_EVERY must be > 0 (got %s)", c.Photos.ScanEvery))
	}
	if len(photosErrs) > 0 {
		c.moduleErrs["photos"] = errors.Join(photosErrs...)
	}

	if c.AuthMode == "opencloud" && c.OpenCloudURL == "" {
		return nil, fmt.Errorf("OCAPPS_AUTH_MODE=opencloud requires OCAPPS_OPENCLOUD_URL (OpenCloud server root)")
	}
	if err := ensureWritableDir(c.DataDir); err != nil {
		return nil, err
	}

	c.Legacy = l.used
	return c, nil
}

func parsePhotosUsers(raw string) ([]AppUser, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var out []AppUser
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		user, token, ok := strings.Cut(entry, ":")
		if !ok || strings.TrimSpace(user) == "" || strings.TrimSpace(token) == "" {
			return nil, fmt.Errorf("OCAPPS_PHOTOS_USERS: malformed entry %q (format: user:apptoken[,user2:apptoken2])", entry)
		}
		out = append(out, AppUser{User: strings.TrimSpace(user), Token: strings.TrimSpace(token)})
	}
	return out, nil
}

func photosUserListed(users []AppUser, user string) bool {
	for _, u := range users {
		if u.User == user {
			return true
		}
	}
	return false
}

func parseScanSpaces(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		out = append(out, entry)
	}
	return out
}

func loadOpenCloudURL(l *loader) string {
	if v, ok := l.lookupNew("OCAPPS_OPENCLOUD_URL"); ok {
		return strings.TrimRight(v, "/")
	}
	return ""
}

func moduleDataDir(l *loader, dataDir, module, legacy string) string {
	if v, ok := l.lookup(legacy); ok {
		return v
	}
	return filepath.Join(dataDir, module)
}

func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("OCAPPS_DATA_DIR %q not creatable: %w", dir, err)
	}
	f, err := os.CreateTemp(dir, ".ocphotos-write-test-*")
	if err != nil {
		return fmt.Errorf("OCAPPS_DATA_DIR %q not writable: %w", dir, err)
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}
