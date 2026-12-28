package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/dao"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type Service struct {
	trades   trade.TradeDAO
	holdings *db.BaseDAO[model.Holding, model.HoldingFilter]
}

func New(i do.Injector) (trade.Service, error) {
	conn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return nil, fmt.Errorf("get trade database: %w", err)
	}
	return &Service{trades: dao.NewTradeDao(conn), holdings: db.NewBaseDAO[model.Holding, model.HoldingFilter](conn)}, nil
}

func (s *Service) ListBrokers(ctx context.Context, userID int64) ([]model.Broker, error) {
	if err := checkUser(ctx, userID); err != nil {
		return nil, err
	}
	return s.trades.ListBrokers(ctx, userID)
}

func normalizeBroker(name *string, invalid error) error {
	*name = strings.TrimSpace(*name)
	if *name == "" {
		*name = model.UnspecifiedBroker
	}
	if !utf8.ValidString(*name) || utf8.RuneCountInString(*name) > 64 || strings.ContainsAny(*name, "\r\n\t\x00") {
		return fmt.Errorf("%w: 券商名称须为单行，最多 64 个字符", invalid)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, userID int64, details model.Details) (*model.Trade, error) {
	if err := checkUser(ctx, userID); err != nil {
		return nil, err
	}
	if err := normalize(&details); err != nil {
		return nil, err
	}
	details.Symbol = strings.ToUpper(details.Symbol)
	details.Name = strings.TrimSpace(details.Name)
	details.Currency = strings.ToUpper(strings.TrimSpace(details.Currency))
	if details.AssetType == "" {
		details.AssetType = "stock"
	}
	if details.Currency == "" {
		details.Currency = "CNY"
	}
	if !utf8.ValidString(details.Name) || utf8.RuneCountInString(details.Name) > 128 {
		return nil, fmt.Errorf("%w: 名称不能超过 128 个字符", trade.ErrInvalidTrade)
	}
	if details.AssetType != "stock" && details.AssetType != "fund" && details.AssetType != "etf" {
		return nil, fmt.Errorf("%w: 请选择股票、基金或 ETF", trade.ErrInvalidTrade)
	}
	if details.Currency != "CNY" && details.Currency != "HKD" && details.Currency != "USD" {
		return nil, fmt.Errorf("%w: 币种无效", trade.ErrInvalidTrade)
	}
	record := &model.Trade{UserID: userID, Details: details}
	if _, err := s.trades.Record(ctx, []*model.Trade{record}); err != nil {
		if errors.Is(err, trade.ErrInvalidTrade) {
			return nil, err
		}
		return nil, fmt.Errorf("create trade: %w", err)
	}
	return record, nil
}

func (s *Service) Get(ctx context.Context, userID, id int64) (*model.Trade, error) {
	filter, err := recordFilter(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	record, err := s.trades.FindOne(ctx, filter)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, trade.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get trade: %w", err)
	}
	return record, nil
}

func (s *Service) List(ctx context.Context, userID int64, opts trade.ListOptions) (trade.ListResult, error) {
	if err := checkUser(ctx, userID); err != nil {
		return trade.ListResult{}, err
	}
	if opts.Action != "" && !validAction(opts.Action) {
		return trade.ListResult{}, fmt.Errorf("%w: unsupported action", trade.ErrInvalidTrade)
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}
	opts.PageSize = min(opts.PageSize, 100)
	filter := &model.TradeFilter{
		Broker: db.Eq(strings.TrimSpace(opts.Broker), db.OmitIfZero[string]()),
		UserID: db.Eq(userID),
		Symbol: db.Eq(strings.TrimSpace(opts.Symbol), db.OmitIfZero[string]()),
		Action: db.Eq(opts.Action, db.OmitIfZero[model.Action]()),
	}
	total, err := s.trades.Count(ctx, filter)
	if err != nil {
		return trade.ListResult{}, fmt.Errorf("count trades: %w", err)
	}
	lastPage := 1 + (total-1)/opts.PageSize
	page := max(1, min(opts.Page, lastPage))
	records, err := s.trades.Find(ctx, filter, db.WithOrder("-traded_at,-id", nil), db.WithPaging(page, opts.PageSize))
	if err != nil {
		return trade.ListResult{}, fmt.Errorf("list trades: %w", err)
	}
	return trade.ListResult{Records: records, Total: total, Page: page, PageSize: opts.PageSize}, nil
}

func (s *Service) Update(ctx context.Context, userID, id int64, details model.Details) error {
	filter, err := recordFilter(ctx, userID, id)
	if err != nil {
		return err
	}
	if err := normalize(&details); err != nil {
		return err
	}
	rows, err := s.trades.Update(ctx, filter, map[string]any{
		"symbol": details.Symbol, "action": details.Action, "price": details.Price,
		"quantity": details.Quantity, "strategy": details.Strategy,
		"note": details.Note, "traded_at": details.TradedAt,
	})
	if err != nil {
		return fmt.Errorf("update trade: %w", err)
	}
	if rows == 0 {
		// MySQL can report zero changed rows for an identical update.
		_, err = s.Get(ctx, userID, id)
	}
	return err
}

func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	filter, err := recordFilter(ctx, userID, id)
	if err != nil {
		return err
	}
	rows, err := s.trades.Delete(ctx, filter)
	if err != nil {
		return fmt.Errorf("delete trade: %w", err)
	}
	if rows == 0 {
		return trade.ErrNotFound
	}
	return nil
}

