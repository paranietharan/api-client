package service

import (
	"demo-api/model"
	"demo-api/store"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

var (
	ErrInvalidOrder        = errors.New("invalid order")
	ErrOrderAlreadyClosed  = errors.New("order is already closed")
	ErrInsufficientPayment = errors.New("insufficient payment amount")
	ErrInvalidPayment      = errors.New("invalid payment")
)

type OrderService struct {
	store *store.MemoryOrderStore
}

func NewOrderService(s *store.MemoryOrderStore) *OrderService {
	return &OrderService{store: s}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func normalizeStatus(status string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(status))
	if s == "" || s == model.StatusOpen || s == model.StatusClosed {
		return s, nil
	}
	return "", fmt.Errorf("%w: unsupported status filter %q", ErrInvalidOrder, status)
}

func (s *OrderService) PlaceOrder(req model.CreateOrderRequest) (model.Order, error) {
	table := strings.TrimSpace(req.TableNumber)
	if table == "" {
		return model.Order{}, fmt.Errorf("%w: table_number is required", ErrInvalidOrder)
	}
	if len(req.Items) == 0 {
		return model.Order{}, fmt.Errorf("%w: at least one item is required", ErrInvalidOrder)
	}

	items := make([]model.OrderItem, 0, len(req.Items))
	var total float64
	for i, item := range req.Items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			return model.Order{}, fmt.Errorf("%w: item[%d].name is required", ErrInvalidOrder, i)
		}
		if item.Qty <= 0 {
			return model.Order{}, fmt.Errorf("%w: item[%d].qty must be greater than 0", ErrInvalidOrder, i)
		}
		if item.UnitPrice <= 0 {
			return model.Order{}, fmt.Errorf("%w: item[%d].unit_price must be greater than 0", ErrInvalidOrder, i)
		}
		lineTotal := round2(item.UnitPrice * float64(item.Qty))
		total += lineTotal
		items = append(items, model.OrderItem{
			ID:        strings.TrimSpace(item.ID),
			Name:      name,
			Qty:       item.Qty,
			UnitPrice: round2(item.UnitPrice),
			LineTotal: lineTotal,
		})
	}

	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = s.store.NextID()
	}

	order := model.Order{
		ID:          id,
		TableNumber: table,
		Items:       items,
		TotalAmount: round2(total),
		PaidAmount:  0,
		Status:      model.StatusOpen,
		CreatedAt:   time.Now().UTC(),
		ClosedAt:    nil,
	}

	return s.store.Create(order)
}

func (s *OrderService) GetOrderByID(id string) (model.Order, error) {
	return s.store.GetByID(strings.TrimSpace(id))
}

func (s *OrderService) GetOrdersByTable(tableNumber, status string) ([]model.Order, error) {
	table := strings.TrimSpace(tableNumber)
	if table == "" {
		return nil, fmt.Errorf("%w: table_number is required", ErrInvalidOrder)
	}
	normStatus, err := normalizeStatus(status)
	if err != nil {
		return nil, err
	}
	return s.store.ListByTable(table, normStatus), nil
}

func (s *OrderService) ListOrders(tableNumber, status string) ([]model.Order, error) {
	if strings.TrimSpace(tableNumber) != "" {
		return s.GetOrdersByTable(tableNumber, status)
	}
	normStatus, err := normalizeStatus(status)
	if err != nil {
		return nil, err
	}
	return s.store.ListAll(normStatus), nil
}

func (s *OrderService) PayOrder(id string, req model.PayOrderRequest) (model.Order, error) {
	if req.Amount <= 0 {
		return model.Order{}, fmt.Errorf("%w: amount must be greater than 0", ErrInvalidPayment)
	}

	method := strings.ToUpper(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "CARD"
	}

	return s.store.UpdateByID(strings.TrimSpace(id), func(order *model.Order) error {
		if order.Status == model.StatusClosed {
			return ErrOrderAlreadyClosed
		}
		if math.Round(req.Amount*100) < math.Round(order.TotalAmount*100) {
			return fmt.Errorf("%w: paid %.2f but total is %.2f", ErrInsufficientPayment, req.Amount, order.TotalAmount)
		}
		now := time.Now().UTC()
		order.PaidAmount = round2(req.Amount)
		order.PaymentMethod = method
		order.Status = model.StatusClosed
		order.ClosedAt = &now
		return nil
	})
}
