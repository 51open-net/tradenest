package config

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/samber/do/v2"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type DatabaseClient struct {
	DB    *gorm.DB
	sqlDB *sql.DB
}

func NewDatabaseClient(cfg Database) (*DatabaseClient, error) {
	dbConn, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       cfg.DSN(),
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := dbConn.DB()
	if err != nil {
		return nil, fmt.Errorf("get database connection pool: %w", err)
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetimeDuration)
	return &DatabaseClient{DB: dbConn, sqlDB: sqlDB}, nil
}

func NewGormDB() {

}

func (c *DatabaseClient) Shutdown() error {
	if c == nil || c.sqlDB == nil {
		return nil
	}
	return c.sqlDB.Close()
}

func checkDatabaseReady(ctx context.Context, i do.Injector) error {
	gormDB, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("check database readiness: %w", err)
	}
	return nil
}
