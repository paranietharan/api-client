package helper

import (
	"client/config"
	"client/dto"
	appErrors "client/error"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func newMockDemoAPI(t *testing.T, keepOpenAfterPay bool) *httptest.Server {
	t.Helper()

	var (
		mu     sync.Mutex
		orders = make(map[string]dto.Order)
	)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var req dto.Order
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		var total float64
		for i := range req.Items {
			req.Items[i].LineTotal = math.Round(req.Items[i].UnitPrice*float64(req.Items[i].Qty)*100) / 100
			total += req.Items[i].LineTotal
		}
		if req.ID == "" {
			req.ID = "ORD-0001"
		}
		now := time.Now().UTC()
		req.TotalAmount = math.Round(total*100) / 100
		req.Status = dto.OrderStatusOpen
		req.CreatedAt = &now

		mu.Lock()
		orders[req.ID] = req
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(req)
	})

	mux.HandleFunc("GET /tables/{tableNumber}/orders", func(w http.ResponseWriter, r *http.Request) {
		table := r.PathValue("tableNumber")
		status := r.URL.Query().Get("status")

		mu.Lock()
		out := make([]dto.Order, 0)
		for _, o := range orders {
			if !strings.EqualFold(o.TableNumber, table) {
				continue
			}
			if status != "" && !strings.EqualFold(o.Status, status) {
				continue
			}
			out = append(out, o)
		}
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})

	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		mu.Lock()
		o, ok := orders[id]
		mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"order not found"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(o)
	})

	mux.HandleFunc("POST /orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var req dto.PayOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}

		mu.Lock()
		o, ok := orders[id]
		if !ok {
			mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"order not found"}`))
			return
		}
		if o.Status == dto.OrderStatusClosed {
			mu.Unlock()
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"order is already closed"}`))
			return
		}
		if req.Amount < o.TotalAmount {
			mu.Unlock()
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"insufficient payment"}`))
			return
		}
		o.PaidAmount = req.Amount
		o.PaymentMethod = req.PaymentMethod
		if !keepOpenAfterPay {
			now := time.Now().UTC()
			o.Status = dto.OrderStatusClosed
			o.ClosedAt = &now
		}
		orders[id] = o
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(o)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestRunFullOrderFlow(t *testing.T) {
	srv := newMockDemoAPI(t, false)
	svc := NewOrderService(config.Config{BaseUrl: srv.URL, Timeout: 5 * time.Second})

	res, err := svc.RunFullOrderFlow(context.Background(), dto.Order{
		TableNumber: "T-5",
		Items: []dto.Item{
			{ID: "101", Name: "Burger", Qty: 2, UnitPrice: 12.50},
			{ID: "104", Name: "Coke", Qty: 2, UnitPrice: 3.00},
		},
	}, "CARD")
	if err != nil {
		t.Fatalf("expected full order flow to succeed, got: %v", err)
	}

	if res.PlacedOrder.Status != dto.OrderStatusOpen || res.PlacedOrder.TotalAmount != 31.00 {
		t.Fatalf("unexpected placed order: %+v", res.PlacedOrder)
	}
	if len(res.TableOrdersBefore) != 1 || res.TableOrdersBefore[0].Status != dto.OrderStatusOpen {
		t.Fatalf("unexpected table orders before payment: %+v", res.TableOrdersBefore)
	}
	if res.PaidOrder.Status != dto.OrderStatusClosed || res.PaidOrder.PaidAmount != 31.00 {
		t.Fatalf("unexpected paid order: %+v", res.PaidOrder)
	}
	if res.RefetchedOrder.Status != dto.OrderStatusClosed || !res.ConfirmedClosed {
		t.Fatalf("expected refetched order to be confirmed closed: %+v", res)
	}
	if len(res.TableOrdersAfter) != 1 || res.TableOrdersAfter[0].Status != dto.OrderStatusClosed {
		t.Fatalf("unexpected table orders after payment: %+v", res.TableOrdersAfter)
	}
}

func TestRunFullOrderFlowDetectsOrderNotClosed(t *testing.T) {
	srv := newMockDemoAPI(t, true)
	svc := NewOrderService(config.Config{BaseUrl: srv.URL, Timeout: 5 * time.Second})

	_, err := svc.RunFullOrderFlow(context.Background(), dto.Order{
		TableNumber: "T-2",
		Items: []dto.Item{
			{ID: "102", Name: "Pizza", Qty: 1, UnitPrice: 15.00},
		},
	}, "CARD")
	if !errors.Is(err, appErrors.ErrOrderNotClosed) {
		t.Fatalf("expected ErrOrderNotClosed, got: %v", err)
	}
}

func TestErrorMappings(t *testing.T) {
	srv := newMockDemoAPI(t, false)
	svc := NewOrderService(config.Config{BaseUrl: srv.URL, Timeout: 5 * time.Second})

	// 404 on unknown order
	_, err := svc.GetOrderByID(context.Background(), "ORD-MISSING")
	if !errors.Is(err, appErrors.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got: %v", err)
	}

	// Place and pay, then verify double pay maps to ErrConflict
	placed, err := svc.PlaceOrder(context.Background(), dto.Order{
		TableNumber: "T-8",
		Items:       []dto.Item{{ID: "105", Name: "Fries", Qty: 2, UnitPrice: 4.50}},
	})
	if err != nil {
		t.Fatalf("unexpected place error: %v", err)
	}
	if _, err := svc.PayOrder(context.Background(), placed.ID, dto.PayOrderReq{Amount: 9.00, PaymentMethod: "CASH"}); err != nil {
		t.Fatalf("unexpected pay error: %v", err)
	}
	if _, err := svc.PayOrder(context.Background(), placed.ID, dto.PayOrderReq{Amount: 9.00, PaymentMethod: "CASH"}); !errors.Is(err, appErrors.ErrConflict) {
		t.Fatalf("expected ErrConflict on double pay, got: %v", err)
	}
}
