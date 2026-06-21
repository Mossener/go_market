package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"market-system/internal/domain"
	"market-system/internal/pricing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxTxRetries = 3

type Repository struct {
	pool    *pgxpool.Pool
	timeout time.Duration
}

func NewRepository(pool *pgxpool.Pool, timeout time.Duration) *Repository {
	return &Repository{pool: pool, timeout: timeout}
}

func (r *Repository) ListMarketStates(ctx context.Context) ([]domain.MarketState, error) {
	return r.listMarketStates(ctx, true)
}

func (r *Repository) ListAdminMarketStates(ctx context.Context) ([]domain.MarketState, error) {
	return r.listMarketStates(ctx, false)
}

func (r *Repository) listMarketStates(ctx context.Context, listedOnly bool) ([]domain.MarketState, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	query := `
		SELECT
			i.item_id,
			i.name,
			i.base_price,
			i.min_price,
			i.max_price,
			i.scarcity_threshold,
			i.price_sensitivity,
			i.market_enabled,
			i.is_listed,
			s.current_stock,
			s.reserved_stock
		FROM items i
		JOIN market_stock s ON s.item_id = i.item_id
	`
	if listedOnly {
		query += ` WHERE i.is_listed = TRUE`
	}
	query += ` ORDER BY i.item_id`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list market states: %w", err)
	}
	defer rows.Close()

	states := make([]domain.MarketState, 0)
	for rows.Next() {
		state, err := scanMarketState(rows)
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate market states: %w", err)
	}
	return states, nil
}

func (r *Repository) GetMarketState(ctx context.Context, itemID string) (domain.MarketState, error) {
	return r.getMarketState(ctx, itemID, true)
}

func (r *Repository) GetAdminMarketState(ctx context.Context, itemID string) (domain.MarketState, error) {
	return r.getMarketState(ctx, itemID, false)
}

func (r *Repository) GetPlayerWallet(ctx context.Context, playerID string) (domain.PlayerWallet, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	if _, err := r.pool.Exec(ctx, `
		INSERT INTO player_wallets (player_id, balance)
		VALUES ($1, 0)
		ON CONFLICT (player_id) DO NOTHING
	`, playerID); err != nil {
		return domain.PlayerWallet{}, fmt.Errorf("ensure player wallet: %w", err)
	}

	var wallet domain.PlayerWallet
	err := r.pool.QueryRow(ctx, `
		SELECT player_id, balance
		FROM player_wallets
		WHERE player_id = $1
	`, playerID).Scan(&wallet.PlayerID, &wallet.Balance)
	if err != nil {
		return domain.PlayerWallet{}, fmt.Errorf("get player wallet: %w", err)
	}
	return wallet, nil
}

func (r *Repository) CreditPlayerWallet(ctx context.Context, playerID string, amount int64) (domain.PlayerWallet, error) {
	wallet, err := r.inWalletTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.PlayerWallet, error) {
		balance, err := creditWallet(ctx, tx, playerID, amount)
		if err != nil {
			return domain.PlayerWallet{}, err
		}
		return domain.PlayerWallet{PlayerID: playerID, Balance: balance}, nil
	})
	if err != nil {
		return domain.PlayerWallet{}, err
	}
	return wallet, nil
}

func (r *Repository) GetPlayerInventoryItem(ctx context.Context, playerID, itemID string) (domain.PlayerInventoryItem, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	if _, err := r.pool.Exec(ctx, `
		INSERT INTO player_inventory (player_id, item_id, quantity)
		VALUES ($1, $2, 0)
		ON CONFLICT (player_id, item_id) DO NOTHING
	`, playerID, itemID); err != nil {
		return domain.PlayerInventoryItem{}, fmt.Errorf("ensure inventory item: %w", err)
	}

	var item domain.PlayerInventoryItem
	err := r.pool.QueryRow(ctx, `
		SELECT player_id, item_id, quantity
		FROM player_inventory
		WHERE player_id = $1 AND item_id = $2
	`, playerID, itemID).Scan(&item.PlayerID, &item.ItemID, &item.Quantity)
	if err != nil {
		return domain.PlayerInventoryItem{}, fmt.Errorf("get inventory item: %w", err)
	}
	return item, nil
}

