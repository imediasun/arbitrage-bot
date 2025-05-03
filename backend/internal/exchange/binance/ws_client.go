package binance

import (
	"encoding/json"
	"log"
	"net/url"
	"strconv"
	"time"

	"arbitrage-bot/internal/exchange"

	"github.com/gorilla/websocket"
)

// ---------- client ----------

type BinanceClient struct{ conn *websocket.Conn }

func NewBinanceClient() (*BinanceClient, error) { return &BinanceClient{}, nil }

func (c *BinanceClient) StartPriceStream(out chan<- exchange.PriceUpdate) error {
	for {
		log.Println("[Binance] Connecting to WebSocket…")

		u := url.URL{Scheme: "wss", Host: "stream.binance.com:9443", Path: "/ws"}
		conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
		if err != nil {
			log.Printf("[Binance] dial error: %v", err)
			time.Sleep(5 * time.Second)
			continue
		}
		c.conn = conn
		log.Println("[Binance] WebSocket connected!")

		// подписываемся на поток всех тикеров
		sub := map[string]any{
			"method": "SUBSCRIBE",
			"params": []string{"!ticker@arr"},
			"id":     1,
		}
		if err := c.conn.WriteJSON(sub); err != nil {
			log.Printf("[Binance] subscribe error: %v", err)
			c.conn.Close()
			continue
		}

		if err := c.listen(out); err != nil {
			log.Printf("[Binance] listen error: %v", err)
		}
		c.conn.Close()
		time.Sleep(5 * time.Second)
	}
}

// ---------- listener ----------

type ticker struct {
	Symbol    string `json:"s"`
	LastPrice string `json:"c"` // строка → цена
	CloseTsMS int64  `json:"C"` // статистический timestamp (не нужен)
}

func (c *BinanceClient) listen(out chan<- exchange.PriceUpdate) error {
	for {
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			return err
		}

		// вариант А: {"stream":"!ticker@arr","data":[ … ]}
		var wrap struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(msg, &wrap); err == nil && wrap.Data != nil {
			msg = wrap.Data
		}

		// вариант Б: сразу массив объектов
		var arr []ticker
		if err := json.Unmarshal(msg, &arr); err != nil {
			continue // ping/pong или непонятный пакет
		}

		for _, t := range arr {
			p, err := strconv.ParseFloat(t.LastPrice, 64)
			if err != nil || p <= 0 {
				continue
			}
			out <- exchange.PriceUpdate{
				Exchange: "Binance",
				Symbol:   t.Symbol,
				Price:    p,
			}
		}
	}
}
