package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultListenAddr       = ":8080"
	defaultPGChannel        = "lldap_changed"
	defaultDebounceDuration = 3 * time.Second
	defaultSyncTimeout      = 30 * time.Second
	defaultTriggerOnStart   = true
)

var validChannelPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

// Config holds runtime settings parsed from environment variables.
type Config struct {
	DatabaseURL          string
	PGChannel            string
	PocketIDURL          string
	PocketIDTokenURL     string
	PocketIDClientID     string
	PocketIDClientSecret string
	PocketIDScope        string
	PocketIDResource     string
	ListenAddr           string
	DebounceDuration     time.Duration
	SyncTimeout          time.Duration
	TriggerOnStart       bool
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.LookupEnv)
}

// LoadFrom reads configuration from a custom environment lookup function.
func LoadFrom(lookup func(string) (string, bool)) (Config, error) {
	get := func(key string) string {
		v, _ := lookup(key)
		return strings.TrimSpace(v)
	}

	cfg := Config{
		DatabaseURL:          get("DATABASE_URL"),
		PGChannel:            get("PG_CHANNEL"),
		PocketIDURL:          strings.TrimRight(get("POCKETID_URL"), "/"),
		PocketIDTokenURL:     strings.TrimRight(get("POCKETID_TOKEN_URL"), "/"),
		PocketIDClientID:     get("POCKETID_CLIENT_ID"),
		PocketIDClientSecret: get("POCKETID_CLIENT_SECRET"),
		PocketIDScope:        get("POCKETID_SCOPE"),
		PocketIDResource:     get("POCKETID_RESOURCE"),
		ListenAddr:           get("LISTEN_ADDR"),
		DebounceDuration:     defaultDebounceDuration,
		SyncTimeout:          defaultSyncTimeout,
		TriggerOnStart:       defaultTriggerOnStart,
	}

	if cfg.PGChannel == "" {
		cfg.PGChannel = defaultPGChannel
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = defaultListenAddr
	}
	if cfg.PocketIDTokenURL == "" && cfg.PocketIDURL != "" {
		cfg.PocketIDTokenURL = cfg.PocketIDURL + "/api/oidc/token"
	}

	if raw := get("DEBOUNCE_DURATION"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < 0 {
			return Config{}, fmt.Errorf("invalid DEBOUNCE_DURATION %q", raw)
		}
		cfg.DebounceDuration = d
	}

	if raw := get("SYNC_TIMEOUT"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("invalid SYNC_TIMEOUT %q", raw)
		}
		cfg.SyncTimeout = d
	}

	if raw := get("TRIGGER_ON_START"); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid TRIGGER_ON_START %q", raw)
		}
		cfg.TriggerOnStart = b
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if !validChannelPattern.MatchString(c.PGChannel) {
		return fmt.Errorf("invalid PG_CHANNEL %q: must be a valid PostgreSQL identifier", c.PGChannel)
	}
	if err := validateHTTPURL("POCKETID_URL", c.PocketIDURL); err != nil {
		return err
	}
	if err := validateHTTPURL("POCKETID_TOKEN_URL", c.PocketIDTokenURL); err != nil {
		return err
	}
	if c.PocketIDClientID == "" {
		return errors.New("POCKETID_CLIENT_ID is required")
	}
	if c.PocketIDClientSecret == "" {
		return errors.New("POCKETID_CLIENT_SECRET is required")
	}
	return nil
}

func validateHTTPURL(name, raw string) error {
	if raw == "" {
		return fmt.Errorf("%s is required", name)
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("invalid %s: must be an http(s) URL", name)
	}
	return nil
}
