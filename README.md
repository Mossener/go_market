# 游戏商城管理系统

这是一个独立的 `Go + PostgreSQL` 游戏商城服务，适合给游戏运行时提供商品买卖、库存、玩家钱包和后台运营管理能力。

## 功能特性

- 玩家从商城购买物品。
- 玩家把物品出售回商城。
- 当库存低于稀缺阈值时自动提高买入价格。
- 使用 `min_price` 和 `max_price` 限制价格范围。
- 使用 PostgreSQL 事务锁保证同一物品的读写顺序。
- 使用 `request_id` 保证买卖请求幂等。
- 提供轻量后台页面用于创建商品、补库存、上下架和启停交易。

## 顺序与一致性

每个买入/卖出请求都会在 PostgreSQL `SERIALIZABLE` 事务中执行，并获取两类锁：

- 按物品维度的 `pg_advisory_xact_lock(hashtext(item_id))`，用于在多个服务实例之间串行化同一物品的交易。
- 库存行上的 `FOR UPDATE` 锁，用于在重新计算价格和更新库存前锁定当前库存。

因此，价格计算和库存变更会在同一个按物品排序的临界区内完成。两个玩家不能同时读取同一个旧库存，并以过期价格完成交易。

## 环境变量

- `DATABASE_URL`：PostgreSQL 连接串，必填。
- `HTTP_ADDR`：HTTP 监听地址，默认 `:8080`。
- `BUYBACK_RATIO`：玩家回售比例，默认 `0.70`。
- `TX_TIMEOUT`：单次数据库事务超时，默认 `5s`。
- `ADMIN_TOKEN`：后台管理接口 token，通过 `X-Admin-Token` 请求头传递。
- `ADMIN_IP_ALLOWLIST`：可选的后台 IP 白名单，逗号分隔，例如 `127.0.0.1,10.0.0.8`。

## 定价规则

- 当 `current_stock >= scarcity_threshold` 时，买入价等于 `base_price`。
- 当 `current_stock < scarcity_threshold` 时，买入价会根据缺货比例和 `price_sensitivity` 上涨。
- 卖出价使用 `buy_price * BUYBACK_RATIO`，并额外限制不超过 `base_price * 0.95`。
- 所有价格都会被限制在 `min_price` 和 `max_price` 之间。

## HTTP API

- `GET /healthz`
- `GET /v1/market/items`
- `GET /v1/market/items/{item_id}`
- `POST /v1/market/buy`
- `POST /v1/market/sell`
- `GET /v1/game/players/{player_id}/wallet`
- `POST /v1/game/players/{player_id}/wallet/credit`
- `GET /v1/game/players/{player_id}/inventory/{item_id}`
- `POST /v1/game/players/{player_id}/inventory`
- `POST /v1/admin/items`
- `GET /v1/admin/items`
- `PATCH /v1/admin/items/{item_id}/base-price`
- `POST /v1/admin/items/{item_id}/restock`
- `PATCH /v1/admin/items/{item_id}/listed`
- `PATCH /v1/admin/items/{item_id}/market-enabled`
- `GET /admin`

买入请求示例：

```json
{
  "request_id": "4f899643-6ca3-46b4-b702-19d4fbcb9108",
  "player_id": "player-001",
  "item_id": "iron_ore",
  "quantity": 5
}
```

创建商品示例：

```json
{
  "item_id": "silver_ore",
  "name": "Silver Ore",
  "base_price": 160,
  "min_price": 120,
  "max_price": 320,
  "scarcity_threshold": 25,
  "price_sensitivity": 1.4,
  "initial_stock": 80,
  "market_enabled": true,
  "is_listed": true
}
```

更新基础价格示例：

```json
{
  "base_price": 180
}
```

补库存示例：

```json
{
  "restock_quantity": 50
}
```

上下架示例：

```json
{
  "is_listed": false
}
```

启停交易示例：

```json
{
  "market_enabled": false
}
```

钱包充值示例：

```json
{
  "amount": 5000
}
```

发放玩家库存示例：

```json
{
  "item_id": "iron_ore",
  "quantity": 20
}
```

## 数据库初始化

启动服务前，需要先把 `migrations/001_init.sql` 应用到 PostgreSQL。

## Docker 启动

使用 Docker Compose 同时启动 PostgreSQL 和商城服务：

```powershell
$env:ADMIN_TOKEN = "dev-admin-token"
docker compose up --build
```

默认暴露：

- 后台页面：`http://127.0.0.1:18080/admin`
- 公开 API：`http://127.0.0.1:18080/v1/market/items`
- PostgreSQL：`localhost:55432`
- 数据库：`market_system`
- 用户：`postgres`
- 密码：`postgres`

应用容器内部使用下面的连接串访问数据库：

```text
postgres://postgres:postgres@postgres:5432/market_system?sslmode=disable
```

`migrations/001_init.sql` 会挂载到 PostgreSQL 第一次启动时的初始化目录，所以当数据库卷为空时，表结构和初始商品会自动创建。

如果宿主机端口已经被占用，可以在启动前覆盖端口：

```powershell
$env:MARKET_HTTP_PORT = "28080"
$env:POSTGRES_PORT = "55433"
docker compose up --build
```

## 幂等规则

`request_id` 只能被同一个 `operation + player_id + item_id + quantity` 组合重复使用。

如果调用方用同一个 `request_id` 提交了不同的交易数据，服务会返回冲突错误。

## 后台鉴权与管理页面

- 当配置了 `ADMIN_TOKEN` 时，`/v1/admin/*` 下的后台接口需要请求头 `X-Admin-Token`。
- 也可以通过 `ADMIN_IP_ALLOWLIST` 限制后台访问 IP。
- 轻量后台页面位于 `/admin`，内部调用同一组后台 API。
- 页面本身可以不带请求头打开，管理员可以在浏览器 UI 中输入 token，但所有 `/v1/admin/*` 操作仍然会被鉴权保护。
- 后台页面支持搜索、状态筛选、摘要卡片和关键操作确认。
- 页面会把 token 保存到浏览器 local storage，方便调试和本地运营；只建议在可信管理机器上使用。

## 游戏接入说明

- 服务会读写自己的本地表：`items`、`market_stock`、`player_wallets`、`player_inventory`、`market_transactions` 和 `idempotency_keys`。
- 后台创建商品会直接写入 `items` 和 `market_stock`。
- 后台更新基础价格会修改 `items.base_price`，并使用和交易相同的物品级锁。
- 后台补库存会直接更新 `market_stock.current_stock`。
- 后台上下架会更新 `items.is_listed`，下架后公开市场不可见，但不会删除市场数据。
- 后台启停交易会更新 `items.market_enabled`，用于控制买卖是否允许。
- 公开市场查询只返回已上架商品；后台列表会返回全部商品，包括已下架商品。
- 当前服务直接管理 `player_wallets` 和 `player_inventory`。
- 买入会在同一事务内扣减钱包、减少市场库存，并把物品发放到玩家本地库存。
- 卖出会在同一事务内校验玩家库存、扣减玩家物品、增加钱包余额，并把库存返还给市场。
- `/v1/game/*` 接口可用于游戏逻辑初始化钱包、发放测试物品和查询玩家本地状态。
- 在正式游戏后端中，可以把钱包和库存操作替换为你自己的账号或背包系统调用。
