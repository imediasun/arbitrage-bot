package simulator

import (
	"sync"
)

// Balance представляет виртуальный баланс пользователя на бирже.
type Balance struct {
	mu     sync.RWMutex
	assets map[string]float64 // Монета -> Количество
}

// NewBalance создает новый баланс с заданными начальными активами.
func NewBalance() *Balance {
	return &Balance{
		assets: make(map[string]float64),
	}
}

// Get возвращает количество монет на балансе.
func (b *Balance) Get(asset string) float64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.assets[asset]
}

// Add увеличивает баланс по монете.
func (b *Balance) Add(asset string, amount float64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.assets[asset] += amount
}

// Sub уменьшает баланс по монете.
func (b *Balance) Sub(asset string, amount float64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.assets[asset] < amount {
		return false
	}
	b.assets[asset] -= amount
	return true
}
