package data

import (
	"client/dto"
	appErrors "client/error"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
)

var (
	mu       sync.RWMutex
	Products []dto.Item
	once     sync.Once
)

func InitProducts() error {
	return InitProductsFromFile("data.json")
}

func InitProductsFromFile(path string) error {
	var initErr error
	once.Do(func() {
		items, err := LoadProducts(path)
		if err != nil {
			initErr = err
			return
		}
		SetProducts(items)
	})
	return initErr
}

func LoadProducts(path string) ([]dto.Item, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s: %w", path, err)
	}
	defer file.Close()

	var items []dto.Item
	if err := json.NewDecoder(file).Decode(&items); err != nil {
		return nil, fmt.Errorf("failed to decode JSON from %s: %w", path, err)
	}

	return items, nil
}

func SetProducts(items []dto.Item) {
	mu.Lock()
	defer mu.Unlock()
	copied := make([]dto.Item, len(items))
	copy(copied, items)
	Products = copied
}

func AllProducts() []dto.Item {
	mu.RLock()
	defer mu.RUnlock()
	copied := make([]dto.Item, len(Products))
	copy(copied, Products)
	return copied
}

func FindByName(name string) (dto.Item, error) {
	target := strings.TrimSpace(name)
	mu.RLock()
	defer mu.RUnlock()

	for _, v := range Products {
		if strings.EqualFold(target, v.Name) {
			return v, nil
		}
	}

	return dto.Item{}, appErrors.ErrProductEmpty
}

func SyncProducts() ([]dto.Item, error) {
	return LoadProducts("data.json")
}
