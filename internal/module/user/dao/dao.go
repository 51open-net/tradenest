package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/user/model"
)

func Init(i do.Injector) (err error) {
	dbConn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return
	}

	if err = Migrate(dbConn); err != nil {
		return
	}

	do.ProvideValue(i, NewUserDao(dbConn))
	do.ProvideValue(i, NewSessionDao(dbConn))
	return nil
}

// Migrate prepares the account and session tables.
func Migrate(dbConn *gorm.DB) error {
	return dbConn.AutoMigrate(&model.User{}, &model.Session{})
}
