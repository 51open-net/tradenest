package config

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v8"
	"github.com/go-sql-driver/mysql"
	"github.com/pelletier/go-toml/v2"
	"github.com/samber/do/v2"
	"github.com/subosito/gotenv"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

const envPrefix = "TRADENEST_"

type Config struct {
	Admin    Endpoint `toml:"admin" envPrefix:"ADMIN_"`
	Server   Server   `toml:"server" envPrefix:"SERVER_"`
	Web      Web      `toml:"web" envPrefix:"WEB_"`
	Log      Log      `toml:"log" envPrefix:"LOG_"`
	Auth     Auth     `toml:"auth" envPrefix:"AUTH_"`
	Database Database `toml:"database" envPrefix:"DATABASE_"`
	Market   Market   `toml:"market" envPrefix:"MARKET_"`
}

type Market struct {
	MinuteSync bool `toml:"minute_sync" env:"MINUTE_SYNC"`
}

// Init 依赖注册
func (c Config) Init(i do.Injector) {
	do.ProvideValue(i, c)

	dbClient, _ := NewDatabaseClient(c.Database)
	do.Provide(i, func(i do.Injector) (*DatabaseClient, error) {
		return dbClient, nil
	})
	do.Provide(i, func(i do.Injector) (*gorm.DB, error) {
		return dbClient.DB, nil
	})

	// do.Provide(i, NewCacheClient)
	// do.Provide(i, NewRedis)
}

// CheckReady 检查数据库、Redis连接
func (c Config) CheckReady(i do.Injector) error {
	group, ctx := errgroup.WithContext(context.Background())
	group.Go(func() error {
		return checkDatabaseReady(ctx, i)
	})
	// group.Go(func() error {
	// 	return checkRedisReady(ctx, i)
	// 	return nil
	// })
	return group.Wait()
}

// Endpoint configures the listening address of an HTTP service.
type Endpoint struct {
	Host string `toml:"host" env:"HOST"`
	Port int    `toml:"port" env:"PORT"`
}

func (e Endpoint) Addr() string {
	return net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
}

type Server struct {
	Shutdown        string        `toml:"shutdown_timeout" env:"SHUTDOWN_TIMEOUT"`
	ShutdownTimeout time.Duration `toml:"-"`
}

type Web struct {
	StaticDir string `toml:"static_dir" env:"STATIC_DIR"`
}

type Log struct {
	Level string `toml:"level" env:"LEVEL"`
}

type Auth struct {
	Username   string        `toml:"username" env:"USERNAME"`
	Password   string        `toml:"password" env:"PASSWORD"`
	Session    string        `toml:"session_timeout" env:"SESSION_TIMEOUT"`
	SessionTTL time.Duration `toml:"-"`
}

type Database struct {
	Host                    string        `toml:"host" env:"HOST"`
	Port                    int           `toml:"port" env:"PORT"`
	Username                string        `toml:"username" env:"USERNAME"`
	Password                string        `toml:"password" env:"PASSWORD" json:"-"`
	Name                    string        `toml:"name" env:"NAME"`
	MaxIdleConns            int           `toml:"max_idle_conns" env:"MAX_IDLE_CONNS"`
	MaxOpenConns            int           `toml:"max_open_conns" env:"MAX_OPEN_CONNS"`
	ConnMaxLifetime         string        `toml:"conn_max_lifetime" env:"CONN_MAX_LIFETIME"`
	ConnMaxLifetimeDuration time.Duration `toml:"-"`
}

func (d Database) DSN() string {
	dsn := mysql.NewConfig()
	dsn.User = d.Username
	dsn.Passwd = d.Password
	dsn.Net = "tcp"
	dsn.Addr = net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
	dsn.DBName = d.Name
	dsn.ParseTime = true
	dsn.Loc = time.Local
	dsn.Params = map[string]string{"charset": "utf8mb4"}
	return dsn.FormatDSN()
}

