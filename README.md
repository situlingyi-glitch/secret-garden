# 神秘花园 Secret Garden · 开发脚手架

全球短剧 + AI 创作社区平台的**可运行开发骨架**，对齐架构 v1.10 与 API-OUTLINE v1.10。

> 当前阶段定位：只搭地基，不实现业务。账本、解锁、支付、AI、社区等能力全部为接口占位（返回 `501 NOT_IMPLEMENTED`），数据库只有表结构与约束，没有业务逻辑与种子数据。

## 1. 技术栈

| 层 | 选型 | 说明 |
| --- | --- | --- |
| 语言 | Go 1.23（CI 与 Dockerfile 口径） | 本地更高版本亦可编译 |
| HTTP | Gin | 中间件模型与 Koa 接近，团队心智可平移 |
| 数据访问 | pgx v5（连接池） | 后续按 sqlc 生成查询，事务显式可控 |
| 迁移 | golang-migrate | `cmd/migrate` 封装，expand/contract |
| 缓存 / 队列后端 | Redis 7 | 会话、限流、幂等键、榜单、Asynq 后端 |
| 对象存储 | MinIO（S3 兼容） | 本地依赖，代码暂未接入 |
| 日志 | log/slog | 结构化 JSON，字段口径对齐架构 §11.1 |
| 数据库 | PostgreSQL 16 | 单一逻辑数据面，按 `country_code` 逻辑隔离 |

## 2. 目录结构

```
secret-garden-scaffold/
├── cmd/
│   ├── api/                 # 同步链路：读、下单、解锁、任务提交、后台写
│   ├── worker/              # 异步链路：AI 调用、转码、通知、对账、outbox 投递
│   ├── cron/                # 定时任务：汇率、分账、榜单快照、清理
│   └── migrate/             # 迁移工具（golang-migrate 封装）
├── internal/
│   ├── app/                 # 依赖组装：Runtime（config/db/redis）+ Modules（12 模块）
│   ├── modules/             # 12 个业务模块，每个模块只有 api/（契约）与占位实现
│   │   ├── identity/
│   │   │   ├── api/api.go   # 对外接口 + DTO（其他模块只能 import 这一层）
│   │   │   └── module.go    # 占位实现，全部返回 NOT_IMPLEMENTED
│   │   ├── region/  content/  playback/  commerce/  ledger/  ai/
│   │   └── community/  messaging/  moderation/  admin/  platform/
│   ├── platform/            # 进程级基础设施
│   │   ├── config/          # 环境变量 + .env 加载与校验
│   │   ├── logger/          # slog 封装
│   │   ├── db/              # pgxpool 创建与健康检查
│   │   ├── redis/           # go-redis 客户端
│   │   ├── outbox/          # 事务性发件箱接口（骨架阶段空投递）
│   │   ├── httpserver/      # 统一响应、RequestID、访问日志、Recovery、探针、优雅关闭
│   │   └── apperr/          # 统一错误结构与全量错误码表
│   └── transport/httpapi/   # 路由注册：健康检查 + /api/v1 全部分组（501 占位）
├── migrations/              # 000001_init.up/down.sql
├── docker-compose.yml       # Postgres + Redis + MinIO + 桶初始化
├── .env.example
├── Makefile
├── Dockerfile               # 多阶段构建，api/worker/cron 同镜像
└── .github/workflows/ci.yml # gofmt + vet + build + test + compose 校验
```

## 3. 模块边界（代码评审强制项）

12 个模块与架构 §1.3 一一对应：