func (r *Repository) GrantPlayerInventoryItem(ctx context.Context, playerID, itemID string, quantity int64) (domain.PlayerInventoryItem, error) {
	item, err := r.inInventoryTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.PlayerInventoryItem, error) {
		qty, err := addInventoryItem(ctx, tx, playerID, itemID, quantity)
		if err != nil {
			return domain.PlayerInventoryItem{}, err
		}
		return domain.PlayerInventoryItem{PlayerID: playerID, ItemID: itemID, Quantity: qty}, nil
	})
	if err != nil {
		return domain.PlayerInventoryItem{}, err
	}
	return item, nil
}

func (r *Repository) getMarketState(ctx context.Context, itemID string, listedOnly bool) (domain.MarketState, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	query := `
		SELECT
			i.item_id,
			i.name,
			i.base_price,
			i.min_price,
			i.max_price,
			i.scarcity_threshold,
			i.price_sensitivity,
			i.market_enabled,
			i.is_listed,
			s.current_stock,
			s.reserved_stock
		FROM items i
		JOIN market_stock s ON s.item_id = i.item_id
		WHERE i.item_id = $1
	`
	if listedOnly {
		query += ` AND i.is_listed = TRUE`
	}

	row := r.pool.QueryRow(ctx, query, itemID)

	state, err := scanMarketState(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.MarketState{}, domain.ErrItemNotFound
		}
		return domain.MarketState{}, err
	}
	return state, nil
}

func (r *Repository) Buy(ctx context.Context, req domain.TradeRequest, engine pricing.Engine) (domain.TradeResult, error) {
	return r.inTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.TradeResult, error) {
		if err := lockItem(ctx, tx, req.ItemID); err != nil {
			return domain.TradeResult{}, err
		}

		if cached, found, err := loadIdempotentResult(ctx, tx, req, domain.TradeTypeBuy); err != nil {
			return domain.TradeResult{}, err
		} else if found {
			return cached, nil
		}

		state, err := getMarketStateForUpdate(ctx, tx, req.ItemID)
		if err != nil {
			return domain.TradeResult{}, err
		}
		if !state.Item.MarketEnabled {
			return domain.TradeResult{}, domain.ErrMarketDisabled
		}
		if !state.Item.IsListed {
			return domain.TradeResult{}, domain.ErrMarketDisabled
		}
		if state.CurrentStock < req.Quantity {
			return domain.TradeResult{}, domain.ErrInsufficientStock
		}

		unitPrice, err := engine.BuyPrice(state)
		if err != nil {
			return domain.TradeResult{}, err
		}
		totalPrice := unitPrice * req.Quantity

		balanceAfter, err := debitWallet(ctx, tx, req.PlayerID, totalPrice)
		if err != nil {
			return domain.TradeResult{}, err
		}

		stockAfter, err := updateStock(ctx, tx, req.ItemID, -req.Quantity)
		if err != nil {
			return domain.TradeResult{}, err
		}

		if _, err := addInventoryItem(ctx, tx, req.PlayerID, req.ItemID, req.Quantity); err != nil {
			return domain.TradeResult{}, err
		}

		result, err := insertTransaction(ctx, tx, req, domain.TradeTypeBuy, unitPrice, totalPrice, stockAfter, balanceAfter)
		if err != nil {
			return domain.TradeResult{}, err
		}

		if err := saveIdempotentResult(ctx, tx, req.RequestID, domain.TradeTypeBuy, result); err != nil {
			return domain.TradeResult{}, err
		}

		return result, nil
	})
}

