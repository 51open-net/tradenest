package db

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// HasRecrods is kept for compatibility. Use HasRecords in new code.
func HasRecrods(total int64, page int64, pageSize int64) bool {
	return HasRecords(total, page, pageSize)
}

func HasRecords(total int64, page int64, pageSize int64) bool {
	if total == 0 {
		return false
	}
	if pageSize > 0 && page > 0 {
		return total > (page-1)*pageSize
	}
	return true
}

// EscapeField quotes a field name to avoid conflicts with SQL keywords.
func EscapeField(field string) string {
	if strings.Contains(field, "(") || strings.Contains(field, "->") {
		return field
	}
	if arr := strings.Split(field, "."); len(arr) == 2 {
		return fmt.Sprintf("%s.`%s`", arr[0], arr[1])
	}
	return fmt.Sprintf("`%s`", field)
}

func IsRecordNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

func IsDBError(err error) bool {
	return err != nil && !errors.Is(err, gorm.ErrRecordNotFound)
}

// IsDbError is kept for compatibility. Use IsDBError in new code.
func IsDbError(err error) bool {
	return IsDBError(err)
}
