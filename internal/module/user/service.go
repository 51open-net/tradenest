package user

import (
	"context"
	"errors"
	"time"

	"github.com/51open-net/tradenest/internal/module/user/model"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid session")
)

type Session struct {
	ID        string
	User      model.User
	ExpiresAt time.Time
}

//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE

type Service interface {
	Login(context.Context, string, string) (Session, error)
	Current(context.Context, string) (Session, error)
	Logout(context.Context, string) error
}
