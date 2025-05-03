package kucoin

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"arbitrage-bot/internal/exchange"

	"github.com/gorilla/websocket"
)

/*
------------------------------------------------------------------------
  КЛИЕНТ
------------------------------------------------------------------------
*/

type KuCoinClient struct{ conn *websocket.Conn }

func NewKuCoinClient() (*KuCoinClient, error) { return &KuCoinClient{}, nil }

func (c *KuCoinClient) StartPriceStream(out chan<- exchange.PriceUpdate) error {
	for {
		log.Println("[KuCoin] Connecting to WebSocket…")

		token, err := fetchToken()
		if err != nil {
			log.Printf("[KuCoin] token error: %v", err)
			time.Sleep(5 * time.Second)
			continue
		}

		connectID := fmt.Sprint(time.Now().UnixNano())
		u := fmt.Sprintf("%s?token=%s&connectId=%s",
			token.InstanceServers[0].Endpoint,
			token.Token,
			connectID,
		)

		conn, _, err := websocket.DefaultDialer.Dial(u, nil)
		if err != nil {
			log.Printf("[KuCoin] dial error: %v", err)
			time.Sleep(5 * time.Second)
			continue
		}
		c.conn = conn
		log.Println("[KuCoin] WebSocket connected!")

		sub := map[string]any{
			"id":             fmt.Sprint(time.Now().UnixNano()),
			"type":           "subscribe",
			"topic":          "/market/ticker:all",
			"privateChannel": false, // ОБЯЗАТЕЛЬНО!
			"response":       true,
		}
		if err := c.conn.WriteJSON(sub); err != nil {
			log.Printf("[KuCoin] subscribe error: %v", err)
			c.conn.Close()
			continue
		}

		go c.keepAlive()
		if err := c.listen(out); err != nil {
			log.Printf("[KuCoin] listen error: %v", err)
		}
		c.conn.Close()
		time.Sleep(5 * time.Second)
	}
}

/*
------------------------------------------------------------------------
  LISTENER
------------------------------------------------------------------------
*/

type envelope struct {
	Type  string          `json:"type"`
	Topic string          `json:"topic"`
	Data  json.RawMessage `json:"data"`
}

func (c *KuCoinClient) listen(out chan<- exchange.PriceUpdate) error {
	for {
		mt, msg, err := c.conn.ReadMessage()
		if err != nil {
			return err
		}

		// cжиманные сообщения раскодируем
		if mt == websocket.BinaryMessage {
			gz, _ := gzip.NewReader(bytes.NewReader(msg))
			msg, _ = io.ReadAll(gz)
			_ = gz.Close()
		}

		var env envelope
		if json.Unmarshal(msg, &env) != nil {
			continue // не JSON
		}

		switch {
		// bulk-снапшот сразу по всем тикерам
		case env.Topic == "/market/ticker:all":
			handleBulk(env.Data, out)

		// одиночные пуш-сообщения по конкретному тикеру
		case strings.HasPrefix(env.Topic, "/market/ticker:"):
			handleSingle(env.Topic, env.Data, out)
		}
	}
}

/*
------------------------------------------------------------------------
  ОБРАБОТКА BULK-и SINGLE-ТИКЕРОВ
------------------------------------------------------------------------
*/

// формат массива в bulk-снапшоте
// [symbol, symbolName, buy, sell, changeRate, changePrice, high, low, vol, volValue, last, …]
type kuBulkRow []string

func (r kuBulkRow) symbol() string { return r[0] }

func (r kuBulkRow) price() string {
	if len(r) > 10 {
		return r[10] // колонка last
	}
	if len(r) > 1 {
		return r[1] // fallback
	}
	return ""
}

func handleBulk(raw json.RawMessage, out chan<- exchange.PriceUpdate) {
	// формат variant ①: {"ticker":[…]}
	var wrap struct {
		Ticker []kuBulkRow `json:"ticker"`
	}
	if json.Unmarshal(raw, &wrap) == nil && len(wrap.Ticker) > 0 {
		for _, row := range wrap.Ticker {
			dispatch(row.symbol(), row.price(), out)
		}
		return
	}

	// формат variant ②: […array…]
	var rows []kuBulkRow
	if json.Unmarshal(raw, &rows) == nil {
		for _, row := range rows {
			dispatch(row.symbol(), row.price(), out)
		}
	}
}

func handleSingle(topic string, raw json.RawMessage, out chan<- exchange.PriceUpdate) {
	var t struct {
		Symbol string `json:"symbol"`
		Price  string `json:"price"`
		Last   string `json:"last"`
	}
	if json.Unmarshal(raw, &t) != nil {
		return
	}

	if t.Symbol == "" {
		t.Symbol = strings.TrimPrefix(topic, "/market/ticker:")
	}
	price := t.Price
	if price == "" {
		price = t.Last
	}

	dispatch(t.Symbol, price, out)
}

/*
------------------------------------------------------------------------
  DISPATCH
------------------------------------------------------------------------
*/

func dispatch(symbol, price string, out chan<- exchange.PriceUpdate) {
	p, _ := strconv.ParseFloat(price, 64)
	if p <= 0 {
		return
	}

	// DEBUG
	log.Printf("[KuCoin] raw → %-12s %s", symbol, price)

	out <- exchange.PriceUpdate{
		Exchange: "KuCoin",
		Symbol:   symbol,
		Price:    p,
	}
}

/*
------------------------------------------------------------------------
  ПРОЧЕЕ
------------------------------------------------------------------------
*/

func (c *KuCoinClient) keepAlive() {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()

	for range t.C {
		if c.conn == nil {
			return
		}
		_ = c.conn.WriteJSON(map[string]any{
			"id":   "ping",
			"type": "ping",
		})
	}
}

type instanceServer struct {
	Endpoint string `json:"endpoint"`
}

type kuToken struct {
	Token           string           `json:"token"`
	InstanceServers []instanceServer `json:"instanceServers"`
}

func fetchToken() (*kuToken, error) {
	resp, err := http.Post("https://api.kucoin.com/api/v1/bullet-public",
		"application/json", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var wrap struct {
		Data kuToken `json:"data"`
	}
	return &wrap.Data, json.NewDecoder(resp.Body).Decode(&wrap)
}
