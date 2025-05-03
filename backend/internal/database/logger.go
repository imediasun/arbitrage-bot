package database

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v4/pgxpool"
	"strings"
	"time"
)

type Logger struct {
	db *pgxpool.Pool
}

// NewLogger принимает пул соединений
func NewLogger(db *pgxpool.Pool) *Logger {
	return &Logger{db: db}
}

// LogPriceUpdate делает UPSERT обновления цены
func (l *Logger) LogPriceUpdate(exchangeName, symbol string, price float64) error {

	// 👇 ДОБАВЬ ЭТИ ДВЕ СТРОКИ
	//log.Printf("[DEBUG] channel → %-7s %-12s %.10f", exchangeName, symbol, price)
	// если нужен стек вызовов, добавь log.Printf("%+v", debug.Stack())

	exchangeName = strings.TrimSpace(exchangeName)
	symbol = strings.TrimSpace(symbol)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	now := time.Now().Truncate(time.Second)

	query := `
INSERT INTO logs (updated_at, exchange, symbol, price, event_type)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (exchange, symbol, event_type)
DO UPDATE SET 
    price = EXCLUDED.price,
    updated_at = EXCLUDED.updated_at
`

	_, err := l.db.Exec(ctx, query,
		now,            // time
		exchangeName,   // exchange
		symbol,         // symbol
		price,          // price
		"price_update", // event_type
	)

	if err != nil {
		return fmt.Errorf("failed to insert price update: %w", err)
	}
	return nil
}

func (l *Logger) LogError(exchange, symbol, message string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := l.db.Exec(ctx, `
        INSERT INTO logs (updated_at, exchange, symbol, event_type, message)
        VALUES (now(),       $1,       $2,     'error',    $3)
        ON CONFLICT (exchange, symbol, event_type)
        DO UPDATE SET message    = EXCLUDED.message,
                      updated_at = EXCLUDED.updated_at`,
		exchange, symbol, message)
	return err
}
