package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/user"
	"github.com/51open-net/tradenest/internal/module/user/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type sessionDAO struct {
	*db.BaseDAO[model.Session, model.SessionFilter]
}

func NewSessionDao(dbConn *gorm.DB) user.SessionDAO {
	return &sessionDAO{BaseDAO: db.NewBaseDAO[model.Session, model.SessionFilter](dbConn)}
}
