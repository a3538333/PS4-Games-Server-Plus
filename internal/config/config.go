// SPDX-License-Identifier: GPL-2.0-only
package config

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"ps4server/internal/storage"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Mapping struct {
	ID              string   `json:"id"`
	Name            string   `json:"name,omitempty"`
	Path            string   `json:"path"`
	Category        string   `json:"category,omitempty"`
	Enabled         bool     `json:"enabled"`
	AutoExtract     bool     `json:"auto_extract,omitempty"`
	DisabledFolders []string `json:"disabled_folders,omitempty"`
}

func (m Mapping) FeedCategory() string {
	if m.Category == "" {
		return "games"
	}
	return m.Category
}

func (c Config) EnabledMappings() map[string]Mapping {
	enabled := make(map[string]Mapping, len(c.Mappings))
	for _, mapping := range c.Mappings {
		if mapping.Enabled {
			enabled[mapping.ID] = mapping
		}
	}
	return enabled
}

type Admin struct {
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
	Password string `json:"password,omitempty"`
	Hash     string `json:"password_hash,omitempty"`
}

const DefaultAdminPassword = "admin123"

func (a *Admin) SetInitialPassword(password string) error {
	minimum := 12
	if a.Username == "admin" && password == DefaultAdminPassword {
		minimum = len(DefaultAdminPassword)
	}
	hash, err := hashPassword(password, minimum)
	if err != nil {
		return err
	}
	a.Hash, a.Password = hash, ""
	return nil
}

type Scan struct {
	Startup         bool `json:"startup"`
	IntervalMinutes int  `json:"interval_minutes"`
}
type IGDB struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Enabled      bool   `json:"enabled"`
	PositiveDays int    `json:"positive_days"`
	NegativeDays int    `json:"negative_days"`
	IntervalMS   int    `json:"interval_ms"`
}
type Config struct {
	Version                        int       `json:"version"`
	Configured                     bool      `json:"configured"`
	Listen                         string    `json:"listen"`
	DownloadListen                 string    `json:"download_listen"`
	PublicURL                      string    `json:"public_url,omitempty"`
	DownloadURL                    string    `json:"download_url,omitempty"`
	DataDir                        string    `json:"data_dir"`
	AccountsDir                    string    `json:"accounts_dir,omitempty"`
	Background                     string    `json:"background"`
	RARDictionaryMiB               int       `json:"rar_dictionary_mib,omitempty"`
	Mappings                       []Mapping `json:"mappings"`
	Scan                           Scan      `json:"scan"`
	Admin                          Admin     `json:"admin"`
	IGDB                           IGDB      `json:"igdb"`
	autoPublicURL, autoDownloadURL bool
}

// AccountDataDir stays bound to the existing database if the media directory is changed.
func (c Config) AccountDataDir() string {
	if c.AccountsDir != "" {
		return c.AccountsDir
	}
	return c.DataDir
}

func Defaults() Config {
	home, _ := os.UserHomeDir()
	return Config{Version: 1, Listen: ":8080", DataDir: filepath.Join(home, ".ps4-server-data"), Mappings: []Mapping{}, Scan: Scan{Startup: true}, IGDB: IGDB{PositiveDays: 30, NegativeDays: 7, IntervalMS: 300}}
}

// ResolveStartup fills advertised URLs without persisting a detected LAN address.
func (c *Config) ResolveStartup() {
	if c.PublicURL == "" {
		c.PublicURL = listenerURL(c.Listen)
		c.autoPublicURL = true
	}
	if c.DownloadURL == "" && c.DownloadListen != "" {
		c.DownloadURL = listenerURL(c.DownloadListen)
		c.autoDownloadURL = true
	}
}