| # | 模块 | 目录 | 职责 | 对外接口 |
| --- | --- | --- | --- | --- |
| 1 | identity | `internal/modules/identity` | 注册登录、会话、游客令牌 | `Register` / `Login` / `IssueGuestToken` |
| 2 | region | `internal/modules/region` | 国家档案、币种税费、渠道开关 | `GetRegion` / `GetFXRates` |
| 3 | content | `internal/modules/content` | 剧集元数据、版权、可见性 | `ListDramas` / `GetDrama` / `ListEpisodes` |
| 4 | playback | `internal/modules/playback` | 播放令牌、进度、字幕 | `IssuePlayToken` / `ReportProgress` |
| 5 | commerce | `internal/modules/commerce` | 套餐订单、渠道适配、回调退款 | `CreateOrder` / `QuoteRefund` / `HandleWebhook` |
| 6 | ledger | `internal/modules/ledger` | 账户、凭证、分录、批次、解锁权益 | `Wallet` / `ListLots` / `QuoteUnlock` / `Unlock` |
| 7 | ai | `internal/modules/ai` | 模型配置、任务编排、资产 | `Estimate` / `SubmitTask` / `GetTask` |
| 8 | community | `internal/modules/community` | 主页、帖子、Feed、互动、榜单 | `GetProfile` / `CreatePost` / `Feed` |
| 9 | messaging | `internal/modules/messaging` | 通知、私信、频控 | `ListNotifications` / `SendDirectMessage` |
| 10 | moderation | `internal/modules/moderation` | 机审、人审、举报、申诉、处罚 | `SubmitReport` / `OpenCase` |
| 11 | admin | `internal/modules/admin` | RBAC、审计、后台受控写 | `CheckPermission` / `PreviewSettlement` |
| 12 | platform | `internal/modules/platform` | i18n 词条、幂等组件、outbox 编排 | `Translate` / `SaveIdempotentResponse` |

依赖规则：

- 模块对外只暴露 `<module>/api` 的接口与 DTO；**禁止 import 其他模块的实现包或仓储**。
- 一个事务只落在一个模块内；跨模块一致性用 outbox 事件 + 幂等消费者，不做分布式事务。
- 允许方向：`admin → 各模块`、`commerce → ledger`、`ai → ledger`、`community → moderation/messaging`、`messaging → moderation`、`playback → content/ledger`；反向通过事件。
- 进程级基础设施（`internal/platform/*`）可被任何模块 import；`internal/modules/platform` 是第 12 个**业务模块**（i18n/幂等），与进程级基础设施不是一回事。
- `internal/app` 是唯一允许同时 import 全部模块的地方（依赖注入）。

## 4. 本地启动

### 4.1 前置

- Go 1.23+
- Docker + Docker Compose v2

### 4.2 步骤

```bash
cp .env.example .env          # 本地默认值可直接用
make up                       # 启动 Postgres / Redis / MinIO（并创建桶）
make migrate                  # 建表（000001_init）
make run                      # 启动 API，监听 :8080
```

另开终端验证：

```bash
curl -s localhost:8080/healthz | jq
curl -s localhost:8080/readyz | jq        # 探测 Postgres / Redis
curl -i localhost:8080/api/v1/dramas      # 501 NOT_IMPLEMENTED（占位）
```

其他进程：

```bash
make run-worker     # 异步 Worker（当前只保持连接与空转）
make run-cron       # 定时任务（当前无注册任务）
```

### 4.3 端口

| 服务 | 地址 | 凭据 |
| --- | --- | --- |
| API | http://localhost:8080 | — |
| Postgres | localhost:5432 | `secret_garden` / `secret_garden` |
| Redis | localhost:6379 | 无密码 |
| MinIO S3 | http://localhost:9000 | `minioadmin` / `minioadmin` |
| MinIO 控制台 | http://localhost:9001 | 同上 |

## 5. 数据库迁移

- 迁移文件：`migrations/000001_init.up.sql` / `000001_init.down.sql`，由 golang-migrate 执行并维护 `schema_migrations`。
- 常用命令：

```bash
make migrate                                  # 升级到最新
make migrate-down                             # 回滚最近 1 个
go run ./cmd/migrate -direction up -steps 1   # 只跑 1 个
```

- 初始 schema 覆盖 12 张表：`country_region`、`users`、`drama`、`episode`、`credit_lot`、`credit_txn`、`credit_entry`、`unlock_entitlement`、`payment_transaction`、`settlement_statement`、`settlement_line`、`settlement_adjustment`。
- 关键约束已按架构口径落到 DDL：
  - 积分 `bigint`、金额 `numeric(12,2)`；时间一律 `timestamptz`。
  - 批次守恒 `remaining + frozen <= granted`；`purchased` 批次不过期；非 paid 批次 `paid_amount = 0`。
  - 权益区间：`episode_id` 空值走区间唯一键 `(user_id, drama_id, covered_from_ep_no)`，单集走部分唯一索引。
  - 结算硬约束：`settlement_line.amount_usd >= 0`、`settlement_adjustment.amount_usd <= 0`、`payable_usd = current + carry`。
  - 支付硬隔离：`country_region` 与 `payment_transaction` 双重 CHECK 禁止 CN + crypto。
