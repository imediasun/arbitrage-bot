package symbolselector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v4/pgxpool"
)

const (
	volumeUSDMin    = 1_000_000
	orderbookUSDMin = 1_000
	spreadPct       = 0.035
	depthLimit      = 100

	tickerURLFmt = "https://api.mexc.com/api/v3/ticker/24hr?symbol=%s"
	depthURLFmt  = "https://api.mexc.com/api/v3/depth?symbol=%s&limit=%d"

	httpTimeout  = 6 * time.Second
	volWorkers   = 12
	depthWorkers = 12
)

var httpClient = &http.Client{Timeout: httpTimeout}

// -----------------------------------------------------------------------------
// Public entry
// -----------------------------------------------------------------------------
func BuildMEXCSymbolList(pool *pgxpool.Pool) ([]string, error) {
	/* 1. Символы, по которым Binance уже писал цены ------------------------ */
	rows, err := pool.Query(context.Background(),
		`SELECT DISTINCT symbol FROM logs WHERE exchange = 'Binance'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var binanceSyms []string
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			binanceSyms = append(binanceSyms, s)
		}
	}

	if len(binanceSyms) == 0 {
		return nil, nil
	}

	/* 2. Параллельно фильтруем по объёму ----------------------------------- */
	type volOK struct{ sym string }

	in := make(chan string, len(binanceSyms))
	out := make(chan volOK, len(binanceSyms))

	wg := sync.WaitGroup{}
	for i := 0; i < volWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sym := range in {
				if volumeOK(sym) {
					out <- volOK{sym}
				}
			}
		}()
	}
	for _, s := range binanceSyms {
		in <- s
	}
	close(in)
	wg.Wait()
	close(out)

	var afterVolume []string
	for v := range out {
		afterVolume = append(afterVolume, v.sym)
	}

	/* 3. Параллельно фильтруем по стакану ---------------------------------- */
	in2 := make(chan string, len(afterVolume))
	out2 := make(chan string, len(afterVolume))

	wg = sync.WaitGroup{}
	for i := 0; i < depthWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sym := range in2 {
				if depthOK(sym) {
					out2 <- sym
				}
			}
		}()
	}
	for _, s := range afterVolume {
		in2 <- s
	}
	close(in2)
	wg.Wait()
	close(out2)

	var result []string
	for s := range out2 {
		result = append(result, s)
	}
	return result, nil
}

// -----------------------------------------------------------------------------
// Internal helpers
// -----------------------------------------------------------------------------
func volumeOK(symbol string) bool {
	url := fmt.Sprintf(tickerURLFmt, symbol)
	resp, err := httpClient.Get(url)
	if err != nil || resp.StatusCode != http.StatusOK {
		return false
	}
	defer resp.Body.Close()

	var obj struct {
		QuoteVolume string `json:"quoteVolume"`
	}
	if json.NewDecoder(resp.Body).Decode(&obj) != nil {
		return false
	}
	v, _ := strconv.ParseFloat(obj.QuoteVolume, 64)
	return v >= volumeUSDMin
}

func depthOK(symbol string) bool {
	url := fmt.Sprintf(depthURLFmt, symbol, depthLimit)
	resp, err := httpClient.Get(url)
	if err != nil || resp.StatusCode != http.StatusOK {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var ob struct {
		Bids [][]string `json:"bids"`
		Asks [][]string `json:"asks"`
	}
	if json.Unmarshal(body, &ob) != nil || len(ob.Bids) == 0 || len(ob.Asks) == 0 {
		return false
	}

	bestBid, _ := strconv.ParseFloat(ob.Bids[0][0], 64)
	bestAsk, _ := strconv.ParseFloat(ob.Asks[0][0], 64)
	mid := (bestBid + bestAsk) / 2
	lo, hi := mid*(1-spreadPct), mid*(1+spreadPct)

	acc := func(side [][]string) (usd float64) {
		for _, l := range side {
			p, _ := strconv.ParseFloat(l[0], 64)
			if p < lo || p > hi {
				continue
			}
			q, _ := strconv.ParseFloat(l[1], 64)
			usd += p * q
		}
		return
	}
	return acc(ob.Bids)+acc(ob.Asks) >= orderbookUSDMin
}
