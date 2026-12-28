package service

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
)

const maxImportBytes = 2 << 20

func (s *Service) Import(ctx context.Context, userID int64, source string, file []byte, confirm bool) (trade.ImportResult, error) {
	var result trade.ImportResult
	if err := checkUser(ctx, userID); err != nil {
		return result, err
	}
	if source != trade.SourceFutu {
		return result, fmt.Errorf("%w: 请选择富途牛牛数据", trade.ErrInvalidTrade)
	}
	if len(file) == 0 || len(file) > maxImportBytes {
		return result, fmt.Errorf("%w: 文件不能为空或超过 2 MB", trade.ErrInvalidTrade)
	}
	records, skipped, err := parseFutu(ctx, userID, file)
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, fmt.Errorf("%w: %w", trade.ErrInvalidTrade, err)
	}
	result.Eligible, result.Skipped = len(records), skipped
	if !confirm {
		result.Preview = records[:min(5, len(records))]
		return result, nil
	}
	if len(records) > 0 {
		count, err := s.trades.Record(ctx, records)
		if err != nil {
			if errors.Is(err, trade.ErrInvalidTrade) {
				return trade.ImportResult{}, err
			}
			return trade.ImportResult{}, fmt.Errorf("import trades: %w", err)
		}
		result.Imported = int(count)
	}
	return result, nil
}

func parseFutu(ctx context.Context, userID int64, file []byte) ([]*model.Trade, int, error) {
	// Futu exports tab-separated UTF-16 with a BOM despite the .csv extension.
	text, _, err := transform.Bytes(unicode.BOMOverride(unicode.UTF8.NewDecoder()), file)
	if err != nil || !utf8.Valid(text) || strings.ContainsAny(string(text), "\x00\ufffd") {
		return nil, 0, errors.New("文件编码无效，请选择富途牛牛导出的原始 CSV")
	}
	content := string(text)
	r := csv.NewReader(strings.NewReader(content))
	if first, _, _ := strings.Cut(content, "\n"); strings.Contains(first, "\t") {
		r.Comma = '\t'
	}
	header, err := r.Read()
	r.FieldsPerRecord = -1
	if err != nil {
		return nil, 0, errors.New("无法读取表头，请选择富途牛牛交易历史 CSV")
	}
	cols := make(map[string]int)
	for i, h := range header {
		h = strings.TrimSpace(h)
		if _, exists := cols[h]; exists && h != "" {
			return nil, 0, errors.New("表头存在重复列")
		}
		cols[h] = i
	}
	for _, h := range []string{"方向", "代码", "名称", "订单价格", "交易状态", "已成交", "下单时间", "市场", "币种"} {
		if _, ok := cols[h]; !ok {
			return nil, 0, fmt.Errorf("富途牛牛交易历史缺少「%s」列", h)
		}
	}

	var records []*model.Trade
	skipped := 0
	seen := make(map[string]int)
	zones := make(map[string]*time.Location)
	for {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		// Futu appends an extra tab to data rows, but not to the header.
		if len(row) == len(header)+1 && row[len(header)] == "" {
			row = row[:len(header)]
		}
		if err != nil || len(row) != len(header) {
			return nil, 0, fmt.Errorf("第 %d 条记录格式错误，请检查列数和分隔符", len(records)+skipped+1)
		}
		if len(records)+skipped >= 10000 {
			return nil, 0, errors.New("每次最多导入 10000 条订单")
		}
		line, _ := r.FieldPos(0)
		get := func(h string) string { return strings.TrimSpace(row[cols[h]]) }
		record, err := futuOrder(get, zones)
		if err != nil {
			return nil, 0, fmt.Errorf("第 %d 行出现错误，%w", line, err)
		}
		if record == nil {
			skipped++
			continue
		}
		record.UserID = userID
		// The export has no order ID. Retain identical orders within one file.
		key := fmt.Sprintf("%s|%q|%q|%q|%s|%d|%s|%d", record.Source, record.Market, record.Currency, record.Symbol, record.Action, record.TradedAt.Unix(), record.Price, record.Quantity)
		seen[key]++
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s|%d", key, seen[key]))))
		record.ImportKey = &hash
		records = append(records, record)
	}
	if len(records)+skipped == 0 {
		return nil, 0, errors.New("文件中没有订单")
	}
	return records, skipped, nil
}

var groupedNumber = regexp.MustCompile("^[0-9]{1,3}(,[0-9]{3})+(\\.[0-9]+)?$")

func ungroup(value string) string {
	if groupedNumber.MatchString(value) {
		return strings.ReplaceAll(value, ",", "")
	}
	return value
}

func futuOrder(get func(string) string, zones map[string]*time.Location) (*model.Trade, error) {
	quantity, err := strconv.ParseInt(ungroup(get("已成交")), 10, 64)
	if err != nil || quantity < 0 {
		return nil, errors.New("已成交数量须为非负整数")
	}
	if quantity == 0 {
		if get("交易状态") == "全部成交" {
			return nil, errors.New("全部成交订单的已成交数量为零")
		}
		return nil, nil
	}
	var action model.Action
	switch get("方向") {
	case "买入":
		action = model.ActionBuy
	case "卖出":
		action = model.ActionSell
	default:
		return nil, errors.New("只支持买入或卖出")
	}
	price := ungroup(get("订单价格"))
	if !pricePattern.MatchString(price) || strings.Trim(price, "0.") == "" {
		return nil, errors.New("订单价格须为正数，最多四位小数")
	}
	whole, fraction, _ := strings.Cut(price, ".")
	price = strings.TrimLeft(whole, "0")
	if price == "" {
		price = "0"
	}
	price += "." + (fraction + "0000")[:4]
	stamp, suffix, _ := strings.Cut(get("下单时间"), "(")
	var zone string
	switch suffix {
	case "香港)":
		zone = "Asia/Hong_Kong"
	case "美东)":
		zone = "America/New_York"
	case "北京)", "上海)":
		zone = "Asia/Shanghai"
	default:
		return nil, errors.New("下单时间缺少可识别的香港、美东或北京时间标记")
	}
	if zones[zone] == nil {
		zones[zone], err = time.LoadLocation(zone)
		if err != nil {
			return nil, errors.New("无法加载市场时区")
		}
	}
	at, err := time.ParseInLocation(time.DateTime, strings.TrimSpace(stamp), zones[zone])
	if err != nil {
		return nil, errors.New("下单时间格式错误")
	}
	record := &model.Trade{
		Source: trade.SourceFutu, Market: get("市场"), TimeZone: zone,
		Details: model.Details{Broker: model.FutuBroker, Symbol: get("代码"), Name: get("名称"), Currency: get("币种"), Action: action, Price: price, Quantity: quantity, TradedAt: at},
	}
	if utf8.RuneCountInString(record.Name) > 128 || utf8.RuneCountInString(record.Market) > 32 || utf8.RuneCountInString(record.Currency) > 16 {
		return nil, errors.New("名称、市场或币种过长")
	}
	if err := normalize(&record.Details); err != nil {
		return nil, errors.New("请检查股票代码和下单时间")
	}
	return record, nil
}