func listenerURL(listener string) string {
	host, port, err := net.SplitHostPort(listener)
	if err != nil {
		return ""
	}
	ip := net.ParseIP(host)
	if host == "" || ip.IsUnspecified() {
		host = "127.0.0.1"
		if ip != nil && ip.To4() == nil {
			host = "::1"
		}
		addrs, _ := net.InterfaceAddrs()
		for _, addr := range addrs {
			candidate, ok := addr.(*net.IPNet)
			if ok && candidate.IP.IsGlobalUnicast() && (ip == nil || ip.To4() == nil || candidate.IP.To4() != nil) {
				host = candidate.IP.String()
				if candidate.IP.To4() != nil {
					break
				}
			}
		}
	}
	return (&url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}).String()
}

// KeepStartup preserves settings owned by the startup configuration.
func (c *Config) KeepStartup(started Config) {
	c.Listen, c.DownloadListen = started.Listen, started.DownloadListen
	c.PublicURL, c.DownloadURL = started.PublicURL, started.DownloadURL
	c.DataDir, c.AccountsDir, c.Background = started.DataDir, started.AccountsDir, started.Background
	c.RARDictionaryMiB = started.RARDictionaryMiB
	c.autoPublicURL, c.autoDownloadURL = started.autoPublicURL, started.autoDownloadURL
}

var SafeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

// Environment fields seed absent JSON keys; presence, including false and zero, wins.
var Env = map[string]string{
	"PS4_LISTEN": "listen", "PS4_DOWNLOAD_LISTEN": "download_listen", "PS4_PUBLIC_URL": "public_url", "PS4_DOWNLOAD_URL": "download_url", "PS4_DATA_DIR": "data_dir", "PS4_BACKGROUND": "background", "PS4_MAPPINGS": "mappings", "PS4_SCAN_STARTUP": "scan.startup", "PS4_SCAN_INTERVAL_MINUTES": "scan.interval_minutes", "PS4_ADMIN_USERNAME": "admin.username", "PS4_ADMIN_PASSWORD": "admin.password", "PS4_IGDB_ENABLED": "igdb.enabled", "PS4_IGDB_CLIENT_ID": "igdb.client_id", "PS4_IGDB_CLIENT_SECRET": "igdb.client_secret", "PS4_IGDB_POSITIVE_DAYS": "igdb.positive_days", "PS4_IGDB_NEGATIVE_DAYS": "igdb.negative_days", "PS4_IGDB_INTERVAL_MS": "igdb.interval_ms",
	"PS4_RAR_DICTIONARY_MIB": "rar_dictionary_mib",
}

func Load(path string, seed bool) (Config, error) {
	return load(path, seed, false)
}

// LoadForServer initializes the default account only when no credentials exist.
func LoadForServer(path string) (Config, error) {
	return load(path, true, true)
}

