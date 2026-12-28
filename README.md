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

### 我的持仓

升级后先执行 `go run ./cmd db migrate`。登录后进入「我的持仓 → 新增持仓」，选择股票、基金或 ETF，填写代码、币种、持仓数量和单位成本，名称与现价（基金为单位净值）选填。数量须大于零，价格和成本可为零，最多支持 6 位小数。支持人民币、港元和美元。

每个用户在同一资产类型、代码和币种下只保留一条持仓，可在列表中编辑或删除。现价或净值需手动更新，填写后按原币种显示市值和浮动盈亏，成本为零时不计算收益率。总览展示最近更新的四条持仓。

「记录交易」调用 `CreateTrade`，交易与持仓在同一事务内保存。买入、加仓按数量加权计算单位成本，卖出、减仓保持单位成本，清仓时移除持仓。持仓不足会拒绝保存。升级需为 `trade_records` 增加 `asset_type` 列。升级前的流水不会自动重算持仓，补录历史交易会直接调整当前持仓。

登录后可调用 `tradenest.trade.v1.TradeService` 的 `ListHoldings`、`SaveHolding` 和 `DeleteHolding`。保存时省略 ID 或传零表示新增，传已有 ID 表示完整更新，数量和价格使用十进制字符串。

### 导入富途牛牛交易记录

登录后台，进入「交易记录 → 导入交易记录」，选择「富途牛牛」，上传导出的交易历史 CSV。支持带 BOM 的 UTF-16 制表符文件及 UTF-8 文件，单次最多 2 MB、10,000 条订单。预览显示前五笔可导入订单，确认后整批写入当前账户。

- 按「已成交」数量记录买入和卖出，跳过零成交订单。文件中的订单价格和下单时间可能与实际成交均价和成交时刻不同。列表按文件标注的市场时区显示。
- 确认导入时，仅新增的订单按下单时间先后更新持仓。未提供资产类型时按代码及币种匹配已有持仓，无匹配按股票建仓，匹配多个类型或持仓不足时整批回滚。请避免重复录入已包含在期初持仓中的历史交易。
- 文件没有独立订单号。系统按用户、来源、市场、币种、代码、方向、下单时间、订单价格、已成交数量和同一文件内相同记录的出现次序去重。同一订单的成交数量或价格发生变化时会被视为新记录。
- 交易接口为 `tradenest.trade.v1.TradeService` 的 `ImportTrades` 和 `ListTrades`，都需要有效登录会话。`ImportTrades` 默认只预览，传入 `confirm=true` 才会保存。

### 自动建表

先创建 MySQL 数据库并配置 `[database]`，然后在项目根目录执行以下命令。

```bash
go run ./cmd db migrate --config configs/config.toml
```

命令使用 GORM AutoMigrate 创建缺失的用户表 `user_users`、会话表 `user_sessions`、交易表 `trade_records` 和持仓表 `trade_holdings`。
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
