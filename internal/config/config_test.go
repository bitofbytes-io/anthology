package config

import (
	"slices"
	"strings"
	"testing"
)

func TestLoadRequiresSettings(t *testing.T) {
	for _, key := range []string{"DATABASE_URL", "AUTH_GOOGLE_CLIENT_ID", "AUTH_GOOGLE_CLIENT_SECRET"} {
		t.Run(key, func(t *testing.T) {
			setAllowlistTestEnv(t, "", "test@example.com")
			t.Setenv(key, "")
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), key+" is required") {
				t.Fatalf("expected missing %s error, got %v", key, err)
			}
		})
	}
}

func TestLoadAcceptsValidConfig(t *testing.T) {
	setAllowlistTestEnv(t, "example.com", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.GoogleClientID != "client-id" {
		t.Fatalf("expected Google client ID to be preserved, got %q", cfg.GoogleClientID)
	}
	if cfg.DatabaseURL != "postgres://localhost/test" {
		t.Fatalf("expected database URL to be preserved, got %q", cfg.DatabaseURL)
	}
}

func TestLoadRejectsInvalidProductionOrigins(t *testing.T) {
	for _, tt := range []struct {
		name, origins, wantErr string
	}{
		{"wildcard", "https://example.com,*", "cannot contain wildcard"},
		{"blank", "   ", "must define at least one origin"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setAllowlistTestEnv(t, "example.com", "")
			t.Setenv("APP_ENV", "production")
			t.Setenv("ALLOWED_ORIGINS", tt.origins)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadDefaultsToProduction(t *testing.T) {
	setAllowlistTestEnv(t, "example.com", "")
	t.Setenv("APP_ENV", "")
	t.Setenv("ALLOWED_ORIGINS", "https://example.com")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.Environment != "production" {
		t.Fatalf("expected APP_ENV to default to production, got %q", cfg.Environment)
	}
}

func TestLoadMetricsAddr(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "unset uses default", value: "", want: ":9464"},
		{name: "custom address", value: "127.0.0.1:9500", want: "127.0.0.1:9500"},
		{name: "off disables", value: "off", want: ""},
		{name: "off is case-insensitive", value: " OFF ", want: ""},
		{name: "mixed case off", value: "oFf", want: ""},
		{name: "blank default", value: "  ", want: ":9464"},
		{name: "trim address", value: " 127.0.0.1:9464 ", want: "127.0.0.1:9464"},
		{name: "empty host", value: ":0", want: ":0"},
		{name: "maximum port", value: ":65535", want: ":65535"},
		{name: "IPv6", value: "[::1]:9464", want: "[::1]:9464"},
		{name: "IPv6 zone", value: "[fe80::1%lo0]:9464", want: "[fe80::1%lo0]:9464"},
		{name: "no DNS lookup", value: "does-not-resolve.invalid:9464", want: "does-not-resolve.invalid:9464"},
		{name: "host is left to net.Listen", value: "bad host:9464", want: "bad host:9464"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setAllowlistTestEnv(t, "example.com", "")
			t.Setenv("METRICS_ADDR", tt.value)

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() returned error: %v", err)
			}
			if cfg.MetricsAddr != tt.want {
				t.Fatalf("MetricsAddr = %q, want %q", cfg.MetricsAddr, tt.want)
			}
		})
	}
}

func setAllowlistTestEnv(t *testing.T, domains, emails string) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("PORT", "8080")
	t.Setenv("HTTP_PORT", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("METRICS_ADDR", "")
	t.Setenv("ALLOWED_ORIGINS", "")
	t.Setenv("FRONTEND_URL", "")
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("GOOGLE_BOOKS_API_KEY", "test-key")
	t.Setenv("GOOGLE_BOOKS_API_KEY_FILE", "")
	t.Setenv("AUTH_GOOGLE_CLIENT_ID", "client-id")
	t.Setenv("AUTH_GOOGLE_CLIENT_ID_FILE", "")
	t.Setenv("AUTH_GOOGLE_CLIENT_SECRET", "client-secret")
	t.Setenv("AUTH_GOOGLE_CLIENT_SECRET_FILE", "")
	t.Setenv("AUTH_GOOGLE_REDIRECT_URL", "")
	t.Setenv("AUTH_GOOGLE_ALLOWED_DOMAINS", domains)
	t.Setenv("AUTH_GOOGLE_ALLOWED_EMAILS", emails)
}

func TestLoadRejectsAllowlistWithNoUsableEntries(t *testing.T) {
	tests := []struct {
		name    string
		domains string
		emails  string
	}{
		{"missing allowlist", "", ""},
		{"bare @ domain", "@", ""},
		{"padded @ domain", "  @  ", ""},
		{"repeated @ domains in CSV", "@, @ ,,", ""},
		{"@ domain with blank emails", "@", " , "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setAllowlistTestEnv(t, tt.domains, tt.emails)

			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "AUTH_GOOGLE_ALLOWED_DOMAINS or AUTH_GOOGLE_ALLOWED_EMAILS is required") {
				t.Fatalf("expected missing allowlist error, got %v", err)
			}
		})
	}
}

func TestLoadAllowlistEntries(t *testing.T) {
	for _, tt := range []struct {
		name, domains, emails   string
		wantDomains, wantEmails []string
	}{
		{"leading @ domain", "@example.com", "", []string{"@example.com"}, nil},
		{"trimmed email", "", " Friend@Gmail.com ", nil, []string{"Friend@Gmail.com"}},
		{"malformed domain with valid email", "@", "friend@gmail.com", []string{"@"}, []string{"friend@gmail.com"}},
		{"malformed domain with valid domain", "@, example.com", "", []string{"@", "example.com"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setAllowlistTestEnv(t, tt.domains, tt.emails)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() returned error: %v", err)
			}
			if !slices.Equal(cfg.GoogleAllowedDomains, tt.wantDomains) || !slices.Equal(cfg.GoogleAllowedEmails, tt.wantEmails) {
				t.Fatalf("allowlist domains = %q, emails = %q, want %q and %q", cfg.GoogleAllowedDomains, cfg.GoogleAllowedEmails, tt.wantDomains, tt.wantEmails)
			}
		})
	}
}

func TestLoadRejectsMalformedMetricsAddr(t *testing.T) {
	for _, value := range []string{"localhost", "9464", ":", ":http", ":-1", ":+1", ":65536", ":999999999999999999999", "::1:9464", "[::1]", "[::1:9464", "http://localhost:9464", "localhost:94 64"} {
		t.Run(value, func(t *testing.T) {
			setAllowlistTestEnv(t, "example.com", "")
			t.Setenv("METRICS_ADDR", value)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "METRICS_ADDR") {
				t.Fatalf("Load() error = %v, want METRICS_ADDR validation error", err)
			}
		})
	}
}
