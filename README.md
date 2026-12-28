# TradeNest

TradeNest 是一个股票交易复盘工具，帮助股民记录买入、卖出、加仓和减仓，计算胜率、盈亏比与最大回撤，并分析股票、行业和策略的收益表现。

当前仓库包含 Go Web 服务、用户认证和交易记录模块。`internal/module/trade` 提供按用户隔离的交易增删改查，支持按股票和交易动作筛选，按成交时间倒序分页。成交价使用十进制字符串，最多保留四位小数，成交数量为正整数。

## 目录结构

```text
cmd/                Cobra 命令入口、数据库和用户管理命令
configs/            TOML 配置
proto/              Protobuf 协议定义
pkg/gen/            Protobuf 和 Connect 生成代码
internal/app/       应用装配
internal/config/    配置加载与校验
internal/module/    领域模块和业务服务
internal/server/    HTTP 路由、静态文件与优雅关闭
internal/transport/v1/    Web 端 Connect RPC v1 接口
pkg/db/             GORM 泛型 DAO、过滤器与查询选项
web/                交易复盘管理后台静态页面
```

## 开发

环境要求是 Go 1.27 或更高版本。

```bash
go mod tidy
make web-install
make web-build
make test
go run ./cmd db migrate
go run ./cmd user create alice
make run
```

开发时可以用 `make dev` 代替 `make run`。项目通过 `go tool gowatch` 启动后端，无需全局安装。
修改 Go 源码、TOML 配置或 `.env` 后，Gowatch 会自动重新编译并重启服务。
监听规则见 `gowatch.yml`，默认跳过 `web/` 和 `data/`。前端开发可另开终端执行 `make web-dev`。

协议代码生成：

```bash
make generate
```

服务默认监听 `http://127.0.0.1:8080`，健康检查地址是 `GET /healthz`。构建前端后，打开服务地址即可进入后台登录页。

登录接口使用 Connect 协议，服务定义是 `tradenest.auth.v1.AuthService`，包括 `Login`、`Logout` 和 `CurrentSession` 三个 unary RPC。

交易记录默认每页显示 20 条，可切换为 10、50 或 100 条。切换筛选条件或每页条数后从第一页开始显示。

### 自选行情

登录后进入「自选行情」，输入沪深 A 股六位代码（如 `600519`、`000001`）、港股五位代码（如 `00700`）或美股字母代码（如 `AAPL`）。也可以输入带市场前缀的 `SH.600519`、`SZ.000001`、`HK.00700` 或 `US.AAPL`。

添加时，后端向腾讯公开行情接口 `https://qt.gtimg.cn` 发送股票代码，获取有效报价后保存关注关系和首笔快照。无需配置密钥。页面打开时读取已存行情，点击「刷新行情」可批量获取最新报价。接口可能延迟或不可用，刷新失败的股票仍显示上次报价。报价时间按交易所当地时间显示，沪深成交量以手计，港美股以股计。

关注列表按用户隔离。行情快照由所有用户共享，按市场、代码和报价时间去重。取消关注会保留历史快照。行情不会自动改写持仓的现价。登录后可调用 `tradenest.market.v1.MarketService` 的 `ListWatchlist`、`FollowStock`、`UnfollowStock` 和 `RefreshQuotes`，刷新结果中的 `failedSymbols` 列出未获取有效报价的代码。

快照表 `market_quotes` 和三张 K 线表各自使用自增主键 `id`，并以 `(symbol, open_time)` 为联合唯一键。重复同步同一代码和时间的数据会保留原 ID。

快照的 `open_time` 为 UTC 的 `DATETIME`，保留报价时间到秒。接口通过 `quotedAt` 返回交易所当地时间。

### 分钟线、小时线和日线

分钟线、小时线和日线分别存储在 `market_kline_minute`、`market_kline_hour` 和 `market_kline_day`。三张表的 `open_time` 使用 `DATETIME` 存储 UTC 时间。页面拉取区间和结果使用北京时间。

小时线按交易所当地整点划分，日线按当地零点划分，沪深和港股使用北京时间，美股使用纽约时间（含夏令时）。例如北京时间 09:30 的港股行情归入 09:00 开始的小时线。