func (r *Repository) Sell(ctx context.Context, req domain.TradeRequest, engine pricing.Engine) (domain.TradeResult, error) {
	return r.inTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.TradeResult, error) {
		if err := lockItem(ctx, tx, req.ItemID); err != nil {
			return domain.TradeResult{}, err
		}

		if cached, found, err := loadIdempotentResult(ctx, tx, req, domain.TradeTypeSell); err != nil {
			return domain.TradeResult{}, err
		} else if found {
			return cached, nil
		}

		state, err := getMarketStateForUpdate(ctx, tx, req.ItemID)
		if err != nil {
			return domain.TradeResult{}, err
		}
		if !state.Item.MarketEnabled {
			return domain.TradeResult{}, domain.ErrMarketDisabled
		}
		if !state.Item.IsListed {
			return domain.TradeResult{}, domain.ErrMarketDisabled
		}

		unitPrice, err := engine.SellPrice(state)
		if err != nil {
			return domain.TradeResult{}, err
		}
		totalPrice := unitPrice * req.Quantity

		if _, err := removeInventoryItem(ctx, tx, req.PlayerID, req.ItemID, req.Quantity); err != nil {
			return domain.TradeResult{}, err
		}

		balanceAfter, err := creditWallet(ctx, tx, req.PlayerID, totalPrice)
		if err != nil {
			return domain.TradeResult{}, err
		}

		stockAfter, err := updateStock(ctx, tx, req.ItemID, req.Quantity)
		if err != nil {
			return domain.TradeResult{}, err
		}

		result, err := insertTransaction(ctx, tx, req, domain.TradeTypeSell, unitPrice, totalPrice, stockAfter, balanceAfter)
		if err != nil {
			return domain.TradeResult{}, err
		}

		if err := saveIdempotentResult(ctx, tx, req.RequestID, domain.TradeTypeSell, result); err != nil {
			return domain.TradeResult{}, err
		}

		return result, nil
	})
}

func (r *Repository) CreateItem(ctx context.Context, req domain.AdminCreateItemRequest) (domain.MarketState, error) {
	state, err := r.inStateTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.MarketState, error) {
		if err := lockItem(ctx, tx, req.ItemID); err != nil {
			return domain.MarketState{}, err
		}

		item := domain.ItemDefinition{
			ItemID:            req.ItemID,
			Name:              req.Name,
			BasePrice:         req.BasePrice,
			MinPrice:          req.MinPrice,
			MaxPrice:          req.MaxPrice,
			ScarcityThreshold: req.ScarcityThreshold,
			PriceSensitivity:  req.PriceSensitivity,
			MarketEnabled:     req.MarketEnabled,
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO items (
				item_id,
				name,
				base_price,
				min_price,
				max_price,
				scarcity_threshold,
				price_sensitivity,
				market_enabled,
				is_listed
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, item.ItemID, item.Name, item.BasePrice, item.MinPrice, item.MaxPrice, item.ScarcityThreshold, item.PriceSensitivity, item.MarketEnabled, req.IsListed); err != nil {
			if isUniqueViolation(err) {
				return domain.MarketState{}, domain.ErrItemAlreadyExists
			}
			return domain.MarketState{}, fmt.Errorf("insert item: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO market_stock (item_id, current_stock, reserved_stock)
			VALUES ($1, $2, 0)
		`, item.ItemID, req.InitialStock); err != nil {
			return domain.MarketState{}, fmt.Errorf("insert market stock: %w", err)
		}

		return getMarketStateForUpdate(ctx, tx, req.ItemID)
	})
	if err != nil {
		return domain.MarketState{}, err
	}
	return state, nil
}

func (r *Repository) RestockItem(ctx context.Context, itemID string, req domain.AdminRestockRequest) (domain.MarketState, error) {
	state, err := r.inStateTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.MarketState, error) {
		if err := lockItem(ctx, tx, itemID); err != nil {
			return domain.MarketState{}, err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE market_stock
			SET current_stock = current_stock + $1,
			    updated_at = NOW()
			WHERE item_id = $2
		`, req.RestockQuantity, itemID); err != nil {
			return domain.MarketState{}, fmt.Errorf("restock item: %w", err)
		}

		return getMarketStateForUpdate(ctx, tx, itemID)
	})
	if err != nil {
		return domain.MarketState{}, err
	}
	return state, nil
}

