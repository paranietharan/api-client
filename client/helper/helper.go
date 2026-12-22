package helper

import (
	"client/api"
	"client/config"
	"client/dto"
	appErrors "client/error"
	"context"
	"fmt"
	"math"
	"strings"
)

type OrderService struct {
	client *api.APIClient
}

func NewOrderService(cfg config.Config) *OrderService {
	return &OrderService{
		client: api.NewAPIClient(cfg),
	}
}

func (s *OrderService) PlaceOrder(ctx context.Context, o dto.Order) (dto.Order, error) {
	return s.client.SubmitOrder(o).Do(ctx)
}

func (s *OrderService) CheckOrdersByTable(ctx context.Context, tableNumber, status string) ([]dto.Order, error) {
	return s.client.GetOrdersByTable(tableNumber, status).Do(ctx)
}

func (s *OrderService) GetOrderByID(ctx context.Context, orderID string) (dto.Order, error) {
	return s.client.GetOrderByID(orderID).Do(ctx)
}

func (s *OrderService) PayOrder(ctx context.Context, orderID string, req dto.PayOrderReq) (dto.Order, error) {
	return s.client.PayOrder(orderID, req).Do(ctx)
}

func isOrderClosed(o dto.Order) bool {
	return strings.EqualFold(o.Status, dto.OrderStatusClosed) &&
		math.Round(o.PaidAmount*100) >= math.Round(o.TotalAmount*100)
}

func (s *OrderService) ConfirmOrderClosed(ctx context.Context, orderID string) (dto.Order, bool, error) {
	refetched, err := s.GetOrderByID(ctx, orderID)
	if err != nil {
		return dto.Order{}, false, err
	}
	return refetched, isOrderClosed(refetched), nil
}

func (s *OrderService) RunFullOrderFlow(ctx context.Context, order dto.Order, paymentMethod string) (dto.OrderFlowResult, error) {
	var result dto.OrderFlowResult

	// 1. Place the restaurant order.
	placed, err := s.PlaceOrder(ctx, order)
	if err != nil {
		return result, fmt.Errorf("place order failed: %w", err)
	}
	if strings.TrimSpace(placed.ID) == "" {
		return result, fmt.Errorf("place order returned empty order id")
	}
	if !strings.EqualFold(placed.Status, dto.OrderStatusOpen) {
		return result, fmt.Errorf("expected placed order %s to be %s, got %s", placed.ID, dto.OrderStatusOpen, placed.Status)
	}
	result.PlacedOrder = placed

	// 2. Check orders by table and confirm the newly placed order is listed as OPEN.
	tableBefore, err := s.CheckOrdersByTable(ctx, placed.TableNumber, "")
	if err != nil {
		return result, fmt.Errorf("check orders by table %s failed: %w", placed.TableNumber, err)
	}
	foundOpen := false
	for _, o := range tableBefore {
		if o.ID == placed.ID && strings.EqualFold(o.Status, dto.OrderStatusOpen) {
			foundOpen = true
			break
		}
	}
	if !foundOpen {
		return result, fmt.Errorf("placed order %s not found with status %s on table %s", placed.ID, dto.OrderStatusOpen, placed.TableNumber)
	}
	result.TableOrdersBefore = tableBefore

	// 3. Pay the full order amount.
	method := strings.TrimSpace(paymentMethod)
	if method == "" {
		method = "CARD"
	}
	paid, err := s.PayOrder(ctx, placed.ID, dto.PayOrderReq{
		Amount:        placed.TotalAmount,
		PaymentMethod: method,
	})
	if err != nil {
		return result, fmt.Errorf("pay order %s failed: %w", placed.ID, err)
	}
	result.PaidOrder = paid

	// 4. Refetch the order by ID and by table to confirm it is CLOSED.
	refetched, closed, err := s.ConfirmOrderClosed(ctx, placed.ID)
	if err != nil {
		return result, fmt.Errorf("refetch order %s failed: %w", placed.ID, err)
	}
	if !closed {
		return result, fmt.Errorf("%w: order %s status=%s paid=%.2f total=%.2f", appErrors.ErrOrderNotClosed, refetched.ID, refetched.Status, refetched.PaidAmount, refetched.TotalAmount)
	}
	result.RefetchedOrder = refetched

	tableAfter, err := s.CheckOrdersByTable(ctx, placed.TableNumber, "")
	if err != nil {
		return result, fmt.Errorf("refetch orders by table %s failed: %w", placed.TableNumber, err)
	}
	foundClosed := false
	for _, o := range tableAfter {
		if o.ID == placed.ID && isOrderClosed(o) {
			foundClosed = true
			break
		}
	}
	if !foundClosed {
		return result, fmt.Errorf("%w: order %s not confirmed closed in table %s lookup", appErrors.ErrOrderNotClosed, placed.ID, placed.TableNumber)
	}
	result.TableOrdersAfter = tableAfter
	result.ConfirmedClosed = true

	return result, nil
}
