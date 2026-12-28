package model

import "github.com/51open-net/tradenest/pkg/db"

type User struct {
	db.Model
	Username     string `gorm:"type:varchar(191);not null;uniqueIndex:uk_auth_users_username"`
	PasswordHash []byte `gorm:"type:varbinary(255);not null"`
	Status       string `gorm:"type:varchar(32);not null;default:'enabled';index:idx_auth_users_status"`
}

func (User) TableName() string { return "user_users" }

type UserFilter struct {
	ID       db.F[int64]
	Username db.F[string]
	Status   db.F[string]
}