交易期间只写入分钟线。小时结束或当日收盘后预留 3 分钟接收延迟行情，随后在下一次检查时保存已结束的小时线和日线。按常规收盘时间计算，沪深为 15:00，港股和美股为当地 16:00。收盘时刻标记的分钟也计入当天。服务启动时会从库内已有分钟线补齐缺失的已结束周期，午休和收盘后无需等待下一笔行情。补录或修正已结算的分钟时，同一事务内更新受影响的小时线和已收盘日线。

登录后调用 `POST /tradenest.market.v1.MarketService/GetKLines`，例如 `{"symbol":"US.AAPL","date":"2025-07-07"}`。仅可查询本人自选股，省略 `date` 默认查询交易所当地今天。返回 `hours` 和 `day`，其中 `openTime` 为 UTC 时间。已保存的周期直接读取，未结算的小时按分钟线临时计算，当天日线合并已保存和临时小时线。临时结果标记 `provisional: true`，查询不会写入数据库。

聚合只使用已有分钟，缺失的分钟不会补齐。开盘取首分钟开盘价，收盘取末分钟收盘价，成交量求和。任一分钟缺少最高价或最低价时，对应的极值留空。来源不一致时标记为 `mixed`。

默认启用 `[market] minute_sync = true`。服务运行期间，每分钟按交易所当地工作日和交易时段同步全部用户关注的股票，按代码去重，收盘后继续半小时以接收延迟行情。节假日以数据源实际返回为准。多实例部署建议仅保留一个实例自动拉取分钟线，其他实例设置 `TRADENEST_MARKET_MINUTE_SYNC=false`。该开关不影响手动拉取和库内 K 线结算。

在「自选行情 → 拉取分钟线」选择单只或全部自选股，按北京时间填写起止分钟（包含两端），点击「开始拉取」。页面显示实际同步条数、来源和时间范围。对应的 `MarketService.PullMinutes` 接收 `symbol`（空表示全部自选股）、`start` 和 `end`（精确到分钟的 RFC 3339 时间，如 `2026-12-28T09:30:00+08:00`）。重复拉取只更新同一股票、同一分钟的记录，不改变定时任务。

东方财富提供最近最多 5 个交易日的开高低收及成交量。接口不可用时，腾讯分时提供沪深和港股最近最多 5 个交易日、美股最近 1 个交易日的分钟价与成交量，缺失的开高低留空，已存的完整行情优先保留。沪深成交量以手计，港美股以股计。数据可能延迟，区间超出覆盖范围时只保存实际返回的分钟。分钟线与腾讯快照独立存储。

### 券商

登录后进入「券商」查看各平台的持仓项数和交易笔数，点击数字可查看明细。预设富途牛牛、东方财富、支付宝。录入持仓或交易时也可填写其他平台名称，最多 64 个字符，留空归入「未指定」。相同证券在不同券商分别计算数量和成本，卖出只扣减所选券商的持仓。

变更持仓的券商不会改写历史交易。

`tradenest.trade.v1.TradeService.ListBrokers` 汇总当前用户已有记录的平台，`ListTrades` 可传入 `broker` 按券商筛选。

### 我的持仓

登录后进入「我的持仓 → 新增持仓」，选择股票、基金或 ETF，填写代码、币种、持仓数量和单位成本，名称与现价（基金为单位净值）选填。数量须大于零，价格和成本可为零，最多支持 6 位小数。支持人民币、港元和美元。

港元持仓的代码自动加上 `HK.` 前缀（如 `HK.00700`），美元持仓自动加上 `US.` 前缀（如 `US.AAPL`），人民币持仓保持原格式。手动录入、记录交易和富途导入时，带前缀和不带前缀的代码匹配同一持仓。交易流水代码保持原样。

每个用户在同一券商、资产类型、代码和币种下只保留一条持仓，可在列表中编辑或删除。现价或净值需手动更新，填写后按原币种显示市值和浮动盈亏，成本为零时不计算收益率。总览展示最近更新的四条持仓。

「记录交易」调用 `CreateTrade`，交易与持仓在同一事务内保存。买入、加仓按数量加权计算单位成本，卖出、减仓保持单位成本，清仓时移除持仓。持仓不足会拒绝保存。补录历史交易会直接调整当前持仓。

登录后可调用 `tradenest.trade.v1.TradeService` 的 `ListHoldings`、`SaveHolding` 和 `DeleteHolding`。保存时省略 ID 或传零表示新增，传已有 ID 表示完整更新，数量和价格使用十进制字符串。

