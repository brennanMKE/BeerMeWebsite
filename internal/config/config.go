// Package config loads the server's settings from the environment (PRD §8).
package config

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Config is the server configuration.
type Config struct {
	BaseURL     string // public origin, e.g. https://www.beerbeerbeer.me
	ListenAddr  string
	DatabaseURL string
	CookieKey   string // secret for signed values (and the fs store's upload signing)

	// Storage: STORAGE_DIR selects the filesystem store (development);
	// otherwise S3, with S3_ENDPOINT for an S3-compatible server (MinIO).
	StorageDir   string
	S3Region     string
	S3Endpoint   string
	S3AccessKey  string
	S3SecretKey  string
	AWSProfile   string
	BucketPrefix string

	// Organizer sign-in through the Portiko provider (PRD §5.3). With
	// PORTIKO_ISSUER unset, sign-in is off and /admin says so.
	PortikoIssuer       string // https://accounts.beerbeerbeer.me
	PortikoClientID     string
	PortikoClientSecret string
	AdminEmail          string // the first admin; matched against the verified email

	// Social posting (PRD §5.4, docs/social-posts.md). EncryptionKey seals
	// the saved Bluesky and Mastodon credentials; nil turns connections off.
	EncryptionKey []byte // 32 bytes, from ENCRYPTION_KEY as 64 hex characters
	SocialDryRun  bool   // SOCIAL_DRY_RUN=1: record what would be sent, call no network
	SocialPaused  bool   // SOCIAL_PAUSED=1: send nothing
}

// SignInEnabled reports whether organizer sign-in is configured.
func (c *Config) SignInEnabled() bool { return c.PortikoIssuer != "" }

// Host is the host of BaseURL, e.g. www.beerbeerbeer.me.
func (c *Config) Host() string {
	u, _ := url.Parse(c.BaseURL)
	return u.Host
}

// Load reads the environment, after filling unset variables from the
// .env file at envFile when it exists.
func Load(envFile string) (*Config, error) {
	if envFile != "" {
		if err := loadDotEnv(envFile); err != nil {
			return nil, err
		}
	}
	c := &Config{
		BaseURL:      strings.TrimRight(get("BASE_URL", "http://localhost:8090"), "/"),
		ListenAddr:   listenAddr(),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		CookieKey:    os.Getenv("COOKIE_KEY"),
		StorageDir:   os.Getenv("STORAGE_DIR"),
		S3Region:     get("S3_REGION", "us-west-2"),
		S3Endpoint:   os.Getenv("S3_ENDPOINT"),
		S3AccessKey:  os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey:  os.Getenv("S3_SECRET_KEY"),
		AWSProfile:   os.Getenv("AWS_PROFILE"),
		BucketPrefix: get("BUCKET_PREFIX", "beerme-dev-"),

		PortikoIssuer:       strings.TrimRight(os.Getenv("PORTIKO_ISSUER"), "/"),
		PortikoClientID:     os.Getenv("PORTIKO_CLIENT_ID"),
		PortikoClientSecret: os.Getenv("PORTIKO_CLIENT_SECRET"),
		AdminEmail:          strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),

		SocialDryRun: flag("SOCIAL_DRY_RUN"),
		SocialPaused: flag("SOCIAL_PAUSED"),
	}
	var errs []error
	if k := strings.TrimSpace(os.Getenv("ENCRYPTION_KEY")); k != "" {
		b, err := hex.DecodeString(k)
		if err != nil || len(b) != 32 {
			errs = append(errs, errors.New("ENCRYPTION_KEY must be 32 bytes as 64 hex characters (openssl rand -hex 32)"))
		} else {
			c.EncryptionKey = b
		}
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("BASE_URL %q must be an http(s) origin", c.BaseURL))
	}
	if len(c.CookieKey) < 32 {
		errs = append(errs, errors.New("COOKIE_KEY must be at least 32 characters (openssl rand -hex 32)"))
	}
	if c.PortikoIssuer != "" {
		if u, err := url.Parse(c.PortikoIssuer); err != nil || u.Host == "" ||
			(u.Scheme != "https" && !(u.Scheme == "http" && strings.HasPrefix(u.Host, "localhost"))) {
			errs = append(errs, fmt.Errorf("PORTIKO_ISSUER %q must be an https URL", c.PortikoIssuer))
		}
		if c.PortikoClientID == "" {
			errs = append(errs, errors.New("PORTIKO_CLIENT_ID is required with PORTIKO_ISSUER"))
		}
		if len(c.PortikoClientSecret) < 16 {
			errs = append(errs, errors.New("PORTIKO_CLIENT_SECRET (16+ characters) is required with PORTIKO_ISSUER"))
		}
	}
	return c, errors.Join(errs...)
}

// listenAddr is LISTEN_ADDR, else loopback on PORT (which photon's port
// registry supplies), else the development default.
func listenAddr() string {
	if v := os.Getenv("LISTEN_ADDR"); v != "" {
		return v
	}
	if p := os.Getenv("PORT"); p != "" {
		return "127.0.0.1:" + p
	}
	return "127.0.0.1:8090"
}

// flag reads a switch: 1, true, yes or on.
func flag(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv sets KEY=VALUE lines from path for keys not already set.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
	return sc.Err()
}
