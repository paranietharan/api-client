package main

import (
	"client/config"
	"client/data"
	"client/dto"
	appErrors "client/error"
	"client/helper"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	runDemo := flag.Bool("demo", false, "run the end-to-end restaurant order lifecycle demo against demo-api")
	flag.Parse()

	cfg := config.Load()

	if err := data.InitProductsFromFile(cfg.DataFile); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load menu products from %s: %v\n", cfg.DataFile, err)
		os.Exit(1)
	}

	products := data.AllProducts()
	if len(products) == 0 {
		fmt.Fprintf(os.Stderr, "Menu catalog %s is empty\n", cfg.DataFile)
		os.Exit(1)
	}

	svc := helper.NewOrderService(cfg)

	if *runDemo {
		if err := executeDemoFlow(context.Background(), svc); err != nil {
			fmt.Fprintf(os.Stderr, "Demo flow failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	log.Printf("Menu loaded: %d items (first: %s $%.2f)", len(products), products[0].Name, products[0].UnitPrice)
	log.Printf("client adapter listening on http://localhost:%s (upstream: %s)", cfg.ServerPort, cfg.BaseUrl)

	router := NewRouter(svc)
	srv := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server failed: %v", err)
	}
}

func NewRouter(svc *helper.OrderService) *gin.Engine {
	router := gin.Default()

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/menu", func(c *gin.Context) {
		c.JSON(http.StatusOK, data.AllProducts())
	})

	submitHandler := makeSubmitOrderHandler(svc)
	router.POST("/order", submitHandler)
	router.POST("/orders", submitHandler)

	router.GET("/tables/:tableNumber/orders", func(c *gin.Context) {
		orders, err := svc.CheckOrdersByTable(c.Request.Context(), c.Param("tableNumber"), c.Query("status"))
		if err != nil {
			writeUpstreamError(c, err)
			return
		}
		c.JSON(http.StatusOK, orders)
	})

	router.GET("/orders/:id", func(c *gin.Context) {
		order, err := svc.GetOrderByID(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeUpstreamError(c, err)
			return
		}
		c.JSON(http.StatusOK, order)
	})

	router.POST("/orders/:id/pay", func(c *gin.Context) {
		var req dto.PayOrderReq
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		order, err := svc.PayOrder(c.Request.Context(), c.Param("id"), req)
		if err != nil {
			writeUpstreamError(c, err)
			return
		}
		c.JSON(http.StatusOK, order)
	})

	router.GET("/orders/:id/confirm-closed", func(c *gin.Context) {
		order, closed, err := svc.ConfirmOrderClosed(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeUpstreamError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"order":            order,
			"confirmed_closed": closed,
		})
	})

	router.POST("/demo/order-flow", func(c *gin.Context) {
		var req dto.DemoFlowReq
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		payload, err := buildOrderPayload("", req.TableNumber, req.Items)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		result, err := svc.RunFullOrderFlow(c.Request.Context(), payload, req.PaymentMethod)
		if err != nil {
			writeUpstreamError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	})

	return router
}

func makeSubmitOrderHandler(svc *helper.OrderService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var newOrder dto.OrderReq
		if err := c.ShouldBindJSON(&newOrder); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		payload, err := buildOrderPayload(newOrder.ID, newOrder.TableNumber, newOrder.Items)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		created, err := svc.PlaceOrder(c.Request.Context(), payload)
		if err != nil {
			writeUpstreamError(c, err)
			return
		}
		c.JSON(http.StatusCreated, created)
	}
}

func buildOrderPayload(id, tableNumber string, reqItems []dto.ReqItem) (dto.Order, error) {
	payload := dto.Order{
		ID:          strings.TrimSpace(id),
		TableNumber: strings.TrimSpace(tableNumber),
		Items:       make([]dto.Item, 0, len(reqItems)),
	}

	for _, v := range reqItems {
		item, err := data.FindByName(v.Name)
		if err != nil {
			return dto.Order{}, fmt.Errorf("unknown menu item %q: %w", v.Name, err)
		}
		item.Qty = v.Qty
		payload.Items = append(payload.Items, item)
	}

	return payload, nil
}

func writeUpstreamError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appErrors.ErrBadRequest):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrInvalidAuth):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrTooManyRequests):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	}
}

func executeDemoFlow(ctx context.Context, svc *helper.OrderService) error {
	payload, err := buildOrderPayload("", "T-5", []dto.ReqItem{
		{Name: "Burger", Qty: 2},
		{Name: "Fries", Qty: 1},
		{Name: "Coke", Qty: 2},
	})
	if err != nil {
		return err
	}

	result, err := svc.RunFullOrderFlow(ctx, payload, "CARD")
	if err != nil {
		return err
	}

	fmt.Printf("Step 1 - Order Placed: id=%s table=%s total=$%.2f status=%s items=%d\n",
		result.PlacedOrder.ID,
		result.PlacedOrder.TableNumber,
		result.PlacedOrder.TotalAmount,
		result.PlacedOrder.Status,
		len(result.PlacedOrder.Items),
	)
	fmt.Printf("Step 2 - Table Lookup (Before Payment): table=%s orders_found=%d\n",
		result.PlacedOrder.TableNumber,
		len(result.TableOrdersBefore),
	)
	fmt.Printf("Step 3 - Payment Completed: id=%s paid=$%.2f method=%s status=%s\n",
		result.PaidOrder.ID,
		result.PaidOrder.PaidAmount,
		result.PaidOrder.PaymentMethod,
		result.PaidOrder.Status,
	)
	fmt.Printf("Step 4 - Refetched & Confirmed Closed: id=%s status=%s table_orders=%d confirmed_closed=%v\n",
		result.RefetchedOrder.ID,
		result.RefetchedOrder.Status,
		len(result.TableOrdersAfter),
		result.ConfirmedClosed,
	)
	return nil
}