func load(path string, seed, initializeAdmin bool) (Config, error) {
	raw := map[string]any{}
	b, e := os.ReadFile(path)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return Config{}, e
	}
	if e == nil {
		if e = json.Unmarshal(b, &raw); e != nil {
			return Config{}, e
		}
		if raw == nil {
			return Config{}, errors.New("configuration must be a JSON object")
		}
		if e = rejectNull(raw, "configuration"); e != nil {
			return Config{}, e
		}
	}
	if seed {
		for name, key := range Env {
			value, ok := os.LookupEnv(name)
			if !ok {
				continue
			}
			parts := strings.Split(key, ".")
			m := raw
			for _, p := range parts[:len(parts)-1] {
				v, exists := m[p]
				if !exists {
					v = map[string]any{}
					m[p] = v
				}
				var good bool
				m, good = v.(map[string]any)
				if !good {
					return Config{}, fmt.Errorf("invalid object %s", p)
				}
			}
			last := parts[len(parts)-1]
			var v any = value
			switch key {
			case "scan.startup", "igdb.enabled":
				x, err := strconv.ParseBool(value)
				if err != nil {
					return Config{}, fmt.Errorf("invalid %s", name)
				}
				v = x
			case "scan.interval_minutes", "igdb.positive_days", "igdb.negative_days", "igdb.interval_ms", "rar_dictionary_mib":
				x, err := strconv.Atoi(value)
				if err != nil || x < 0 {
					return Config{}, fmt.Errorf("invalid %s", name)
				}
				v = x
			case "mappings":
				if err := json.Unmarshal([]byte(value), &v); err != nil {
					return Config{}, fmt.Errorf("invalid %s", name)
				}
			}
			// Validate supplied environment values even when an existing JSON key wins.
			probe := Defaults()
			partial := map[string]any{}
			dest := partial
			for _, part := range parts[:len(parts)-1] {
				next := map[string]any{}
				dest[part] = next
				dest = next
			}
			dest[last] = v
			if err := rejectNull(partial, "environment "+name); err != nil {
				return Config{}, err
			}
			encoded, _ := json.Marshal(partial)
			if err := json.Unmarshal(encoded, &probe); err != nil {
				return Config{}, fmt.Errorf("invalid %s", name)
			}
			if err := probe.Validate(); err != nil {
				return Config{}, fmt.Errorf("invalid %s: %w", name, err)
			}
			if key == "admin.password" && value != "" && value != DefaultAdminPassword && (len(value) < 12 || len(value) > 1024) {
				return Config{}, fmt.Errorf("invalid %s: password must contain 12–1024 bytes", name)
			}
			if _, exists := m[last]; !exists {
				if key == "admin.password" && m["password_hash"] != nil {
					continue
				}
				m[last] = v
			}
		}
	}
	if admin, ok := raw["admin"].(map[string]any); ok {
		delete(admin, "must_change_password") // Accepted in configurations saved by the previous version.
	}
	c := Defaults()
	b, _ = json.Marshal(raw)
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&c); e != nil {
		return c, e
	}
	if initializeAdmin && !c.Configured && c.Admin.Hash == "" && c.Admin.Password == "" &&
		(c.Admin.Username == "" || c.Admin.Username == "admin") {
		c.Admin.Username = "admin"
		c.Admin.Password = DefaultAdminPassword
	}
	if c.Admin.Password != "" {
		if e = c.Admin.SetInitialPassword(c.Admin.Password); e != nil {
			return c, e
		}
	}
	c.ResolveStartup()
	if c.Admin.Hash != "" && c.Admin.Username != "" {
		c.Configured = true
	}
	if e = c.Validate(); e != nil {
		return c, e
	}
	if seed {
		e = Save(path, c)
	}
	return c, e
}
func Save(path string, c Config) error {
	if c.Mappings == nil {
		c.Mappings = []Mapping{}
	}
	if c.Admin.Password != "" {
		if e := c.Admin.SetInitialPassword(c.Admin.Password); e != nil {
			return e
		}
	}
	if e := c.Validate(); e != nil {
		return e
	}
	if c.autoPublicURL {
		c.PublicURL = ""
	}
	if c.autoDownloadURL {
		c.DownloadURL = ""
	}
	return storage.JSON(path, c)
}

