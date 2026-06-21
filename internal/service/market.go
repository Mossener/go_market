package service

import (
	"context"

	"market-system/internal/domain"
	"market-system/internal/pricing"
)

type Repository interface {
	ListMarketStates(ctx context.Context) ([]domain.MarketState, error)
	ListAdminMarketStates(ctx context.Context) ([]domain.MarketState, error)
	GetMarketState(ctx context.Context, itemID string) (domain.MarketState, error)
	GetAdminMarketState(ctx context.Context, itemID string) (domain.MarketState, error)
	GetPlayerWallet(ctx context.Context, playerID string) (domain.PlayerWallet, error)
	CreditPlayerWallet(ctx context.Context, playerID string, amount int64) (domain.PlayerWallet, error)
	GetPlayerInventoryItem(ctx context.Context, playerID, itemID string) (domain.PlayerInventoryItem, error)
	GrantPlayerInventoryItem(ctx context.Context, playerID, itemID string, quantity int64) (domain.PlayerInventoryItem, error)
	Buy(ctx context.Context, req domain.TradeRequest, engine pricing.Engine) (domain.TradeResult, error)
	Sell(ctx context.Context, req domain.TradeRequest, engine pricing.Engine) (domain.TradeResult, error)
	CreateItem(ctx context.Context, req domain.AdminCreateItemRequest) (domain.MarketState, error)
	UpdateBasePrice(ctx context.Context, itemID string, req domain.AdminUpdateBasePriceRequest) (domain.MarketState, error)
	RestockItem(ctx context.Context, itemID string, req domain.AdminRestockRequest) (domain.MarketState, error)
	SetMarketEnabled(ctx context.Context, itemID string, req domain.AdminSetMarketEnabledRequest) (domain.MarketState, error)
	SetListed(ctx context.Context, itemID string, req domain.AdminSetListedRequest) (domain.MarketState, error)
}

type MarketService struct {
	repo   Repository
	engine pricing.Engine
}

func NewMarketService(repo Repository, engine pricing.Engine) *MarketService {
	return &MarketService{repo: repo, engine: engine}
}

