package handler

import (
	"demo-api/model"
	"demo-api/service"
	"demo-api/store"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type OrderHandler struct {
	svc *service.OrderService
}

func NewRouter(svc *service.OrderService) *gin.Engine {
	h := &OrderHandler{svc: svc}
	r := gin.Default()

	r.GET("/health", h.health)
	r.POST("/orders", h.placeOrder)
	r.GET("/orders", h.listOrders)
	r.GET("/orders/:id", h.getOrderByID)
	r.GET("/tables/:tableNumber/orders", h.getOrdersByTable)
	r.POST("/orders/:id/pay", h.payOrder)

	return r
}

func (h *OrderHandler) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *OrderHandler) placeOrder(c *gin.Context) {
	var req model.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}

	order, err := h.svc.PlaceOrder(req)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusCreated, order)
}

func (h *OrderHandler) listOrders(c *gin.Context) {
	orders, err := h.svc.ListOrders(c.Query("table"), c.Query("status"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, orders)
}

func (h *OrderHandler) getOrderByID(c *gin.Context) {
	order, err := h.svc.GetOrderByID(c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

func (h *OrderHandler) getOrdersByTable(c *gin.Context) {
	orders, err := h.svc.GetOrdersByTable(c.Param("tableNumber"), c.Query("status"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, orders)
}

func (h *OrderHandler) payOrder(c *gin.Context) {
	var req model.PayOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}

	order, err := h.svc.PayOrder(c.Param("id"), req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrOrderNotFound):
		c.JSON(http.StatusNotFound, model.ErrorResponse{Error: err.Error()})
	case errors.Is(err, store.ErrOrderAlreadyExists), errors.Is(err, service.ErrOrderAlreadyClosed):
		c.JSON(http.StatusConflict, model.ErrorResponse{Error: err.Error()})
	case errors.Is(err, service.ErrInvalidOrder), errors.Is(err, service.ErrInvalidPayment), errors.Is(err, service.ErrInsufficientPayment):
		c.JSON(http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, model.ErrorResponse{Error: err.Error()})
	}
}