func Load(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Config{}, errors.New("config path is required")
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	cfg := Config{Market: Market{MinuteSync: true}}
	if err := toml.Unmarshal(contents, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	// Older configurations put the admin listener in [server].
	if cfg.Admin == (Endpoint{}) {
		var legacy struct {
			Server Endpoint `toml:"server"`
		}
		if err := toml.Unmarshal(contents, &legacy); err != nil {
			return Config{}, fmt.Errorf("decode server address: %w", err)
		}
		cfg.Admin = legacy.Server
	}
	applyDefaults(&cfg)

	environment, err := loadEnvironment(".env")
	if err != nil {
		return Config{}, err
	}
	if err := env.ParseWithOptions(&cfg, env.Options{Prefix: envPrefix, Environment: environment}); err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}
	if cfg.Server.Shutdown != "" {
		cfg.Server.ShutdownTimeout, err = time.ParseDuration(cfg.Server.Shutdown)
		if err != nil {
			return Config{}, fmt.Errorf("parse server.shutdown_timeout: %w", err)
		}
	}
	if cfg.Auth.Session != "" {
		cfg.Auth.SessionTTL, err = time.ParseDuration(cfg.Auth.Session)
		if err != nil {
			return Config{}, fmt.Errorf("parse auth.session_timeout: %w", err)
		}
	}
	if cfg.Database.ConnMaxLifetime != "" {
		cfg.Database.ConnMaxLifetimeDuration, err = time.ParseDuration(cfg.Database.ConnMaxLifetime)
		if err != nil {
			return Config{}, fmt.Errorf("parse database.conn_max_lifetime: %w", err)
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func applyDefaults(cfg *Config) {
	if strings.TrimSpace(cfg.Auth.Username) == "" {
		cfg.Auth.Username = "admin"
	}
	if cfg.Auth.Password == "" {
		cfg.Auth.Password = "tradenest"
	}
	if cfg.Auth.Session == "" {
		cfg.Auth.Session = "12h"
	}
	if cfg.Database.Host == "" {
		cfg.Database.Host = "127.0.0.1"
	}
	if cfg.Database.Port == 0 {
		cfg.Database.Port = 3306
	}
	if cfg.Database.Username == "" {
		cfg.Database.Username = "root"
	}
	if cfg.Database.Name == "" {
		cfg.Database.Name = "tradenest"
	}
	if cfg.Database.MaxIdleConns == 0 {
		cfg.Database.MaxIdleConns = 2
	}
	if cfg.Database.MaxOpenConns == 0 {
		cfg.Database.MaxOpenConns = 10
	}
	if cfg.Database.ConnMaxLifetime == "" {
		cfg.Database.ConnMaxLifetime = "30m"
	}
}

func loadEnvironment(dotenvPath string) (map[string]string, error) {
	environment := make(map[string]string)
	dotenv, err := gotenv.Read(dotenvPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load dotenv: %w", err)
	}
	applyEndpointAliases(dotenv)
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			environment[key] = value
		}
	}
	applyEndpointAliases(environment)
	if dotenv == nil {
		return environment, nil
	}
	maps.Copy(dotenv, environment)
	return dotenv, nil
}

// Resolve aliases within each source so process variables always override .env.
func applyEndpointAliases(values map[string]string) {
	for _, field := range []string{"HOST", "PORT"} {
		admin := envPrefix + "ADMIN_" + field
		if value, ok := values[envPrefix+"SERVER_"+field]; ok {
			if _, exists := values[admin]; !exists {
				values[admin] = value
			}
		}
	}
}

func (c Config) Validate() error {
	if c.Admin.Port < 1 || c.Admin.Port > 65535 {
		return errors.New("admin.port must be between 1 and 65535")
	}
	if strings.TrimSpace(c.Admin.Host) == "" {
		return errors.New("admin.host is required")
	}
	if c.Server.ShutdownTimeout <= 0 {
		return errors.New("server.shutdown_timeout must be positive")
	}
	switch strings.ToLower(c.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unsupported log.level %q", c.Log.Level)
	}
	if strings.TrimSpace(c.Auth.Username) == "" {
		return errors.New("auth.username is required")
	}
	if c.Auth.Password == "" {
		return errors.New("auth.password is required")
	}
	if c.Auth.SessionTTL <= 0 {
		return errors.New("auth.session_timeout must be positive")
	}
	if strings.TrimSpace(c.Database.Host) == "" {
		return errors.New("database.host is required")
	}
	if c.Database.Port < 1 || c.Database.Port > 65535 {
		return errors.New("database.port must be between 1 and 65535")
	}
	if strings.TrimSpace(c.Database.Username) == "" {
		return errors.New("database.username is required")
	}
	if strings.TrimSpace(c.Database.Name) == "" {
		return errors.New("database.name is required")
	}
	if c.Database.MaxIdleConns < 0 {
		return errors.New("database.max_idle_conns must not be negative")
	}
	if c.Database.MaxOpenConns <= 0 {
		return errors.New("database.max_open_conns must be positive")
	}
	if c.Database.MaxIdleConns > c.Database.MaxOpenConns {
		return errors.New("database.max_idle_conns must not exceed max_open_conns")
	}
	if c.Database.ConnMaxLifetimeDuration < 0 {
		return errors.New("database.conn_max_lifetime must not be negative")
	}
	return nil
}
