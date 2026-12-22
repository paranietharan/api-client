package main

import (
	"demo-api/handler"
	"demo-api/service"
	"demo-api/store"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8085"
	}

	orderStore := store.NewMemoryOrderStore()
	orderService := service.NewOrderService(orderStore)
	router := handler.NewRouter(orderService)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("demo-api listening on http://localhost:%s", port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server failed: %v", err)
	}
}