- 本阶段**未建** `credit_account`、`recharge_order`、`refund_order`、`content_contract`、`outbox_event` 等表，落地对应模块时按 expand 方式追加迁移，不修改 000001。

## 6. 测试与静态检查

```bash
make test       # go test ./... -count=1
make test-race  # 竞态检测
make lint       # gofmt 检查 + go vet
make build      # 编译 cmd/{api,worker,cron,migrate} 到 bin/
```

已覆盖的骨架测试：

- `config`：默认值与环境变量覆盖。
- `apperr`：错误码 → HTTP 状态映射、副本语义、`errors.As/Is`。
- `httpapi`：`/healthz`、`/readyz`（成功与依赖失败）、占位路由 501、未知路由 404。

## 7. API 约定

- 前缀 `/api/v1`；探针在根路径 `/healthz`、`/readyz`。
- 统一响应：

```json
{
  "code": "OK",
  "message": "",
  "data": {},
  "request_id": "req_…",
  "server_time": "2026-12-28T08:00:00Z"
}
```

- 错误：`code` 为稳定机器码，`message` 可直接展示，`data` 携带结构化补充（如 `shortage`）。
- HTTP 状态与业务码分离：业务失败默认 200；参数 400、未登录 401、无权限 403、并发 409、限流 429、未实现 501。
- 错误码常量集中在 `internal/platform/apperr/codes.go`，新增必须同步 API-OUTLINE §13。
- 已注册分组（全部 501 占位）：`/auth`、`/me`、`/config`、`/dramas`、`/episodes`、`/unlocks`、`/wallet`、`/orders`、`/webhooks/pay`、`/internal`、`/ai`、`/users`、`/posts`、`/community/uploads`、`/feed`、`/comments`、`/topics`、`/rank`、`/messages`、`/dm`、`/ws/dm`、`/reports`、`/appeals`、`/admin/*`。

## 8. CI 与镜像

- `.github/workflows/ci.yml`：PR / push 执行 gofmt 校验、`go vet`、`go build`、`go test`、`docker compose config`。
- `Dockerfile` 多阶段构建：构建阶段编译 `api/worker/cron/migrate`，运行阶段仅保留二进制与 `migrations/`，非 root 用户运行。
- 同一镜像不同入口：`ENTRYPOINT ["/app/api"]`，worker / cron 用 `command` 覆盖为 `/app/worker`、`/app/cron`。

## 9. 明确的未实现范围

- 账本内核：账户/凭证/分录/批次/冻结/结算/调账的具体 SQL 与事务。
- 解锁：试算、`quote_token` 校验、批次扣减、权益写入、幂等重放与 playToken 重签。
- 支付：渠道适配器（Stripe / PayPal / CN 四方 / crypto / mock）、回调验签、状态机、退款与对账。
- AI：供应商/模型配置、任务队列、冻结结算、产物存储。
- 社区与消息：发布、Feed、互动、私信、审核工作流。
- 鉴权中间件、区域解析中间件、限流、SSE/WS 的实际实现。
- 前端页面、对象存储客户端、真实外部服务调用。

## 10. 建议的下一步（对齐架构 §12 阶段 1）

1. T1.1：补鉴权中间件、RegionScope、幂等组件、outbox 落库与消费。
2. T1.4：`country_region` 种子数据 + `RegionScope` 强制过滤。
3. T1.3：账本内核（`credit_account`、凭证/分录/批次/冻结、场景枚举）。
4. T1.2：账号与注册风控。
5. T1.5 → T1.6 / T1.9：汇率、Stripe 单渠道、CN 四方 mock 与 Gate 开关。
6. T1.7 / T1.8：后台 RBAC + 审计、i18n 词条。
