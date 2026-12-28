package model

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"gorm.io/gorm/schema"
)

// MySQL's loc=Local would convert a time.Time to the host time zone on write.
// Bind UTC clock text instead and interpret DATETIME fields in UTC on read.
type utcDateTime struct{}

func init() {
	schema.RegisterSerializer("market_utc", utcDateTime{})
}

func (utcDateTime) Value(_ context.Context, _ *schema.Field, _ reflect.Value, value any) (any, error) {
	return value.(time.Time).UTC().Format(time.DateTime), nil
}

func (utcDateTime) Scan(ctx context.Context, field *schema.Field, dst reflect.Value, value any) error {
	var text string
	switch v := value.(type) {
	case time.Time:
		text = v.Format(time.DateTime)
	case []byte:
		text = string(v)
	case string:
		text = v
	default:
		return fmt.Errorf("unexpected open_time type %T", value)
	}
	at, err := time.Parse(time.DateTime, text)
	if err != nil {
		return fmt.Errorf("parse open_time: %w", err)
	}
	return field.Set(ctx, dst, at)
}
