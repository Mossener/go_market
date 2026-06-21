package domain

import (
	"errors"
	"time"
)

type TradeType string

const (
	TradeTypeBuy  TradeType = "buy"
	TradeTypeSell TradeType = "sell"
)

var (
	ErrItemNotFound          = errors.New("item not found")
	ErrItemAlreadyExists     = errors.New("item already exists")
	ErrMarketDisabled        = errors.New("market disabled for item")
	ErrInsufficientStock     = errors.New("insufficient market stock")
	ErrInsufficientFunds     = errors.New("insufficient player balance")
	ErrInvalidQuantity       = errors.New("quantity must be positive")
	ErrInvalidRequestID      = errors.New("request_id is required")
	ErrInvalidPlayerID       = errors.New("player_id is required")
	ErrInvalidItemID         = errors.New("item_id is required")
	ErrInvalidItemName       = errors.New("name is required")
	ErrInvalidBasePrice      = errors.New("base_price must be positive")
	ErrInvalidMinPrice       = errors.New("min_price must be positive")
	ErrInvalidMaxPrice       = errors.New("max_price must be greater than or equal to min_price")
	ErrInvalidThreshold      = errors.New("scarcity_threshold must be zero or greater")
	ErrInvalidSensitivity    = errors.New("price_sensitivity must be zero or greater")
	ErrInvalidInitialStock   = errors.New("initial_stock must be zero or greater")
	ErrInvalidRestockAmount  = errors.New("restock_quantity must be positive")
	ErrInvalidAmount         = errors.New("amount must be positive")
	ErrIdempotencyConflict   = errors.New("request_id already used for another operation")
	ErrUnexpectedTradeType   = errors.New("unexpected trade type")
	ErrPricingConfiguration  = errors.New("invalid pricing configuration")
	ErrInsufficientInventory = errors.New("insufficient player inventory")
)

type ItemDefinition struct {
	ItemID            string  `json:"item_id"`
	Name              string  `json:"name"`
	BasePrice         int64   `json:"base_price"`
	MinPrice          int64   `json:"min_price"`
	MaxPrice          int64   `json:"max_price"`
	ScarcityThreshold int64   `json:"scarcity_threshold"`
	PriceSensitivity  float64 `json:"price_sensitivity"`
	MarketEnabled     bool    `json:"market_enabled"`
	IsListed          bool    `json:"is_listed"`
}

type MarketState struct {
	Item          ItemDefinition `json:"item"`
	CurrentStock  int64          `json:"current_stock"`
	ReservedStock int64          `json:"reserved_stock"`
}

type MarketView struct {
	ItemID            string  `json:"item_id"`
	Name              string  `json:"name"`
	BasePrice         int64   `json:"base_price"`
	BuyPrice          int64   `json:"buy_price"`
	SellPrice         int64   `json:"sell_price"`
	MinPrice          int64   `json:"min_price"`
	MaxPrice          int64   `json:"max_price"`
	CurrentStock      int64   `json:"current_stock"`
	ReservedStock     int64   `json:"reserved_stock"`
	ScarcityThreshold int64   `json:"scarcity_threshold"`
	PriceSensitivity  float64 `json:"price_sensitivity"`
	MarketEnabled     bool    `json:"market_enabled"`
	IsListed          bool    `json:"is_listed"`
}

type TradeRequest struct {
	RequestID string `json:"request_id"`
	PlayerID  string `json:"player_id"`
	ItemID    string `json:"item_id"`
	Quantity  int64  `json:"quantity"`
}

type TradeResult struct {
	TxID         int64     `json:"tx_id"`
	RequestID    string    `json:"request_id"`
	PlayerID     string    `json:"player_id"`
	ItemID       string    `json:"item_id"`
	TradeType    TradeType `json:"trade_type"`
	Quantity     int64     `json:"quantity"`
	UnitPrice    int64     `json:"unit_price"`
	TotalPrice   int64     `json:"total_price"`
	StockAfter   int64     `json:"stock_after"`
	BalanceAfter int64     `json:"balance_after"`
	ProcessedAt  time.Time `json:"processed_at"`
}

type AdminCreateItemRequest struct {
	ItemID            string  `json:"item_id"`
	Name              string  `json:"name"`
	BasePrice         int64   `json:"base_price"`
	MinPrice          int64   `json:"min_price"`
	MaxPrice          int64   `json:"max_price"`
	ScarcityThreshold int64   `json:"scarcity_threshold"`
	PriceSensitivity  float64 `json:"price_sensitivity"`
	InitialStock      int64   `json:"initial_stock"`
	MarketEnabled     bool    `json:"market_enabled"`
	IsListed          bool    `json:"is_listed"`
}

type AdminUpdateBasePriceRequest struct {
	BasePrice int64 `json:"base_price"`
}

type AdminRestockRequest struct {
	RestockQuantity int64 `json:"restock_quantity"`
}

type AdminSetMarketEnabledRequest struct {
	MarketEnabled bool `json:"market_enabled"`
}

type AdminSetListedRequest struct {
	IsListed bool `json:"is_listed"`
}

type PlayerWallet struct {
	PlayerID string `json:"player_id"`
	Balance  int64  `json:"balance"`
}

type PlayerInventoryItem struct {
	PlayerID  string `json:"player_id"`
	ItemID    string `json:"item_id"`
	Quantity  int64  `json:"quantity"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type AdjustWalletRequest struct {
	Amount int64 `json:"amount"`
}

type GrantInventoryRequest struct {
	ItemID   string `json:"item_id"`
	Quantity int64  `json:"quantity"`
}

func (r TradeRequest) Validate() error {
	if r.RequestID == "" {
		return ErrInvalidRequestID
	}
	if r.PlayerID == "" {
		return ErrInvalidPlayerID
	}
	if r.ItemID == "" {
		return ErrInvalidItemID
	}
	if r.Quantity <= 0 {
		return ErrInvalidQuantity
	}
	return nil
}

func (r AdminCreateItemRequest) Validate() error {
	if r.ItemID == "" {
		return ErrInvalidItemID
	}
	if r.Name == "" {
		return ErrInvalidItemName
	}
	if r.BasePrice <= 0 {
		return ErrInvalidBasePrice
	}
	if r.MinPrice <= 0 {
		return ErrInvalidMinPrice
	}
	if r.MaxPrice < r.MinPrice {
		return ErrInvalidMaxPrice
	}
	if r.BasePrice < r.MinPrice || r.BasePrice > r.MaxPrice {
		return ErrPricingConfiguration
	}
	if r.ScarcityThreshold < 0 {
		return ErrInvalidThreshold
	}
	if r.PriceSensitivity < 0 {
		return ErrInvalidSensitivity
	}
	if r.InitialStock < 0 {
		return ErrInvalidInitialStock
	}
	return nil
}

func (r AdminUpdateBasePriceRequest) Validate() error {
	if r.BasePrice <= 0 {
		return ErrInvalidBasePrice
	}
	return nil
}

func (r AdminRestockRequest) Validate() error {
	if r.RestockQuantity <= 0 {
		return ErrInvalidRestockAmount
	}
	return nil
}

func (r AdjustWalletRequest) Validate() error {
	if r.Amount <= 0 {
		return ErrInvalidAmount
	}
	return nil
}

func (r GrantInventoryRequest) Validate() error {
	if r.ItemID == "" {
		return ErrInvalidItemID
	}
	if r.Quantity <= 0 {
		return ErrInvalidQuantity
	}
	return nil
}