func rejectNull(value any, path string) error {
	if value == nil {
		return fmt.Errorf("%s cannot be null", path)
	}
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if err := rejectNull(child, path+"."+key); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range v {
			if err := rejectNull(child, path+"[]"); err != nil {
				return err
			}
		}
	}
	return nil
}
func (c Config) Validate() error {
	if c.Version != 1 {
		return errors.New("unsupported configuration version")
	}
	if c.RARDictionaryMiB < 0 || c.RARDictionaryMiB > 64*1024 {
		return errors.New("rar_dictionary_mib must be between 0 and 65536")
	}
	for _, s := range []string{c.Listen, c.DownloadListen} {
		if s != "" {
			_, p, e := net.SplitHostPort(s)
			n, err := strconv.Atoi(p)
			if e != nil || err != nil || n < 1 || n > 65535 {
				return errors.New("listener must have host:port with port 1–65535")
			}
		}
	}
	if c.Listen == "" {
		return errors.New("listen is required")
	}
	if c.DownloadListen != "" && c.DownloadListen == c.Listen {
		return errors.New("download listener must differ from the main listener")
	}
	for _, s := range []string{c.PublicURL, c.DownloadURL} {
		if s == "" {
			continue
		}
		u, e := url.Parse(s)
		if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(s, "#") || u.RawPath != "" || u.Path != "" && u.Path != "/" {
			return errors.New("public URLs must be HTTP(S) origins")
		}
		h := u.Hostname()
		ip := net.ParseIP(strings.SplitN(h, "%", 2)[0])
		if h == "" || h == "*" || ip != nil && ip.IsUnspecified() {
			return errors.New("public URL must be PS4-reachable, not a wildcard")
		}
		if strings.HasPrefix(u.Host, "[") && ip == nil {
			return errors.New("invalid IPv6 public URL host")
		}
		if p := u.Port(); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil || n < 1 || n > 65535 {
				return errors.New("public URL port must be 1–65535")
			}
		}
	}
	if c.DataDir == "" || c.Scan.IntervalMinutes < 0 || c.IGDB.IntervalMS < 0 || c.IGDB.PositiveDays < 0 || c.IGDB.NegativeDays < 0 {
		return errors.New("invalid data directory or negative interval")
	}
	const maxDuration = time.Duration(1<<63 - 1)
	if int64(c.Scan.IntervalMinutes) > int64(maxDuration/time.Minute) || int64(c.IGDB.IntervalMS) > int64(maxDuration/time.Millisecond) || int64(c.IGDB.PositiveDays) > int64(maxDuration/(24*time.Hour)) || int64(c.IGDB.NegativeDays) > int64(maxDuration/(24*time.Hour)) {
		return errors.New("scan or metadata interval exceeds the supported duration")
	}
	seen := map[string]bool{}
	for _, m := range c.Mappings {
		if !SafeName.MatchString(m.ID) || !SafeName.MatchString(m.FeedCategory()) || seen[m.ID] || !filepath.IsAbs(m.Path) {
			return errors.New("mappings require unique safe IDs, safe categories and absolute paths")
		}
		seen[m.ID] = true
		for _, name := range m.DisabledFolders {
			if canonical, _ := BuiltInForPath(name + "/"); canonical != name || name == "" {
				return errors.New("unknown built-in folder")
			}
		}
	}
	if c.Configured && (c.Admin.Username == "" || !ValidHash(c.Admin.Hash) || c.PublicURL == "") {
		return errors.New("configured server requires credentials and public URL")
	}
	return nil
}
func Token() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func Hash(p string) (string, error) {
	return hashPassword(p, 12)
}
func hashPassword(p string, minimum int) (string, error) {
	if len(p) < minimum || len(p) > 1024 {
		return "", errors.New("password must contain 12–1024 bytes")
	}
	salt := Token()
	k, e := pbkdf2.Key(sha256.New, p, []byte(salt), 210000, 32)
	return "pbkdf2-sha256$210000$" + salt + "$" + base64.RawStdEncoding.EncodeToString(k), e
}
func ValidHash(h string) bool {
	p := strings.Split(h, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" || p[1] != "210000" || len(p[2]) != 43 {
		return false
	}
	b, e := base64.RawStdEncoding.DecodeString(p[3])
	return e == nil && len(b) == 32
}
func Verify(h, p string) bool {
	if !ValidHash(h) || len(p) > 1024 {
		return false
	}
	v := strings.Split(h, "$")
	k, e := pbkdf2.Key(sha256.New, p, []byte(v[2]), 210000, 32)
	return e == nil && subtle.ConstantTimeCompare([]byte(base64.RawStdEncoding.EncodeToString(k)), []byte(v[3])) == 1
}
func (c Config) Redacted() Config {
	c.Admin.Hash = ""
	c.Admin.Password = ""
	c.IGDB.ClientSecret = ""
	return c
}
func (c Config) Downloads() string {
	if c.DownloadURL != "" {
		return strings.TrimRight(c.DownloadURL, "/")
	}
	return strings.TrimRight(c.PublicURL, "/")
}
func (c Config) CoversDir() string { return filepath.Join(c.DataDir, "covers") }
