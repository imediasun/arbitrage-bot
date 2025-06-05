// cmd/bot/main.go
package main

import (
	"arbitrage-bot/internal/exchange/binance"
	"arbitrage-bot/internal/exchange/gecko"
	"arbitrage-bot/internal/exchange/kucoin"
	"arbitrage-bot/internal/exchange/mexc"
	"arbitrage-bot/internal/exchange/raydium"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"arbitrage-bot/internal/config"
	"arbitrage-bot/internal/database"
	"arbitrage-bot/internal/exchange"
	"arbitrage-bot/internal/simulator"
)

func main() {
	log.Println("Starting Arbitrage Bot Simulator…")

	// ------------------------------------------------------------
	// конфиг + БД
	// ------------------------------------------------------------
	cfg, err := config.LoadConfig(".env")
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	db, err := database.NewPostgres(cfg.PostgresDSN)
	if err != nil {
		log.Fatalf("failed to connect to Postgres: %v", err)
	}
	defer db.Close()

	logger := database.NewLogger(db.Conn)

	// ------------------------------------------------------------
	// канал цен и инициализация клиентов
	// ------------------------------------------------------------
	priceUpdates := make(chan exchange.PriceUpdate, 2_000)

	var clients []exchange.ExchangeClient
	var mexcMgr *mexc.Manager

	// ----- Binance -----
	if c, err := binance.NewBinanceClient(); err == nil {
		clients = append(clients, c)
	} else {
		log.Printf("failed to create Binance client: %v", err)
	}

	// ----- KuCoin ------
	if c, err := kucoin.NewKuCoinClient(); err == nil {
		clients = append(clients, c)
	} else {
		log.Printf("failed to create KuCoin client: %v", err)
	}

	// ----- MEXC (новый) ------------------------------------------------
	// ----- MEXC (отбор динамический) ----------------------------------
	// Менеджер сами создаёт/гасит клиентов, поэтому здесь клиентов в список
	// не добавляем — он будет писать в общий priceUpdates канал напрямую.
	mexcMgr = mexc.NewManager(db.Conn, priceUpdates, 20*time.Second)
	mexcMgr.Start()
	// -------------------------------------------------------------------

	// ----- Raydium -----
	rayPairs := map[string]string{
		"RAY/USDC": "6UeJ5wVNgaH1dx3z1UrX2dHkJUEyUsxfYZQ9sJvvHhRD",
		"SOL/USDC": "8HoQnePLqPj4M7PUDzfw8e3YMdY8Z6h5mWhtkzcBxiEi",
	}
	if c, err := raydium.NewRaydiumClient(rayPairs, 2*time.Second); err == nil {
		clients = append(clients, c)
	} else {
		log.Printf("failed to create Raydium client: %v", err)
	}

	// ----- Gecko -----
	geckoPairs := []string{
		// "SCF / SOL",
		// "NIRA / SOL",
	}
	clients = append(clients, gecko.NewGeckoClient(geckoPairs))

	// ------------------------------------------------------------
	// симулятор
	// ------------------------------------------------------------
	sim := simulator.NewSimulator()

	// ------------------------------------------------------------
	// запускаем клиентов (каждый сам восстанавливает соединение)
	// ------------------------------------------------------------
	var wg sync.WaitGroup
	for _, cl := range clients {
		wg.Add(1)
		go func(c exchange.ExchangeClient) {
			defer wg.Done()
			_ = c.StartPriceStream(priceUpdates)
		}(cl)
	}

	// ------------------------------------------------------------
	// обработка ценовых апдейтов
	// ------------------------------------------------------------
	total := 0
	exchCnt := make(map[string]int)

	go func() {
		for up := range priceUpdates {
			if err := logger.LogPriceUpdate(up.Exchange, up.Symbol, up.Price); err != nil {
				log.Printf("[Logger] %v", err)
			}

			sim.UpdatePrice(up)

			total++
			exchCnt[up.Exchange]++
		}
	}()

	// ------------------------------------------------------------
	// арбитраж‑логика
	// ------------------------------------------------------------
	go func() {
		for {
			sim.CheckArbitrage()
		}
	}()

	// ------------------------------------------------------------
	// мониторинговый вывод
	// ------------------------------------------------------------
	go func() {
		tk := time.NewTicker(5 * time.Second)
		defer tk.Stop()

		for range tk.C {
			log.Printf("[Monitor] Total:%d | Binance:%d | KuCoin:%d | MEXC:%d | Raydium:%d | Gecko:%d",
				total,
				exchCnt["Binance"],
				exchCnt["KuCoin"],
				exchCnt["MEXC"],
				exchCnt["Raydium"],
				exchCnt["Gecko"],
			)
		}
	}()

	// ------------------------------------------------------------
	// graceful shutdown
	// ------------------------------------------------------------
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("Stopping Arbitrage Bot…")
	close(priceUpdates)
	// if mexcMgr != nil {
	//     mexcMgr.Stop()
	// }
	wg.Wait()
}