func (s *MarketService) ListItems(ctx context.Context) ([]domain.MarketView, error) {
	states, err := s.repo.ListMarketStates(ctx)
	if err != nil {
		return nil, err
	}

	views := make([]domain.MarketView, 0, len(states))
	for _, state := range states {
		view, err := s.engine.ToView(state)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *MarketService) GetItem(ctx context.Context, itemID string) (domain.MarketView, error) {
	state, err := s.repo.GetMarketState(ctx, itemID)
	if err != nil {
		return domain.MarketView{}, err
	}
	return s.engine.ToView(state)
}

func (s *MarketService) ListAdminItems(ctx context.Context) ([]domain.MarketView, error) {
	states, err := s.repo.ListAdminMarketStates(ctx)
	if err != nil {
		return nil, err
	}

	views := make([]domain.MarketView, 0, len(states))
	for _, state := range states {
		view, err := s.engine.ToView(state)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *MarketService) GetAdminItem(ctx context.Context, itemID string) (domain.MarketView, error) {
	state, err := s.repo.GetAdminMarketState(ctx, itemID)
	if err != nil {
		return domain.MarketView{}, err
	}
	return s.engine.ToView(state)
}

func (s *MarketService) GetPlayerWallet(ctx context.Context, playerID string) (domain.PlayerWallet, error) {
	if playerID == "" {
		return domain.PlayerWallet{}, domain.ErrInvalidPlayerID
	}
	return s.repo.GetPlayerWallet(ctx, playerID)
}

func (s *MarketService) CreditPlayerWallet(ctx context.Context, playerID string, req domain.AdjustWalletRequest) (domain.PlayerWallet, error) {
	if playerID == "" {
		return domain.PlayerWallet{}, domain.ErrInvalidPlayerID
	}
	if err := req.Validate(); err != nil {
		return domain.PlayerWallet{}, err
	}
	return s.repo.CreditPlayerWallet(ctx, playerID, req.Amount)
}

func (s *MarketService) GetPlayerInventoryItem(ctx context.Context, playerID, itemID string) (domain.PlayerInventoryItem, error) {
	if playerID == "" {
		return domain.PlayerInventoryItem{}, domain.ErrInvalidPlayerID
	}
	if itemID == "" {
		return domain.PlayerInventoryItem{}, domain.ErrInvalidItemID
	}
	return s.repo.GetPlayerInventoryItem(ctx, playerID, itemID)
}

func (s *MarketService) GrantPlayerInventoryItem(ctx context.Context, playerID string, req domain.GrantInventoryRequest) (domain.PlayerInventoryItem, error) {
	if playerID == "" {
		return domain.PlayerInventoryItem{}, domain.ErrInvalidPlayerID
	}
	if err := req.Validate(); err != nil {
		return domain.PlayerInventoryItem{}, err
	}
	return s.repo.GrantPlayerInventoryItem(ctx, playerID, req.ItemID, req.Quantity)
}

func (s *MarketService) Buy(ctx context.Context, req domain.TradeRequest) (domain.TradeResult, error) {
	if err := req.Validate(); err != nil {
		return domain.TradeResult{}, err
	}
	return s.repo.Buy(ctx, req, s.engine)
}

func (s *MarketService) Sell(ctx context.Context, req domain.TradeRequest) (domain.TradeResult, error) {
	if err := req.Validate(); err != nil {
		return domain.TradeResult{}, err
	}
	return s.repo.Sell(ctx, req, s.engine)
}

func (s *MarketService) CreateItem(ctx context.Context, req domain.AdminCreateItemRequest) (domain.MarketView, error) {
	if err := req.Validate(); err != nil {
		return domain.MarketView{}, err
	}

	state, err := s.repo.CreateItem(ctx, req)
	if err != nil {
		return domain.MarketView{}, err
	}
	return s.engine.ToView(state)
}

func (s *MarketService) UpdateBasePrice(ctx context.Context, itemID string, req domain.AdminUpdateBasePriceRequest) (domain.MarketView, error) {
	if itemID == "" {
		return domain.MarketView{}, domain.ErrInvalidItemID
	}
	if err := req.Validate(); err != nil {
		return domain.MarketView{}, err
	}

	state, err := s.repo.UpdateBasePrice(ctx, itemID, req)
	if err != nil {
		return domain.MarketView{}, err
	}
	return s.engine.ToView(state)
}

func (s *MarketService) RestockItem(ctx context.Context, itemID string, req domain.AdminRestockRequest) (domain.MarketView, error) {
	if itemID == "" {
		return domain.MarketView{}, domain.ErrInvalidItemID
	}
	if err := req.Validate(); err != nil {
		return domain.MarketView{}, err
	}

	state, err := s.repo.RestockItem(ctx, itemID, req)
	if err != nil {
		return domain.MarketView{}, err
	}
	return s.engine.ToView(state)
}

func (s *MarketService) SetMarketEnabled(ctx context.Context, itemID string, req domain.AdminSetMarketEnabledRequest) (domain.MarketView, error) {
	if itemID == "" {
		return domain.MarketView{}, domain.ErrInvalidItemID
	}

	state, err := s.repo.SetMarketEnabled(ctx, itemID, req)
	if err != nil {
		return domain.MarketView{}, err
	}
	return s.engine.ToView(state)
}

func (s *MarketService) SetListed(ctx context.Context, itemID string, req domain.AdminSetListedRequest) (domain.MarketView, error) {
	if itemID == "" {
		return domain.MarketView{}, domain.ErrInvalidItemID
	}

	state, err := s.repo.SetListed(ctx, itemID, req)
	if err != nil {
		return domain.MarketView{}, err
	}
	return s.engine.ToView(state)
}
