package raydium

import (
	"context"
	"encoding/binary"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"arbitrage-bot/internal/exchange"

	"github.com/gagliardetto/solana-go"
	"github.com/gagliardetto/solana-go/rpc"
	"github.com/gagliardetto/solana-go/rpc/ws"
)

// -----------------------------------------------------------------------------
// настройки
// -----------------------------------------------------------------------------

const defaultPool = "6UeJ1XcYKeYhekxAo5rM82N9XrTGR4nCHkNcyBLeY9dN" // пример: RAY/USDC

var epsilon = 0.001 // 0.1 %
func init() {
	if s := os.Getenv("RAYDIUM_EPSILON"); s != "" {
		if f, _ := strconv.ParseFloat(s, 64); f > 0 {
			epsilon = f
		}
	}
}

// -----------------------------------------------------------------------------
// Client
// -----------------------------------------------------------------------------

type Client struct {
	poolAddr solana.PublicKey
	symbol   string

	httpURL string
	http    *rpc.Client
	ws      *ws.Client

	last atomic.Uint64 // math.Float64bits(price)
}

// pairs := map[symbol]poolPubkey (мы берём первую попавшуюся пару)
func NewRaydiumClient(pairs map[string]string, _ time.Duration) (*Client, error) {
	var symbol, pool string
	for k, v := range pairs {
		symbol, pool = k, v
		break
	}
	if pool == "" {
		symbol, pool = "RAY/USDC", defaultPool
	}

	pk, err := solana.PublicKeyFromBase58(pool)
	if err != nil {
		return nil, err
	}

	httpURL := os.Getenv("SOLANA_RPC_HTTP")
	if httpURL == "" {
		httpURL = "https://api.mainnet-beta.solana.com"
	}

	return &Client{
		poolAddr: pk,
		symbol:   symbol,
		httpURL:  httpURL,
		http:     rpc.New(httpURL),
	}, nil
}

// -----------------------------------------------------------------------------
// exchange.ExchangeClient
// -----------------------------------------------------------------------------

func (c *Client) StartPriceStream(out chan<- exchange.PriceUpdate) error {
	for {
		if err := c.streamOnce(out); err != nil {
			log.Printf("[Raydium] stream error: %v — reconnect in 5 s", err)
			time.Sleep(5 * time.Second)
		}
	}
}

func (c *Client) streamOnce(out chan<- exchange.PriceUpdate) error {
	ctx := context.Background()

	wsURL := strings.Replace(c.httpURL, "https://", "wss://", 1)
	wsClient, err := ws.Connect(ctx, wsURL)
	if err != nil {
		return err
	}
	defer wsClient.Close()
	c.ws = wsClient // (может потребоваться heath‑probe’у)

	sub, err := c.ws.AccountSubscribe(c.poolAddr, rpc.CommitmentFinalized)
	if err != nil {
		return err
	}
	defer sub.Unsubscribe()

	log.Printf("[Raydium] subscribed → %s (%s)", c.symbol, c.poolAddr)

	// снимок на старте
	if err := c.fetchSnapshot(ctx, out); err != nil {
		log.Printf("[Raydium] initial fetch error: %v", err)
	}

	for {
		ev, err := sub.Recv(ctx)
		if err != nil {
			return err
		}
		// ev.Value — УЖЕ структура (а не *struct)
		data := ev.Value.Data.GetBinary()
		c.handleAccount(data, out)
	}
}

// -----------------------------------------------------------------------------
// helpers
// -----------------------------------------------------------------------------

func (c *Client) fetchSnapshot(ctx context.Context, out chan<- exchange.PriceUpdate) error {
	ai, err := c.http.GetAccountInfo(ctx, c.poolAddr) // Commitment по‑умолчанию
	if err != nil {
		return err
	}
	if ai == nil || ai.Value == nil {
		return nil
	}
	data := ai.Value.Data.GetBinary()
	c.handleAccount(data, out)
	return nil
}

func (c *Client) handleAccount(data []byte, out chan<- exchange.PriceUpdate) {
	if len(data) < 24 {
		return
	}
	resA := binary.LittleEndian.Uint64(data[8:16])
	resB := binary.LittleEndian.Uint64(data[16:24])
	if resA == 0 || resB == 0 {
		return
	}
	price := float64(resB) / float64(resA)

	prev := math.Float64frombits(c.last.Load())
	if prev != 0 && math.Abs(price-prev)/prev < epsilon {
		return // изменение < ε
	}
	c.last.Store(math.Float64bits(price))

	out <- exchange.PriceUpdate{
		Exchange: "Raydium",
		Symbol:   c.symbol,
		Price:    price,
	}
}
