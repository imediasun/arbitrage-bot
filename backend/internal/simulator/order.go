package simulator

import "time"

// OrderType определяет тип ордера: покупка или продажа.
type OrderType string

const (
	OrderTypeBuy  OrderType = "BUY"
	OrderTypeSell OrderType = "SELL"
)

// Order описывает виртуальный ордер в симуляторе.
type Order struct {
	ID         int64
	Asset      string
	Quantity   float64
	Price      float64
	Type       OrderType
	CreateTime time.Time
}
