// internal/exchange/mexc/manager.go
package mexc

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v4/pgxpool"

	"arbitrage-bot/internal/exchange"
	"arbitrage-bot/internal/symbolselector"
)

// Manager — динамически следит за списком символов и запускает/гасит клиентов.
type Manager struct {
	pool          *pgxpool.Pool
	out           chan<- exchange.PriceUpdate
	refreshPeriod time.Duration

	mu       sync.Mutex
	clients  map[string]cancelledClient // key = SYMBOL (BTCUSDT …)
	stopMain context.CancelFunc
}

type cancelledClient struct {
	cancel context.CancelFunc
}

// NewManager НЕ запускает циклы — только конструктор.
func NewManager(db *pgxpool.Pool, out chan<- exchange.PriceUpdate, refresh time.Duration) *Manager {
	return &Manager{
		pool:          db,
		out:           out,
		refreshPeriod: refresh,
		clients:       make(map[string]cancelledClient),
	}
}

// Start запускает бесконечный refresh‑loop.
func (m *Manager) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	m.stopMain = cancel

	go func() {
		// маленькая задержка перед первым прогоном —
		// даём бинансовым тикам записаться в БД
		time.Sleep(10 * time.Second)

		t := time.NewTicker(m.refreshPeriod)
		defer t.Stop()

		for {
			if err := m.refresh(); err != nil {
				log.Printf("[MEXC ] selector error: %v", err)
			}
			select {
			case <-t.C:
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Stop корректно гасит все запущенные клиенты.
func (m *Manager) Stop() {
	if m.stopMain != nil {
		m.stopMain()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for sym, cl := range m.clients {
		log.Printf("[MEXC ] stop %s", sym)
		cl.cancel()
	}
}

// -------------------------------------------------------------------------
// внутреннее
// -------------------------------------------------------------------------

func (m *Manager) refresh() error {
	newSyms, err := symbolselector.BuildMEXCSymbolList(m.pool)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	want := make(map[string]struct{}, len(newSyms))
	for _, s := range newSyms {
		want[s] = struct{}{}
	}

	// запустить недостающие
	for sym := range want {
		if _, ok := m.clients[sym]; ok {
			continue // уже работает
		}
		cli, _ := NewMexcClient([]string{sym}) // ошибок тут быть не должно
		ctx, cancel := context.WithCancel(context.Background())
		m.clients[sym] = cancelledClient{cancel: cancel}
		log.Printf("[MEXC ] start %s", sym)

		go func(c exchange.ExchangeClient, ctx context.Context) {
			// клиент сам автопереподключается внутри
			_ = c.StartPriceStream(m.out)
			<-ctx.Done()
		}(cli, ctx)
	}

	// остановить лишние
	for sym, cl := range m.clients {
		if _, keep := want[sym]; !keep {
			log.Printf("[MEXC ] symbol %s no longer passes filter — stop", sym)
			cl.cancel()
			delete(m.clients, sym)
		}
	}
	return nil
}
