// internal/exchange/mexc/client.go
package mexc

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"arbitrage-bot/internal/exchange"

	"github.com/gorilla/websocket"
)

/* -------------------------------------------------------------------------- */
/*  Константы                                                                  */
/* -------------------------------------------------------------------------- */

const (
	wsHost       = "wbs.mexc.com"
	wsPath       = "/ws"
	retryDelay   = 5 * time.Second
	pingInterval = 15 * time.Second
	readLimit    = 2 << 20 // 2 MiB
)

/* -------------------------------------------------------------------------- */
/*  Каналы                                                                     */
/* -------------------------------------------------------------------------- */

func chJSON(sym string) string { return "spot@public.deals.v3.api@" + sym }
func chPB(sym string) string   { return "spot@public.aggre.deals.v3.api.pb@100ms@" + sym }

/* -------------------------------------------------------------------------- */
/*  Клиент                                                                     */
/* -------------------------------------------------------------------------- */

type Client struct {
	conn    *websocket.Conn
	symbols []string
}

func NewMexcClient(symbols []string) (exchange.ExchangeClient, error) {
	if len(symbols) == 0 {
		return nil, fmt.Errorf("mexc: symbols list is empty")
	}
	for i, s := range symbols {
		symbols[i] = strings.ToUpper(s)
	}
	return &Client{symbols: symbols}, nil
}

func (c *Client) StartPriceStream(out chan<- exchange.PriceUpdate) error {
	for {
		if err := c.loop(out); err != nil {
			log.Printf("[MEXC ] stream error: %v (re‑connect in %s)", err, retryDelay)
			time.Sleep(retryDelay)
		}
	}
}

/* -------------------------------------------------------------------------- */
/*  loop = connect → subscribe → read                                          */
/* -------------------------------------------------------------------------- */

func (c *Client) loop(out chan<- exchange.PriceUpdate) error {
	conn, _, err := websocket.DefaultDialer.Dial((&url.URL{
		Scheme: "wss",
		Host:   wsHost,
		Path:   wsPath,
	}).String(), nil)
	if err != nil {
		return err
	}
	c.conn = conn
	c.conn.SetReadLimit(readLimit)
	log.Println("[MEXC ] WebSocket connected")

	/* ---------- подписка ---------- */
	var params []string
	for _, s := range c.symbols {
		params = append(params, chJSON(s), chPB(s))
	}
	if err := c.conn.WriteJSON(map[string]any{
		"id":     time.Now().Unix(),
		"method": "SUBSCRIPTION",
		"params": params,
	}); err != nil {
		return err
	}

	/* ---------- client‑ping ---------- */
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(pingInterval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				_ = c.conn.WriteJSON(map[string]any{"method": "PING"})
			}
		}
	}()

	/* ---------- чтение ---------- */
	for {
		mt, msg, err := c.conn.ReadMessage()
		if err != nil {
			close(done)
			return err
		}

		// Binary (gzip) → распаковываем
		if mt == websocket.BinaryMessage {
			if gzr, err := gzip.NewReader(bytes.NewReader(msg)); err == nil {
				msg, _ = io.ReadAll(gzr)
				_ = gzr.Close()
			}
		}

		// --- DEBUG (можно убрать) ---
		// log.Printf("[MEXC ] raw ← %s", trim(msg, 250))
		// ----------------------------

		/* ----- server ping ----- */
		var pp struct {
			Ping int64 `json:"ping"`
		}
		if json.Unmarshal(msg, &pp) == nil && pp.Ping != 0 {
			_ = c.conn.WriteJSON(map[string]any{"pong": pp.Ping})
			continue
		}

		/* ----- ACK на SUBSCRIPTION ----- */
		var ack struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if json.Unmarshal(msg, &ack) == nil && ack.Msg != "" {
			if ack.Code != 0 {
				log.Printf("[MEXC ] subscription ACK error: %s", ack.Msg)
			}
			continue
		}

		/* ----- основной пакет с сделками ----- */
		var env dealsEnvelope
		if json.Unmarshal(msg, &env) == nil && len(env.D.Deals) > 0 {
			c.emit(env.S, env.D.Deals, out)
		}
	}
}

/* -------------------------------------------------------------------------- */
/*  JSON‑модели                                                                */
/* -------------------------------------------------------------------------- */

type deal struct {
	Price  string `json:"p"`     // JSON‑канал
	Price2 string `json:"price"` // PB‑канал
}

func (d deal) price() float64 {
	p, _ := strconv.ParseFloat(firstNonEmpty(d.Price, d.Price2), 64)
	return p
}

type dealsEnvelope struct {
	S string `json:"s"` // символ
	D struct {
		Deals []deal `json:"deals"`
	} `json:"d"`
}

/* -------------------------------------------------------------------------- */
/*  helpers                                                                    */
/* -------------------------------------------------------------------------- */

func (c *Client) emit(sym string, deals []deal, out chan<- exchange.PriceUpdate) {
	price := deals[len(deals)-1].price()
	if price <= 0 {
		return
	}
	out <- exchange.PriceUpdate{
		Exchange: "MEXC",
		Symbol:   sym,
		Price:    price,
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func trim(b []byte, n int) string {
	if len(b) > n {
		return string(b[:n]) + "…"
	}
	return string(b)
}