func (r *Repository) SetMarketEnabled(ctx context.Context, itemID string, req domain.AdminSetMarketEnabledRequest) (domain.MarketState, error) {
	state, err := r.updateItemFlags(ctx, itemID, `
		UPDATE items
		SET market_enabled = $1,
		    updated_at = NOW()
		WHERE item_id = $2
	`, req.MarketEnabled)
	if err != nil {
		return domain.MarketState{}, err
	}
	return state, nil
}

func (r *Repository) SetListed(ctx context.Context, itemID string, req domain.AdminSetListedRequest) (domain.MarketState, error) {
	state, err := r.updateItemFlags(ctx, itemID, `
		UPDATE items
		SET is_listed = $1,
		    updated_at = NOW()
		WHERE item_id = $2
	`, req.IsListed)
	if err != nil {
		return domain.MarketState{}, err
	}
	return state, nil
}

func (r *Repository) UpdateBasePrice(ctx context.Context, itemID string, req domain.AdminUpdateBasePriceRequest) (domain.MarketState, error) {
	state, err := r.inStateTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.MarketState, error) {
		if err := lockItem(ctx, tx, itemID); err != nil {
			return domain.MarketState{}, err
		}

		var minPrice int64
		var maxPrice int64
		err := tx.QueryRow(ctx, `
			SELECT min_price, max_price
			FROM items
			WHERE item_id = $1
			FOR UPDATE
		`, itemID).Scan(&minPrice, &maxPrice)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.MarketState{}, domain.ErrItemNotFound
			}
			return domain.MarketState{}, fmt.Errorf("lock item row: %w", err)
		}

		if req.BasePrice < minPrice || req.BasePrice > maxPrice {
			return domain.MarketState{}, domain.ErrPricingConfiguration
		}

		commandTag, err := tx.Exec(ctx, `
			UPDATE items
			SET base_price = $1,
			    updated_at = NOW()
			WHERE item_id = $2
		`, req.BasePrice, itemID)
		if err != nil {
			return domain.MarketState{}, fmt.Errorf("update base price: %w", err)
		}
		if commandTag.RowsAffected() == 0 {
			return domain.MarketState{}, domain.ErrItemNotFound
		}

		return getMarketStateForUpdate(ctx, tx, itemID)
	})
	if err != nil {
		return domain.MarketState{}, err
	}
	return state, nil
}

func (r *Repository) inTransaction(ctx context.Context, fn func(context.Context, pgx.Tx) (domain.TradeResult, error)) (domain.TradeResult, error) {
	var lastErr error

	for attempt := 0; attempt < maxTxRetries; attempt++ {
		txCtx, cancel := context.WithTimeout(ctx, r.timeout)

		tx, err := r.pool.BeginTx(txCtx, pgx.TxOptions{IsoLevel: pgx.Serializable, AccessMode: pgx.ReadWrite})
		if err != nil {
			cancel()
			return domain.TradeResult{}, fmt.Errorf("begin transaction: %w", err)
		}

		committed := false
		result, fnErr := fn(txCtx, tx)
		if fnErr == nil {
			if commitErr := tx.Commit(txCtx); commitErr != nil {
				fnErr = fmt.Errorf("commit transaction: %w", commitErr)
			} else {
				committed = true
				cancel()
				return result, nil
			}
		}

		if !committed {
			_ = tx.Rollback(txCtx)
		}
		cancel()

		if isRetryableTxError(fnErr) {
			lastErr = fnErr
			continue
		}
		return domain.TradeResult{}, fnErr
	}

	return domain.TradeResult{}, fmt.Errorf("transaction failed after retries: %w", lastErr)
}

