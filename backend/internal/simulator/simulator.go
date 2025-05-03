package simulator

import (
	"arbitrage-bot/internal/exchange"
	"fmt"
	"sync"
	"time"
)

// Simulator управляет всеми операциями симуляции сделок.
type Simulator struct {
	balance *Balance
	orders  []*Order
	orderID int64
	mu      sync.Mutex
	FeeRate float64                       // Торговая комиссия в процентах, например 0.1% = 0.001
	prices  map[string]map[string]float64 // карта цен: биржа -> монета -> цена
}

// NewSimulator создает новый симулятор с пустым балансом.
func NewSimulator() *Simulator {
	return &Simulator{
		balance: NewBalance(),
		orders:  make([]*Order, 0),
		FeeRate: 0.001, // стандартная комиссия 0.1%
		prices:  make(map[string]map[string]float64),
	}
}

// PlaceOrder размещает ордер и сразу исполняет его по текущей цене.
func (s *Simulator) PlaceOrder(asset string, quantity, price float64, orderType OrderType) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.orderID++
	order := &Order{
		ID:         s.orderID,
		Asset:      asset,
		Quantity:   quantity,
		Price:      price,
		Type:       orderType,
		CreateTime: time.Now(),
	}

	// Исполняем ордер
	switch orderType {
	case OrderTypeBuy:
		//cost := quantity * price * (1 + s.FeeRate)
		// Допустим у нас всегда есть бесконечный USDT для симуляции покупки
		s.balance.Add(asset, quantity)
		fmt.Printf("[BUY] Куплено %.4f %s по цене %.4f (с комиссией)\n", quantity, asset, price)

	case OrderTypeSell:
		if s.balance.Sub(asset, quantity) {
			revenue := quantity * price * (1 - s.FeeRate)
			s.balance.Add("USDT", revenue)
			fmt.Printf("[SELL] Продано %.4f %s по цене %.4f (с комиссией)\n", quantity, asset, price)
		} else {
			fmt.Printf("[ERROR] Недостаточно %s для продажи %.4f\n", asset, quantity)
			return
		}
	}

	s.orders = append(s.orders, order)
}

// GetBalance возвращает текущий баланс всех активов.
func (s *Simulator) GetBalance() map[string]float64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	copied := make(map[string]float64)
	for k, v := range s.balance.assets {
		copied[k] = v
	}
	return copied
}

// UpdatePrice обновляет цену для биржи и монеты.
func (s *Simulator) UpdatePrice(update exchange.PriceUpdate) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.prices[update.Exchange] == nil {
		s.prices[update.Exchange] = make(map[string]float64)
	}
	s.prices[update.Exchange][update.Symbol] = update.Price
}

// CheckArbitrage проверяет разницу цен между биржами.
func (s *Simulator) CheckArbitrage() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for symbol, binancePrice := range s.prices["Binance"] {
		kucoinPrice, ok := s.prices["KuCoin"][symbol]
		if !ok {
			continue
		}

		diff := binancePrice - kucoinPrice
		if diff > 0 {
			fmt.Printf("[ARBITRAGE] %s: Binance %.4f > KuCoin %.4f (+%.4f)\n", symbol, binancePrice, kucoinPrice, diff)
		} else if diff < 0 {
			fmt.Printf("[ARBITRAGE] %s: KuCoin %.4f > Binance %.4f (+%.4f)\n", symbol, kucoinPrice, binancePrice, -diff)
		}
	}
}
