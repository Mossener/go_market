package pricing

import (
	"testing"

	"market-system/internal/domain"
)

func TestBuyPriceUsesBasePriceAtOrAboveThreshold(t *testing.T) {
	engine := NewEngine(0.70)
	state := domain.MarketState{
		Item: domain.ItemDefinition{
			ItemID:            "iron_ore",
			BasePrice:         100,
			MinPrice:          60,
			MaxPrice:          250,
			ScarcityThreshold: 20,
			PriceSensitivity:  1.5,
		},
		CurrentStock: 20,
	}

	price, err := engine.BuyPrice(state)
	if err != nil {
		t.Fatalf("BuyPrice returned error: %v", err)
	}
	if price != 100 {
		t.Fatalf("expected 100, got %d", price)
	}
}

func TestBuyPriceIncreasesBelowThreshold(t *testing.T) {
	engine := NewEngine(0.70)
	state := domain.MarketState{
		Item: domain.ItemDefinition{
			ItemID:            "iron_ore",
			BasePrice:         100,
			MinPrice:          60,
			MaxPrice:          250,
			ScarcityThreshold: 20,
			PriceSensitivity:  1.5,
		},
		CurrentStock: 10,
	}

	price, err := engine.BuyPrice(state)
	if err != nil {
		t.Fatalf("BuyPrice returned error: %v", err)
	}
	if price != 175 {
		t.Fatalf("expected 175, got %d", price)
	}
}

func TestBuyPriceRespectsMaxCap(t *testing.T) {
	engine := NewEngine(0.70)
	state := domain.MarketState{
		Item: domain.ItemDefinition{
			ItemID:            "rare_gem",
			BasePrice:         100,
			MinPrice:          60,
			MaxPrice:          180,
			ScarcityThreshold: 20,
			PriceSensitivity:  3.0,
		},
		CurrentStock: 0,
	}

	price, err := engine.BuyPrice(state)
	if err != nil {
		t.Fatalf("BuyPrice returned error: %v", err)
	}
	if price != 180 {
		t.Fatalf("expected 180, got %d", price)
	}
}

func TestSellPriceUsesBuybackRatioWithCap(t *testing.T) {
	engine := NewEngine(0.70)
	state := domain.MarketState{
		Item: domain.ItemDefinition{
			ItemID:            "iron_ore",
			BasePrice:         100,
			MinPrice:          60,
			MaxPrice:          250,
			ScarcityThreshold: 20,
			PriceSensitivity:  1.5,
		},
		CurrentStock: 0,
	}

	price, err := engine.SellPrice(state)
	if err != nil {
		t.Fatalf("SellPrice returned error: %v", err)
	}
	if price != 95 {
		t.Fatalf("expected 95, got %d", price)
	}
}
