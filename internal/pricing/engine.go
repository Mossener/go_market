package pricing

import (
	"math"

	"market-system/internal/domain"
)

type Engine struct {
	buybackRatio float64
}

func NewEngine(buybackRatio float64) Engine {
	if buybackRatio <= 0 {
		buybackRatio = 0.70
	}
	if buybackRatio > 1 {
		buybackRatio = 1
	}
	return Engine{buybackRatio: buybackRatio}
}

func (e Engine) ToView(state domain.MarketState) (domain.MarketView, error) {
	buyPrice, err := e.BuyPrice(state)
	if err != nil {
		return domain.MarketView{}, err
	}

	sellPrice, err := e.SellPrice(state)
	if err != nil {
		return domain.MarketView{}, err
	}

	return domain.MarketView{
		ItemID:            state.Item.ItemID,
		Name:              state.Item.Name,
		BasePrice:         state.Item.BasePrice,
		BuyPrice:          buyPrice,
		SellPrice:         sellPrice,
		MinPrice:          state.Item.MinPrice,
		MaxPrice:          state.Item.MaxPrice,
		CurrentStock:      state.CurrentStock,
		ReservedStock:     state.ReservedStock,
		ScarcityThreshold: state.Item.ScarcityThreshold,
		PriceSensitivity:  state.Item.PriceSensitivity,
		MarketEnabled:     state.Item.MarketEnabled,
		IsListed:          state.Item.IsListed,
	}, nil
}

func (e Engine) BuyPrice(state domain.MarketState) (int64, error) {
	item := state.Item
	if item.BasePrice <= 0 || item.MinPrice <= 0 || item.MaxPrice < item.MinPrice {
		return 0, domain.ErrPricingConfiguration
	}

	price := float64(item.BasePrice)
	threshold := item.ScarcityThreshold

	if threshold > 0 && state.CurrentStock < threshold {
		scarcityRatio := float64(threshold-state.CurrentStock) / float64(threshold)
		markup := 1 + scarcityRatio*item.PriceSensitivity
		price = float64(item.BasePrice) * markup
	}

	rounded := int64(math.Round(price))
	if rounded < item.MinPrice {
		rounded = item.MinPrice
	}
	if rounded > item.MaxPrice {
		rounded = item.MaxPrice
	}
	return rounded, nil
}

func (e Engine) SellPrice(state domain.MarketState) (int64, error) {
	buyPrice, err := e.BuyPrice(state)
	if err != nil {
		return 0, err
	}

	price := int64(math.Round(float64(buyPrice) * e.buybackRatio))
	baseCap := int64(math.Round(float64(state.Item.BasePrice) * 0.95))
	if baseCap > 0 && price > baseCap {
		price = baseCap
	}
	if price < state.Item.MinPrice {
		price = state.Item.MinPrice
	}
	if price > state.Item.MaxPrice {
		price = state.Item.MaxPrice
	}
	return price, nil
}