func (r *Repository) inStateTransaction(ctx context.Context, fn func(context.Context, pgx.Tx) (domain.MarketState, error)) (domain.MarketState, error) {
	var lastErr error

	for attempt := 0; attempt < maxTxRetries; attempt++ {
		txCtx, cancel := context.WithTimeout(ctx, r.timeout)

		tx, err := r.pool.BeginTx(txCtx, pgx.TxOptions{IsoLevel: pgx.Serializable, AccessMode: pgx.ReadWrite})
		if err != nil {
			cancel()
			return domain.MarketState{}, fmt.Errorf("begin transaction: %w", err)
		}

		committed := false
		result, fnErr := fn(txCtx, tx)
		if fnErr == nil {
			if commitErr := tx.Commit(txCtx); commitErr != nil {
				fnErr = fmt.Errorf("commit transaction: %w", commitErr)
			} else {
				committed = true
				cancel()
				return result, nil
			}
		}

		if !committed {
			_ = tx.Rollback(txCtx)
		}
		cancel()

		if isRetryableTxError(fnErr) {
			lastErr = fnErr
			continue
		}
		return domain.MarketState{}, fnErr
	}

	return domain.MarketState{}, fmt.Errorf("transaction failed after retries: %w", lastErr)
}

func (r *Repository) inWalletTransaction(ctx context.Context, fn func(context.Context, pgx.Tx) (domain.PlayerWallet, error)) (domain.PlayerWallet, error) {
	var lastErr error

	for attempt := 0; attempt < maxTxRetries; attempt++ {
		txCtx, cancel := context.WithTimeout(ctx, r.timeout)

		tx, err := r.pool.BeginTx(txCtx, pgx.TxOptions{IsoLevel: pgx.Serializable, AccessMode: pgx.ReadWrite})
		if err != nil {
			cancel()
			return domain.PlayerWallet{}, fmt.Errorf("begin transaction: %w", err)
		}

		committed := false
		result, fnErr := fn(txCtx, tx)
		if fnErr == nil {
			if commitErr := tx.Commit(txCtx); commitErr != nil {
				fnErr = fmt.Errorf("commit transaction: %w", commitErr)
			} else {
				committed = true
				cancel()
				return result, nil
			}
		}

		if !committed {
			_ = tx.Rollback(txCtx)
		}
		cancel()

		if isRetryableTxError(fnErr) {
			lastErr = fnErr
			continue
		}
		return domain.PlayerWallet{}, fnErr
	}

	return domain.PlayerWallet{}, fmt.Errorf("transaction failed after retries: %w", lastErr)
}

func (r *Repository) inInventoryTransaction(ctx context.Context, fn func(context.Context, pgx.Tx) (domain.PlayerInventoryItem, error)) (domain.PlayerInventoryItem, error) {
	var lastErr error

	for attempt := 0; attempt < maxTxRetries; attempt++ {
		txCtx, cancel := context.WithTimeout(ctx, r.timeout)

		tx, err := r.pool.BeginTx(txCtx, pgx.TxOptions{IsoLevel: pgx.Serializable, AccessMode: pgx.ReadWrite})
		if err != nil {
			cancel()
			return domain.PlayerInventoryItem{}, fmt.Errorf("begin transaction: %w", err)
		}

		committed := false
		result, fnErr := fn(txCtx, tx)
		if fnErr == nil {
			if commitErr := tx.Commit(txCtx); commitErr != nil {
				fnErr = fmt.Errorf("commit transaction: %w", commitErr)
			} else {
				committed = true
				cancel()
				return result, nil
			}
		}

		if !committed {
			_ = tx.Rollback(txCtx)
		}
		cancel()

		if isRetryableTxError(fnErr) {
			lastErr = fnErr
			continue
		}
		return domain.PlayerInventoryItem{}, fnErr
	}

	return domain.PlayerInventoryItem{}, fmt.Errorf("transaction failed after retries: %w", lastErr)
}

