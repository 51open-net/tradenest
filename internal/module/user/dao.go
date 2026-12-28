package user

import (
	"context"

	"github.com/51open-net/tradenest/internal/module/user/model"
	"github.com/51open-net/tradenest/pkg/db"
)

//go:generate mockgen -source $GOFILE -destination ./dao_mock.go -package $GOPACKAGE

type UserDAO interface {
	Create(context.Context, *model.User, ...db.Option) error
	FindOne(context.Context, *model.UserFilter, ...db.Option) (*model.User, error)
	FindOneByID(context.Context, int64) (*model.User, error)
}

type SessionDAO interface {
	Create(context.Context, *model.Session, ...db.Option) error
	FindOne(context.Context, *model.SessionFilter, ...db.Option) (*model.Session, error)
	Update(context.Context, *model.SessionFilter, map[string]any) (int64, error)
}
