package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/user"
	"github.com/51open-net/tradenest/internal/module/user/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type userDAO struct {
	*db.BaseDAO[model.User, model.UserFilter]
}

func NewUserDao(dbConn *gorm.DB) user.UserDAO {
	return &userDAO{BaseDAO: db.NewBaseDAO[model.User, model.UserFilter](dbConn)}
}