func lockItem(ctx context.Context, tx pgx.Tx, itemID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1)::bigint)`, itemID); err != nil {
		return fmt.Errorf("lock item %s: %w", itemID, err)
	}
	return nil
}

func loadIdempotentResult(ctx context.Context, tx pgx.Tx, req domain.TradeRequest, tradeType domain.TradeType) (domain.TradeResult, bool, error) {
	var operation string
	var playerID string
	var itemID string
	var quantity int64
	var payload []byte

	err := tx.QueryRow(ctx, `
		SELECT operation, player_id, item_id, quantity, response
		FROM idempotency_keys
		WHERE request_id = $1
	`, req.RequestID).Scan(&operation, &playerID, &itemID, &quantity, &payload)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TradeResult{}, false, nil
		}
		return domain.TradeResult{}, false, fmt.Errorf("load idempotency key: %w", err)
	}

	if operation != string(tradeType) {
		return domain.TradeResult{}, false, domain.ErrIdempotencyConflict
	}
	if playerID != req.PlayerID || itemID != req.ItemID || quantity != req.Quantity {
		return domain.TradeResult{}, false, domain.ErrIdempotencyConflict
	}

	var result domain.TradeResult
	if err := json.Unmarshal(payload, &result); err != nil {
		return domain.TradeResult{}, false, fmt.Errorf("decode idempotent response: %w", err)
	}
	return result, true, nil
}

func saveIdempotentResult(ctx context.Context, tx pgx.Tx, requestID string, tradeType domain.TradeType, result domain.TradeResult) error {
	payload, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("encode idempotent response: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO idempotency_keys (request_id, operation, player_id, item_id, quantity, response)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, requestID, string(tradeType), result.PlayerID, result.ItemID, result.Quantity, payload); err != nil {
		return fmt.Errorf("save idempotency key: %w", err)
	}
	return nil
}

func getMarketStateForUpdate(ctx context.Context, tx pgx.Tx, itemID string) (domain.MarketState, error) {
	row := tx.QueryRow(ctx, `
		SELECT
			i.item_id,
			i.name,
			i.base_price,
			i.min_price,
			i.max_price,
			i.scarcity_threshold,
			i.price_sensitivity,
			i.market_enabled,
			i.is_listed,
			s.current_stock,
			s.reserved_stock
		FROM items i
		JOIN market_stock s ON s.item_id = i.item_id
		WHERE i.item_id = $1
		FOR UPDATE OF s
	`, itemID)

	state, err := scanMarketState(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.MarketState{}, domain.ErrItemNotFound
		}
		return domain.MarketState{}, err
	}
	return state, nil
}

func debitWallet(ctx context.Context, tx pgx.Tx, playerID string, amount int64) (int64, error) {
	var balanceAfter int64
	err := tx.QueryRow(ctx, `
		UPDATE player_wallets
		SET balance = balance - $1,
		    updated_at = NOW()
		WHERE player_id = $2
		  AND balance >= $1
		RETURNING balance
	`, amount, playerID).Scan(&balanceAfter)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrInsufficientFunds
		}
		return 0, fmt.Errorf("debit wallet: %w", err)
	}
	return balanceAfter, nil
}

func creditWallet(ctx context.Context, tx pgx.Tx, playerID string, amount int64) (int64, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO player_wallets (player_id, balance)
		VALUES ($1, 0)
		ON CONFLICT (player_id) DO NOTHING
	`, playerID); err != nil {
		return 0, fmt.Errorf("ensure wallet: %w", err)
	}

	var balanceAfter int64
	err := tx.QueryRow(ctx, `
		UPDATE player_wallets
		SET balance = balance + $1,
		    updated_at = NOW()
		WHERE player_id = $2
		RETURNING balance
	`, amount, playerID).Scan(&balanceAfter)
	if err != nil {
		return 0, fmt.Errorf("credit wallet: %w", err)
	}
	return balanceAfter, nil
}

func addInventoryItem(ctx context.Context, tx pgx.Tx, playerID, itemID string, quantity int64) (int64, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO player_inventory (player_id, item_id, quantity)
		VALUES ($1, $2, 0)
		ON CONFLICT (player_id, item_id) DO NOTHING
	`, playerID, itemID); err != nil {
		return 0, fmt.Errorf("ensure player inventory: %w", err)
	}

	var quantityAfter int64
	err := tx.QueryRow(ctx, `
		UPDATE player_inventory
		SET quantity = quantity + $1,
		    updated_at = NOW()
		WHERE player_id = $2 AND item_id = $3
		RETURNING quantity
	`, quantity, playerID, itemID).Scan(&quantityAfter)
	if err != nil {
		return 0, fmt.Errorf("grant inventory item: %w", err)
	}
	return quantityAfter, nil
}

func removeInventoryItem(ctx context.Context, tx pgx.Tx, playerID, itemID string, quantity int64) (int64, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO player_inventory (player_id, item_id, quantity)
		VALUES ($1, $2, 0)
		ON CONFLICT (player_id, item_id) DO NOTHING
	`, playerID, itemID); err != nil {
		return 0, fmt.Errorf("ensure player inventory: %w", err)
	}

	var quantityAfter int64
	err := tx.QueryRow(ctx, `
		UPDATE player_inventory
		SET quantity = quantity - $1,
		    updated_at = NOW()
		WHERE player_id = $2
		  AND item_id = $3
		  AND quantity >= $1
		RETURNING quantity
	`, quantity, playerID, itemID).Scan(&quantityAfter)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrInsufficientInventory
		}
		return 0, fmt.Errorf("remove inventory item: %w", err)
	}
	return quantityAfter, nil
}

