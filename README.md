# Market System

Independent `Go + PostgreSQL` market service for game runtime addons.

## Features

- Buy items from the market.
- Sell items back to the market.
- Raise prices when stock drops below a scarcity threshold.
- Cap prices with `min_price` and `max_price`.
- Preserve per-item read/write order with PostgreSQL transaction locks.
- Make buy/sell requests idempotent with `request_id`.

## Ordering and consistency

Each buy/sell request runs inside a PostgreSQL `SERIALIZABLE` transaction and acquires:

- a per-item `pg_advisory_xact_lock(hashtext(item_id))` to serialize trades for the same item across all service instances
- a `FOR UPDATE` lock on the stock row before recalculating price and applying stock changes

That means price calculation and stock mutation happen in one ordered critical section per item, so two concurrent players cannot read the same old stock and both trade at an outdated price.

## Environment variables

- `DATABASE_URL` - PostgreSQL connection string, required
- `HTTP_ADDR` - HTTP listen address, default `:8080`
- `BUYBACK_RATIO` - player sellback ratio, default `0.70`
- `TX_TIMEOUT` - per-request database timeout, default `5s`
- `ADMIN_TOKEN` - admin API token, sent via `X-Admin-Token`
- `ADMIN_IP_ALLOWLIST` - optional comma-separated admin IP whitelist, for example `127.0.0.1,10.0.0.8`

## Pricing rule

- If `current_stock >= scarcity_threshold`, buy price stays at `base_price`.
- If `current_stock < scarcity_threshold`, buy price increases by shortage ratio and `price_sensitivity`.
- Sell price uses `buy_price * BUYBACK_RATIO`, then caps at `base_price * 0.95`.
- All prices are clamped between `min_price` and `max_price`.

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

Buy request example:

```json
{
  "request_id": "4f899643-6ca3-46b4-b702-19d4fbcb9108",
  "player_id": "player-001",
  "item_id": "iron_ore",
  "quantity": 5
}
```

Create item example:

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

Update base price example:

```json
{
  "base_price": 180
}
```

Restock example:

```json
{
  "restock_quantity": 50
}
```

Set listed example:

```json
{
  "is_listed": false
}
```

Set market enabled example:

```json
{
  "market_enabled": false
}
```

Wallet credit example:

```json
{
  "amount": 5000
}
```

Grant inventory example:

```json
{
  "item_id": "iron_ore",
  "quantity": 20
}
```

## Database setup

Apply `migrations/001_init.sql` to PostgreSQL before starting the service.

## Docker setup

Start PostgreSQL and the market service together:

```powershell
$env:ADMIN_TOKEN = "dev-admin-token"
docker compose up --build
```

The compose stack exposes:

- Admin console: `http://127.0.0.1:18080/admin`
- Public API: `http://127.0.0.1:18080/v1/market/items`
- PostgreSQL: `localhost:55432`, database `market_system`, user `postgres`, password `postgres`

The application container connects with:

```text
postgres://postgres:postgres@postgres:5432/market_system?sslmode=disable
```

The migration at `migrations/001_init.sql` is mounted into PostgreSQL's first-run init directory, so the tables and seed items are created automatically when the database volume is empty.

If those host ports are already in use, override them before starting:

```powershell
$env:MARKET_HTTP_PORT = "28080"
$env:POSTGRES_PORT = "55433"
docker compose up --build
```

## Idempotency rule

`request_id` is reusable only for the exact same `operation + player_id + item_id + quantity` tuple. If a caller reuses the same `request_id` with different trade data, the service returns a conflict.

## Admin auth and console

- Admin APIs under `/v1/admin/*` are protected by `X-Admin-Token` when `ADMIN_TOKEN` is configured.
- You can also restrict admin access by IP with `ADMIN_IP_ALLOWLIST`.
- A lightweight admin console is available at `/admin` and uses the same admin APIs under the hood.
- The page itself can load without the header so an admin can enter the token in the browser UI, but every `/v1/admin/*` operation is still protected.
- The console includes search, state filtering, summary cards, and confirmation prompts for inventory or listing changes.
- The console stores the token in browser local storage for convenience; use it only on trusted admin machines.

## Notes for game integration

- The service reads and writes its own local tables: `items`, `market_stock`, `player_wallets`, `player_inventory`, `market_transactions`, and `idempotency_keys`.
- Admin item creation inserts directly into `items` and `market_stock`.
- Admin base-price updates modify the local `items.base_price` field and use the same per-item lock as trading.
- Admin restock updates `market_stock.current_stock` directly.
- Admin listed state updates `items.is_listed`, which hides an item from trading without deleting its market data.
- Admin market-enabled updates `items.market_enabled`, which toggles whether buy/sell operations are allowed.
- Public market queries only expose listed items; the admin list returns all items, including downlisted ones.
- The service currently manages both `player_wallets` and `player_inventory` directly.
- A buy debits wallet, reduces market stock, and grants the item into local player inventory inside the same transaction.
- A sell validates local player inventory, removes the item, credits wallet, and returns stock to the market inside the same transaction.
- The `/v1/game/*` endpoints are available for game logic to seed wallets, grant test items, and query local player state.
- In a real game backend, you can replace wallet updates with calls into your account or inventory subsystem.
