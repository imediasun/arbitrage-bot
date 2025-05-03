package exchange

// PriceUpdate представляет собой изменение цены.
type PriceUpdate struct {
	Exchange string
	Symbol   string
	Price    float64
}

// ExchangeClient интерфейс для всех биржевых клиентов.
type ExchangeClient interface {
	StartPriceStream(updates chan<- PriceUpdate) error
}