### 导入富途牛牛交易记录

登录后台，进入「交易记录 → 导入交易记录」，选择「富途牛牛」，上传导出的交易历史 CSV。支持带 BOM 的 UTF-16 制表符文件及 UTF-8 文件，单次最多 2 MB、10,000 条订单。预览显示前五笔可导入订单，确认后整批写入当前账户。

- 按「已成交」数量记录买入和卖出，跳过零成交订单。文件中的订单价格和下单时间可能与实际成交均价和成交时刻不同。列表按文件标注的市场时区显示。
- 确认导入时，仅新增的订单按下单时间先后更新富途牛牛的持仓。未提供资产类型时按代码及币种匹配该券商已有持仓，无匹配按股票建仓，匹配多个类型或持仓不足时整批回滚。请避免重复录入已包含在期初持仓中的历史交易。
- 文件没有独立订单号。系统按用户、来源、市场、币种、代码、方向、下单时间、订单价格、已成交数量和同一文件内相同记录的出现次序去重。同一订单的成交数量或价格发生变化时会被视为新记录。
- 交易接口为 `tradenest.trade.v1.TradeService` 的 `ImportTrades` 和 `ListTrades`，都需要有效登录会话。`ImportTrades` 默认只预览，传入 `confirm=true` 才会保存。

### 自动建表

先创建 MySQL 数据库并配置 `[database]`，然后在项目根目录执行以下命令。

```bash
go run ./cmd db migrate --config configs/config.toml
```

命令使用 GORM AutoMigrate 按当前模型初始化用户、会话、交易、持仓、关注、行情快照及三张 K 线表。请使用空数据库进行首次初始化。
可重复执行，已有表的字段和索引可能会随模型变更而更新。执行时无需启动 HTTP 服务，也不会创建用户。

### 新增用户

先创建 MySQL 数据库并配置连接，再执行以下命令。无需启动 HTTP 服务。

```bash
go run ./cmd user create alice --config configs/config.toml
```

终端会隐藏密码输入并要求确认。用户名最长 191 个字符，密码不能为空或全为空白，最长 72 字节。
命令会初始化用户和会话表，用 bcrypt 保存密码哈希。新账号可直接登录，同名账号会报错并保留原密码。
脚本可用 `--password-stdin` 从标准输入读取一行密码，例如从受保护的文件读取：

```bash
go run ./cmd user create alice --password-stdin < /run/secrets/alice_password
```

### 服务配置

配置文件是 `configs/config.toml`。配置项可以用 `TRADENEST_` 前缀的环境变量覆盖，例如：

```bash
TRADENEST_ADMIN_PORT=9080 go run ./cmd serve
```

管理端的监听地址由 `[admin]` 下的 `host` 和 `port` 设置，对应 `TRADENEST_ADMIN_HOST` 和
`TRADENEST_ADMIN_PORT`。所有端点共用 `[server]` 下的 `shutdown_timeout`。
旧版 `[server]` 地址配置和 `TRADENEST_SERVER_HOST`、`TRADENEST_SERVER_PORT` 仍可使用。
进程环境变量优先于 `.env`，`.env` 优先于 TOML。同一来源中优先使用管理端的新配置名。

认证配置还支持 `TRADENEST_AUTH_SESSION_TIMEOUT`，例如 `24h`。也可以设置
`TRADENEST_WEB_STATIC_DIR`，让服务提供另一个包含 `index.html` 的前端目录。

认证数据使用 MySQL 持久化，数据库配置位于 `[database]`，也支持
`TRADENEST_DATABASE_HOST`、`TRADENEST_DATABASE_PORT`、`TRADENEST_DATABASE_USERNAME`、
`TRADENEST_DATABASE_PASSWORD` 和 `TRADENEST_DATABASE_NAME` 等环境变量。登录使用数据库中的启用账号。

## Docker Compose

生产镜像会在构建阶段编译前端，并通过 `deployments/docker-compose.yml` 启动服务：

```bash
docker compose -f deployments/docker-compose.yml up --build -d
```

管理后台默认访问 `http://localhost:8080`。可以用 `TRADENEST_PORT` 修改宿主机端口。

开发模式会挂载源码，在容器内运行 Gowatch 自动重启后端：

```bash
docker compose -f deployments/docker-compose.yml \
  -f deployments/docker-compose.dev.yml up --build
```
