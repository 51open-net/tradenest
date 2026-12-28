package trade

import (
	"context"

	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/pkg/db"
)

//go:generate mockgen -source $GOFILE -destination ./dao_mock.go -package $GOPACKAGE

type TradeDAO interface {
	ListBrokers(context.Context, int64) ([]model.Broker, error)
	Record(context.Context, []*model.Trade) (int64, error)
	FindOne(context.Context, *model.TradeFilter, ...db.Option) (*model.Trade, error)
	Find(context.Context, *model.TradeFilter, ...db.Option) ([]*model.Trade, error)
	Count(context.Context, *model.TradeFilter, ...db.Option) (int64, error)
	Update(context.Context, *model.TradeFilter, map[string]any) (int64, error)
	Delete(context.Context, *model.TradeFilter) (int64, error)
}
