CREATE TABLE IF NOT EXISTS items (
    item_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    base_price BIGINT NOT NULL CHECK (base_price > 0),
    min_price BIGINT NOT NULL CHECK (min_price > 0),
    max_price BIGINT NOT NULL CHECK (max_price >= min_price),
    scarcity_threshold BIGINT NOT NULL DEFAULT 0 CHECK (scarcity_threshold >= 0),
    price_sensitivity DOUBLE PRECISION NOT NULL DEFAULT 1.0 CHECK (price_sensitivity >= 0),
    market_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    is_listed BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (base_price >= min_price AND base_price <= max_price)
);

ALTER TABLE items
    ADD COLUMN IF NOT EXISTS market_enabled BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE items
    ADD COLUMN IF NOT EXISTS is_listed BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE items
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE TABLE IF NOT EXISTS market_stock (
    item_id TEXT PRIMARY KEY REFERENCES items(item_id) ON DELETE CASCADE,
    current_stock BIGINT NOT NULL DEFAULT 0 CHECK (current_stock >= 0),
    reserved_stock BIGINT NOT NULL DEFAULT 0 CHECK (reserved_stock >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS player_wallets (
    player_id TEXT PRIMARY KEY,
    balance BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS player_inventory (
    player_id TEXT NOT NULL,
    item_id TEXT NOT NULL REFERENCES items(item_id),
    quantity BIGINT NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (player_id, item_id)
);

CREATE TABLE IF NOT EXISTS market_transactions (
    tx_id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    player_id TEXT NOT NULL,
    item_id TEXT NOT NULL REFERENCES items(item_id),
    trade_type TEXT NOT NULL CHECK (trade_type IN ('buy', 'sell')),
    unit_price BIGINT NOT NULL CHECK (unit_price >= 0),
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    total_price BIGINT NOT NULL CHECK (total_price >= 0),
    stock_after BIGINT NOT NULL CHECK (stock_after >= 0),
    balance_after BIGINT NOT NULL CHECK (balance_after >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (request_id, trade_type)
);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    request_id TEXT PRIMARY KEY,
    operation TEXT NOT NULL CHECK (operation IN ('buy', 'sell')),
    player_id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    response JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_market_transactions_player_created
    ON market_transactions (player_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_market_transactions_item_created
    ON market_transactions (item_id, created_at DESC);

ALTER TABLE market_stock
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE player_wallets
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE player_inventory
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

INSERT INTO items (item_id, name, base_price, min_price, max_price, scarcity_threshold, price_sensitivity, market_enabled, is_listed)
VALUES
    ('iron_ore', 'Iron Ore', 100, 60, 250, 20, 1.5, TRUE, TRUE),
    ('healing_potion', 'Healing Potion', 75, 40, 180, 30, 1.2, TRUE, TRUE),
    ('oak_wood', 'Oak Wood', 50, 30, 120, 50, 0.8, TRUE, TRUE)
ON CONFLICT (item_id) DO NOTHING;

INSERT INTO market_stock (item_id, current_stock, reserved_stock)
VALUES
    ('iron_ore', 100, 0),
    ('healing_potion', 200, 0),
    ('oak_wood', 300, 0)
ON CONFLICT (item_id) DO NOTHING;
