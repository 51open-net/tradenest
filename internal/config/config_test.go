package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestLoadAppliesEnvironmentOverrides(t *testing.T) {
	path := writeConfig(t)
	t.Setenv("TRADENEST_ADMIN_PORT", "9090")
	t.Setenv("TRADENEST_ADMIN_HOST", "::1")
	t.Setenv("TRADENEST_SERVER_SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("TRADENEST_LOG_LEVEL", "debug")
	t.Setenv("TRADENEST_MARKET_MINUTE_SYNC", "false")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Admin.Addr() != "[::1]:9090" || cfg.Server.ShutdownTimeout != 3*time.Second {
		t.Fatalf("admin = %#v, server = %#v", cfg.Admin, cfg.Server)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("log level = %q, want debug", cfg.Log.Level)
	}
	if cfg.Market.MinuteSync {
		t.Fatal("minute sync override ignored")
	}
}

func TestLoadAppliesAuthDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Auth.Username != "admin" || cfg.Auth.Password != "tradenest" || cfg.Auth.SessionTTL != 12*time.Hour {
		t.Fatalf("auth = %#v", cfg.Auth)
	}
	if !cfg.Market.MinuteSync {
		t.Fatal("minute sync should default to enabled")
	}
	if cfg.Database.Host != "127.0.0.1" || cfg.Database.Port != 3306 || cfg.Database.Name != "tradenest" {
		t.Fatalf("database = %#v", cfg.Database)
	}
}

func TestDatabaseDSN(t *testing.T) {
	database := Database{Host: "db.internal", Port: 3306, Username: "tradenest", Password: "p@ss/word", Name: "tradenest"}
	parsed, err := mysql.ParseDSN(database.DSN())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Addr != "db.internal:3306" || parsed.DBName != "tradenest" || parsed.User != "tradenest" || parsed.Passwd != "p@ss/word" {
		t.Fatalf("dsn = %#v", parsed)
	}
}

func TestLoadRequiresConfigPath(t *testing.T) {
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), "config path is required") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLegacyEndpoint(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"TRADENEST_ADMIN_HOST", "TRADENEST_ADMIN_PORT", "TRADENEST_SERVER_HOST", "TRADENEST_SERVER_PORT"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("config.toml", []byte(`[server]
host = "127.0.0.1"
port = 8081
shutdown_timeout = "5s"
[log]
level = "info"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		cfg, err := Load("config.toml")
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Admin.Addr(); got != want {
			t.Fatalf("admin address = %q, want %q", got, want)
		}
	}
	check("127.0.0.1:8081")
	if err := os.WriteFile(".env", []byte("TRADENEST_ADMIN_PORT=8082\nTRADENEST_SERVER_HOST=localhost\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("localhost:8082")
	t.Setenv("TRADENEST_SERVER_PORT", "8083")
	check("localhost:8083")
	t.Setenv("TRADENEST_ADMIN_PORT", "8084")
	check("localhost:8084")
}

func TestValidateRejectsInvalidEndpoint(t *testing.T) {
	for _, tt := range []struct {
		addr  Endpoint
		field string
	}{
		{Endpoint{Host: " ", Port: 8080}, "admin.host"},
		{Endpoint{Host: "127.0.0.1", Port: 0}, "admin.port"},
		{Endpoint{Host: "127.0.0.1", Port: 65536}, "admin.port"},
	} {
		cfg := Config{Admin: tt.addr}
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), tt.field) {
			t.Errorf("Validate(%+v) error = %v, want %s", tt.addr, err, tt.field)
		}
	}
}

func writeConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	contents := []byte(`[admin]
host = "127.0.0.1"
port = 8080

[server]
shutdown_timeout = "5s"

[web]
static_dir = ""

[log]
level = "info"
`)
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