func updateStock(ctx context.Context, tx pgx.Tx, itemID string, delta int64) (int64, error) {
	var stockAfter int64
	err := tx.QueryRow(ctx, `
		UPDATE market_stock
		SET current_stock = current_stock + $1,
		    updated_at = NOW()
		WHERE item_id = $2
		  AND current_stock + $1 >= 0
		RETURNING current_stock
	`, delta, itemID).Scan(&stockAfter)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrInsufficientStock
		}
		return 0, fmt.Errorf("update stock: %w", err)
	}
	return stockAfter, nil
}

func insertTransaction(ctx context.Context, tx pgx.Tx, req domain.TradeRequest, tradeType domain.TradeType, unitPrice, totalPrice, stockAfter, balanceAfter int64) (domain.TradeResult, error) {
	var result domain.TradeResult
	err := tx.QueryRow(ctx, `
		INSERT INTO market_transactions (
			request_id,
			player_id,
			item_id,
			trade_type,
			unit_price,
			quantity,
			total_price,
			stock_after,
			balance_after
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING tx_id, created_at
	`, req.RequestID, req.PlayerID, req.ItemID, string(tradeType), unitPrice, req.Quantity, totalPrice, stockAfter, balanceAfter).Scan(&result.TxID, &result.ProcessedAt)
	if err != nil {
		return domain.TradeResult{}, fmt.Errorf("insert transaction: %w", err)
	}

	result.RequestID = req.RequestID
	result.PlayerID = req.PlayerID
	result.ItemID = req.ItemID
	result.TradeType = tradeType
	result.Quantity = req.Quantity
	result.UnitPrice = unitPrice
	result.TotalPrice = totalPrice
	result.StockAfter = stockAfter
	result.BalanceAfter = balanceAfter
	return result, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanMarketState(row scanner) (domain.MarketState, error) {
	var state domain.MarketState
	err := row.Scan(
		&state.Item.ItemID,
		&state.Item.Name,
		&state.Item.BasePrice,
		&state.Item.MinPrice,
		&state.Item.MaxPrice,
		&state.Item.ScarcityThreshold,
		&state.Item.PriceSensitivity,
		&state.Item.MarketEnabled,
		&state.Item.IsListed,
		&state.CurrentStock,
		&state.ReservedStock,
	)
	if err != nil {
		return domain.MarketState{}, err
	}
	return state, nil
}

func isRetryableTxError(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	return false
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

func (r *Repository) updateItemFlags(ctx context.Context, itemID string, query string, value bool) (domain.MarketState, error) {
	state, err := r.inStateTransaction(ctx, func(ctx context.Context, tx pgx.Tx) (domain.MarketState, error) {
		if err := lockItem(ctx, tx, itemID); err != nil {
			return domain.MarketState{}, err
		}

		commandTag, err := tx.Exec(ctx, query, value, itemID)
		if err != nil {
			return domain.MarketState{}, fmt.Errorf("update item flags: %w", err)
		}
		if commandTag.RowsAffected() == 0 {
			return domain.MarketState{}, domain.ErrItemNotFound
		}

		return getMarketStateForUpdate(ctx, tx, itemID)
	})
	if err != nil {
		return domain.MarketState{}, err
	}
	return state, nil
}
