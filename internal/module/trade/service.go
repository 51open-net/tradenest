package trade

import (
	"context"
	"errors"

	"github.com/51open-net/tradenest/internal/module/trade/model"
)

var (
	ErrInvalidTrade     = errors.New("invalid trade")
	ErrNotFound         = errors.New("trade not found")
	ErrInvalidHolding   = errors.New("invalid holding")
	ErrDuplicateHolding = errors.New("duplicate holding")
	ErrHoldingNotFound  = errors.New("holding not found")
)

type ListOptions struct {
	Broker   string
	Symbol   string
	Action   model.Action
	Page     int64
	PageSize int64
}

type ListResult struct {
	Records  []*model.Trade
	Total    int64
	Page     int64
	PageSize int64
}

const SourceFutu = "futu"

type ImportResult struct {
	Eligible int
	Skipped  int
	Imported int
	Preview  []*model.Trade
}

//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE

// Service scopes every operation to the authenticated user's ID.
type Service interface {
	ListBrokers(ctx context.Context, userID int64) ([]model.Broker, error)
	ListHoldings(ctx context.Context, userID int64) ([]*model.Holding, error)
	SaveHolding(ctx context.Context, userID int64, holding model.Holding) (int64, error)
	DeleteHolding(ctx context.Context, userID, id int64) error
	Import(ctx context.Context, userID int64, source string, file []byte, confirm bool) (ImportResult, error)
	Create(ctx context.Context, userID int64, details model.Details) (*model.Trade, error)
	Get(ctx context.Context, userID, id int64) (*model.Trade, error)
	List(ctx context.Context, userID int64, opts ListOptions) (ListResult, error)
	Update(ctx context.Context, userID, id int64, details model.Details) error
	Delete(ctx context.Context, userID, id int64) error
}
