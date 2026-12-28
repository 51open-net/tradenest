package model

import (
	"database/sql"
	"time"

	"github.com/51open-net/tradenest/pkg/db"
)

type Session struct {
	db.Model
	UserID    int64        `gorm:"type:bigint unsigned;not null;index:idx_auth_sessions_user"`
	SessionID string       `gorm:"type:char(43);not null;uniqueIndex:uk_auth_sessions_session_id"`
	ExpiresAt time.Time    `gorm:"type:datetime(3);not null;index:idx_auth_sessions_expires"`
	RevokedAt sql.NullTime `gorm:"type:datetime(3);index:idx_auth_sessions_revoked"`
}

func (Session) TableName() string { return "user_sessions" }

type SessionFilter struct {
	ID        db.F[int64]
	UserID    db.F[int64]
	SessionID db.F[string]
	ExpiresAt db.F[time.Time]
	RevokedAt db.F[sql.NullTime]
}