func checkUser(ctx context.Context, userID int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if userID <= 0 {
		return fmt.Errorf("%w: user ID must be positive", trade.ErrInvalidTrade)
	}
	return nil
}

func recordFilter(ctx context.Context, userID, id int64) (*model.TradeFilter, error) {
	if err := checkUser(ctx, userID); err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, fmt.Errorf("%w: trade ID must be positive", trade.ErrInvalidTrade)
	}
	return &model.TradeFilter{UserID: db.Eq(userID), ID: db.Eq(id)}, nil
}

func validAction(action model.Action) bool {
	switch action {
	case model.ActionBuy, model.ActionSell, model.ActionAdd, model.ActionReduce:
		return true
	}
	return false
}

var pricePattern = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,4})?$`)

func normalize(d *model.Details) error {
	if err := normalizeBroker(&d.Broker, trade.ErrInvalidTrade); err != nil {
		return err
	}
	d.Symbol = strings.TrimSpace(d.Symbol)
	d.Strategy = strings.TrimSpace(d.Strategy)
	d.Note = strings.TrimSpace(d.Note)
	d.Price = strings.TrimSpace(d.Price)
	d.TradedAt = d.TradedAt.Local().Truncate(time.Millisecond)
	switch {
	case d.Symbol == "" || !utf8.ValidString(d.Symbol) || utf8.RuneCountInString(d.Symbol) > 64:
		return fmt.Errorf("%w: symbol must contain 1 to 64 characters", trade.ErrInvalidTrade)
	case !validAction(d.Action):
		return fmt.Errorf("%w: unsupported action", trade.ErrInvalidTrade)
	case !pricePattern.MatchString(d.Price) || strings.Trim(d.Price, "0.") == "":
		return fmt.Errorf("%w: price must be a positive decimal(20,4)", trade.ErrInvalidTrade)
	case d.Quantity <= 0:
		return fmt.Errorf("%w: quantity must be positive", trade.ErrInvalidTrade)
	case !utf8.ValidString(d.Strategy) || utf8.RuneCountInString(d.Strategy) > 128:
		return fmt.Errorf("%w: strategy must contain at most 128 characters", trade.ErrInvalidTrade)
	case !utf8.ValidString(d.Note) || len(d.Note) > 65535:
		return fmt.Errorf("%w: note must be valid UTF-8 up to 65535 bytes", trade.ErrInvalidTrade)
	case d.TradedAt.Year() < 1000 || d.TradedAt.Year() > 9999:
		return fmt.Errorf("%w: trade time is outside the MySQL datetime range", trade.ErrInvalidTrade)
	}
	return nil
}
