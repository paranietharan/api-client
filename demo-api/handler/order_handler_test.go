package handler

import (
	"bytes"
	"demo-api/model"
	"demo-api/service"
	"demo-api/store"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func setupTestRouter() http.Handler {
	s := store.NewMemoryOrderStore()
	svc := service.NewOrderService(s)
	return NewRouter(svc)
}

func doJSON(t *testing.T, router http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("failed to encode request body: %v", err)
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

func TestFullOrderLifecycle(t *testing.T) {
	router := setupTestRouter()

	// Place order
	createReq := model.CreateOrderRequest{
		TableNumber: "T-5",
		Items: []model.OrderItem{
			{ID: "101", Name: "Burger", Qty: 2, UnitPrice: 12.50},
			{ID: "105", Name: "Fries", Qty: 1, UnitPrice: 4.50},
			{ID: "104", Name: "Coke", Qty: 2, UnitPrice: 3.00},
		},
	}
	rec := doJSON(t, router, http.MethodPost, "/orders", createReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}

	var placed model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &placed); err != nil {
		t.Fatalf("failed to decode placed order: %v", err)
	}
	if placed.ID == "" {
		t.Fatal("expected generated order ID")
	}
	if placed.Status != model.StatusOpen {
		t.Fatalf("expected status OPEN, got %s", placed.Status)
	}
	if placed.TotalAmount != 35.50 {
		t.Fatalf("expected total 35.50, got %.2f", placed.TotalAmount)
	}

	// Check by table (route param)
	rec = doJSON(t, router, http.MethodGet, "/tables/t-5/orders", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from table lookup, got %d: %s", rec.Code, rec.Body.String())
	}
	var tableOrders []model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &tableOrders); err != nil {
		t.Fatalf("failed to decode table orders: %v", err)
	}
	if len(tableOrders) != 1 || tableOrders[0].ID != placed.ID {
		t.Fatalf("expected placed order %s on table T-5, got %+v", placed.ID, tableOrders)
	}

	// Check by table (query param)
	rec = doJSON(t, router, http.MethodGet, "/orders?table=T-5&status=OPEN", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from query lookup, got %d: %s", rec.Code, rec.Body.String())
	}
	var queryOrders []model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &queryOrders); err != nil {
		t.Fatalf("failed to decode query orders: %v", err)
	}
	if len(queryOrders) != 1 || queryOrders[0].ID != placed.ID {
		t.Fatalf("expected placed order %s from query filter, got %+v", placed.ID, queryOrders)
	}

	// Pay insufficient amount -> 400 and stays OPEN
	rec = doJSON(t, router, http.MethodPost, "/orders/"+placed.ID+"/pay", model.PayOrderRequest{
		Amount:        10.00,
		PaymentMethod: "CASH",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for insufficient payment, got %d: %s", rec.Code, rec.Body.String())
	}

	// Confirm still OPEN
	rec = doJSON(t, router, http.MethodGet, "/orders/"+placed.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on refetch, got %d", rec.Code)
	}
	var stillOpen model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &stillOpen); err != nil {
		t.Fatalf("failed to decode refetched open order: %v", err)
	}
	if stillOpen.Status != model.StatusOpen {
		t.Fatalf("expected status to remain OPEN, got %s", stillOpen.Status)
	}

	// Pay full amount -> 200 CLOSED
	rec = doJSON(t, router, http.MethodPost, "/orders/"+placed.ID+"/pay", model.PayOrderRequest{
		Amount:        placed.TotalAmount,
		PaymentMethod: "card",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on payment, got %d: %s", rec.Code, rec.Body.String())
	}
	var paid model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &paid); err != nil {
		t.Fatalf("failed to decode paid order: %v", err)
	}
	if paid.Status != model.StatusClosed {
		t.Fatalf("expected status CLOSED, got %s", paid.Status)
	}
	if paid.ClosedAt == nil {
		t.Fatal("expected closed_at to be set")
	}
	if paid.PaymentMethod != "CARD" {
		t.Fatalf("expected payment_method CARD, got %s", paid.PaymentMethod)
	}

	// Double pay -> 409 Conflict
	rec = doJSON(t, router, http.MethodPost, "/orders/"+placed.ID+"/pay", model.PayOrderRequest{
		Amount:        placed.TotalAmount,
		PaymentMethod: "CARD",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on double pay, got %d: %s", rec.Code, rec.Body.String())
	}

	// Refetch by ID and confirm CLOSED
	rec = doJSON(t, router, http.MethodGet, "/orders/"+placed.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on final refetch, got %d", rec.Code)
	}
	var refetched model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &refetched); err != nil {
		t.Fatalf("failed to decode final order: %v", err)
	}
	if refetched.Status != model.StatusClosed || refetched.PaidAmount != 35.50 {
		t.Fatalf("unexpected refetched order: %+v", refetched)
	}

	// Refetch by table and confirm CLOSED
	rec = doJSON(t, router, http.MethodGet, "/tables/T-5/orders?status=CLOSED", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on closed table filter, got %d", rec.Code)
	}
	var closedOrders []model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &closedOrders); err != nil {
		t.Fatalf("failed to decode closed table orders: %v", err)
	}
	if len(closedOrders) != 1 || closedOrders[0].Status != model.StatusClosed {
		t.Fatalf("expected 1 closed order for T-5, got %+v", closedOrders)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	router := setupTestRouter()

	tests := []struct {
		name   string
		method string
		path   string
		body   any
		status int
	}{
		{
			name:   "missing table number",
			method: http.MethodPost,
			path:   "/orders",
			body: model.CreateOrderRequest{
				Items: []model.OrderItem{{Name: "Burger", Qty: 1, UnitPrice: 10}},
			},
			status: http.StatusBadRequest,
		},
		{
			name:   "empty items",
			method: http.MethodPost,
			path:   "/orders",
			body: model.CreateOrderRequest{
				TableNumber: "T-1",
				Items:       []model.OrderItem{},
			},
			status: http.StatusBadRequest,
		},
		{
			name:   "non-positive quantity",
			method: http.MethodPost,
			path:   "/orders",
			body: model.CreateOrderRequest{
				TableNumber: "T-1",
				Items:       []model.OrderItem{{Name: "Burger", Qty: 0, UnitPrice: 10}},
			},
			status: http.StatusBadRequest,
		},
		{
			name:   "unknown order id",
			method: http.MethodGet,
			path:   "/orders/ORD-9999",
			status: http.StatusNotFound,
		},
		{
			name:   "unknown table returns empty json array",
			method: http.MethodGet,
			path:   "/tables/T-404/orders",
			status: http.StatusOK,
		},
		{
			name:   "invalid status filter",
			method: http.MethodGet,
			path:   "/tables/T-1/orders?status=UNKNOWN",
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, router, tc.method, tc.path, tc.body)
			if rec.Code != tc.status {
				t.Fatalf("expected status %d, got %d: %s", tc.status, rec.Code, rec.Body.String())
			}
			if tc.path == "/tables/T-404/orders" && rec.Body.String() != "[]" {
				t.Fatalf("expected empty JSON array [], got %q", rec.Body.String())
			}
		})
	}
}

func TestConcurrentPayOrder(t *testing.T) {
	router := setupTestRouter()

	rec := doJSON(t, router, http.MethodPost, "/orders", model.CreateOrderRequest{
		TableNumber: "T-7",
		Items: []model.OrderItem{
			{ID: "102", Name: "Pizza", Qty: 1, UnitPrice: 15.00},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", rec.Code)
	}
	var placed model.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &placed); err != nil {
		t.Fatalf("decode error: %v", err)
	}

	const workers = 10
	var wg sync.WaitGroup
	codes := make(chan int, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := doJSON(t, router, http.MethodPost, "/orders/"+placed.ID+"/pay", model.PayOrderRequest{
				Amount:        15.00,
				PaymentMethod: "CARD",
			})
			codes <- r.Code
		}()
	}

	wg.Wait()
	close(codes)

	okCount := 0
	conflictCount := 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusConflict:
			conflictCount++
		default:
			t.Fatalf("unexpected status code during concurrent pay: %d", code)
		}
	}

	if okCount != 1 || conflictCount != workers-1 {
		t.Fatalf("expected 1 OK and %d conflicts, got %d OK and %d conflicts", workers-1, okCount, conflictCount)
	}
}
