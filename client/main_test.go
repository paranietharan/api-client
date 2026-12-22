package main

import (
	"bytes"
	"client/config"
	"client/data"
	"client/dto"
	"client/helper"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func setupUpstreamMock(t *testing.T) *httptest.Server {
	t.Helper()

	var (
		mu     sync.Mutex
		orders = make(map[string]dto.Order)
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var o dto.Order
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		var total float64
		for i := range o.Items {
			o.Items[i].LineTotal = math.Round(o.Items[i].UnitPrice*float64(o.Items[i].Qty)*100) / 100
			total += o.Items[i].LineTotal
		}
		if o.ID == "" {
			o.ID = "ORD-0100"
		}
		now := time.Now().UTC()
		o.TotalAmount = math.Round(total*100) / 100
		o.Status = dto.OrderStatusOpen
		o.CreatedAt = &now

		mu.Lock()
		orders[o.ID] = o
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(o)
	})
	mux.HandleFunc("GET /tables/{tableNumber}/orders", func(w http.ResponseWriter, r *http.Request) {
		table := r.PathValue("tableNumber")
		mu.Lock()
		out := make([]dto.Order, 0)
		for _, o := range orders {
			if strings.EqualFold(o.TableNumber, table) {
				out = append(out, o)
			}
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
			_, _ = w.Write([]byte(`{"error":"not found"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(o)
	})
	mux.HandleFunc("POST /orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var req dto.PayOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		mu.Lock()
		o, ok := orders[id]
		if !ok {
			mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
			return
		}
		now := time.Now().UTC()
		o.PaidAmount = req.Amount
		o.PaymentMethod = req.PaymentMethod
		o.Status = dto.OrderStatusClosed
		o.ClosedAt = &now
		orders[id] = o
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(o)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func sendJSON(t *testing.T, router http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("marshal error: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestClientRouterEndpoints(t *testing.T) {
	data.SetProducts([]dto.Item{
		{ID: "101", Name: "Burger", UnitPrice: 12.50},
		{ID: "104", Name: "Coke", UnitPrice: 3.00},
	})
	upstream := setupUpstreamMock(t)
	router := NewRouter(helper.NewOrderService(config.Config{BaseUrl: upstream.URL, Timeout: 5 * time.Second}))

	// GET /menu
	rec := sendJSON(t, router, http.MethodGet, "/menu", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /menu, got %d", rec.Code)
	}

	// POST /order with unknown item -> 400
	rec = sendJSON(t, router, http.MethodPost, "/order", dto.OrderReq{
		TableNumber: "T-3",
		Items:       []dto.ReqItem{{Name: "Unicorn", Qty: 1}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown item, got %d: %s", rec.Code, rec.Body.String())
	}

	// POST /order with valid items preserves qty
	rec = sendJSON(t, router, http.MethodPost, "/order", dto.OrderReq{
		ID:          "ORD-CUSTOM-1",
		TableNumber: "T-3",
		Items:       []dto.ReqItem{{Name: "burger", Qty: 2}, {Name: "Coke", Qty: 1}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 from POST /order, got %d: %s", rec.Code, rec.Body.String())
	}
	var placed dto.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &placed); err != nil {
		t.Fatalf("decode placed error: %v", err)
	}
	if placed.Items[0].Qty != 2 || placed.TotalAmount != 28.00 {
		t.Fatalf("expected qty 2 and total 28.00, got %+v", placed)
	}

	// GET /tables/:tableNumber/orders
	rec = sendJSON(t, router, http.MethodGet, "/tables/T-3/orders", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from table lookup, got %d", rec.Code)
	}

	// POST /orders/:id/pay
	rec = sendJSON(t, router, http.MethodPost, "/orders/ORD-CUSTOM-1/pay", dto.PayOrderReq{
		Amount:        28.00,
		PaymentMethod: "CARD",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from pay, got %d: %s", rec.Code, rec.Body.String())
	}

	// GET /orders/:id/confirm-closed
	rec = sendJSON(t, router, http.MethodGet, "/orders/ORD-CUSTOM-1/confirm-closed", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from confirm-closed, got %d", rec.Code)
	}
	var confirmResp struct {
		Order           dto.Order `json:"order"`
		ConfirmedClosed bool      `json:"confirmed_closed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &confirmResp); err != nil {
		t.Fatalf("decode confirm error: %v", err)
	}
	if !confirmResp.ConfirmedClosed || confirmResp.Order.Status != dto.OrderStatusClosed {
		t.Fatalf("expected confirmed_closed=true, got %+v", confirmResp)
	}

	// POST /demo/order-flow
	rec = sendJSON(t, router, http.MethodPost, "/demo/order-flow", dto.DemoFlowReq{
		TableNumber:   "T-9",
		Items:         []dto.ReqItem{{Name: "Burger", Qty: 1}},
		PaymentMethod: "CASH",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /demo/order-flow, got %d: %s", rec.Code, rec.Body.String())
	}
	var flowResp dto.OrderFlowResult
	if err := json.Unmarshal(rec.Body.Bytes(), &flowResp); err != nil {
		t.Fatalf("decode flow error: %v", err)
	}
	if !flowResp.ConfirmedClosed || flowResp.RefetchedOrder.Status != dto.OrderStatusClosed {
		t.Fatalf("expected closed order from demo flow, got %+v", flowResp)
	}
}
