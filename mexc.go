package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// PriceData структура для хранения данных о цене
type PriceData struct {
	ContractID    int     `json:"contractId"`
	Symbol        string  `json:"symbol"`
	LastPrice     float64 `json:"lastPrice"`
	Bid1          float64 `json:"bid1"`
	Ask1          float64 `json:"ask1"`
	Volume24      int     `json:"volume24"`
	Amount24      float64 `json:"amount24"`
	HoldVol       int     `json:"holdVol"`
	Lower24Price  float64 `json:"lower24Price"`
	High24Price   float64 `json:"high24Price"`
	RiseFallRate  float64 `json:"riseFallRate"`
	RiseFallValue float64 `json:"riseFallValue"`
	IndexPrice    float64 `json:"indexPrice"`
	FairPrice     float64 `json:"fairPrice"`
	FundingRate   float64 `json:"fundingRate"`
	MaxBidPrice   float64 `json:"maxBidPrice"`
	MinAskPrice   float64 `json:"minAskPrice"`
	Timestamp     int64   `json:"timestamp"`
	RiseFallRates struct {
		Zone string  `json:"zone"`
		R    float64 `json:"r"`
		V    float64 `json:"v"`
		R7   float64 `json:"r7"`
		R30  float64 `json:"r30"`
		R90  float64 `json:"r90"`
		R180 float64 `json:"r180"`
		R365 float64 `json:"r365"`
	} `json:"riseFallRates"`
	RiseFallRatesOfTimezone []float64 `json:"riseFallRatesOfTimezone"`
}

type PricesDataResponse struct {
	Success bool `json:"success"`
	Code    int  `json:"code"`
	Data    []PriceData
}

type PriceDataResponse struct {
	Success bool `json:"success"`
	Code    int  `json:"code"`
	Data    PriceData
}

// OrderBookEntry структура для записи в стакане
type OrderBookEntry struct {
	Price  float64 `json:"price"`
	Volume float64 `json:"vol"`
}

// OrderBook структура для стакана
type OrderBook struct {
	Asks []OrderBookEntry `json:"asks"`
	Bids []OrderBookEntry `json:"bids"`
}

// LiquidityInfo информация о ликвидности
type LiquidityInfo struct {
	BidSize   float64
	AskSize   float64
	BidPrice  float64
	AskPrice  float64
	Volume24h float64
	BidsSum   float64 // Сумма bid ордеров в диапазоне +-5%
	AsksSum   float64 // Сумма ask ордеров в диапазоне +-5%
	TotalSum  float64 // Общая сумма
}

// MEXCClient клиент для работы с API MEXC
type MEXCClient struct {
	baseURL     string
	contractURL string
	client      *http.Client
}

// NewMEXCClient создает новый клиент
func NewMEXCClient() *MEXCClient {
	return &MEXCClient{
		baseURL:     "https://api.mexc.com",
		contractURL: "https://contract.mexc.com",
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GetAllPrices получает все цены
func (c *MEXCClient) GetAllPrices() ([]PriceData, error) {
	url := c.contractURL + "/api/v1/contract/ticker"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания запроса: %w", err)
	}

	// Добавляем заголовки как в браузере
	req.Header.Set("X-MEXC-APIKEY", os.Getenv("MEXC_API_KEY"))
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ошибка при выполнении запроса: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API вернул код: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	var prices PricesDataResponse
	if err := json.Unmarshal(body, &prices); err != nil {
		return nil, fmt.Errorf("ошибка парсинга JSON: %w", err)
	}

	return prices.Data, nil
}

// GetOrderBook получает стакан для конкретного символа
func (c *MEXCClient) GetOrderBook(symbol string, limit int) (*OrderBook, error) {
	// Используем правильный URL для получения стакана
	url := fmt.Sprintf("%s/api/v1/contract/depth/%s", c.contractURL, symbol)
	if limit > 0 {
		url += fmt.Sprintf("?limit=%d", limit)
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания запроса: %w", err)
	}

	// API не требует ключ для публичных данных
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ошибка при выполнении запроса: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API вернул код: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	// Вариант 2: Обернутый ответ (как в других эндпоинтах)
	var rawResponse struct {
		Success bool `json:"success"`
		Code    int  `json:"code"`
		Data    struct {
			Asks      [][]interface{} `json:"asks"` // float64, int, int
			Bids      [][]interface{} `json:"bids"` // float64, int, int
			Version   int64           `json:"version"`
			Timestamp int64           `json:"timestamp"`
		} `json:"data"`
	}

	orderBook := &OrderBook{}

	err = json.Unmarshal(body, &rawResponse)
	if err == nil && rawResponse.Success {
		orderBook.Asks = make([]OrderBookEntry, 0, len(rawResponse.Data.Asks))
		orderBook.Bids = make([]OrderBookEntry, 0, len(rawResponse.Data.Bids))

		for _, ask := range rawResponse.Data.Asks {
			if len(ask) >= 2 {
				price := parseFloat(ask[0])
				volume := parseFloat(ask[1])
				if price > 0 && volume > 0 {
					orderBook.Asks = append(orderBook.Asks, OrderBookEntry{
						Price:  price,
						Volume: volume,
					})
				}
			}
		}

		for _, bid := range rawResponse.Data.Bids {
			if len(bid) >= 2 {
				price := parseFloat(bid[0])
				volume := parseFloat(bid[1])
				if price > 0 && volume > 0 {
					orderBook.Bids = append(orderBook.Bids, OrderBookEntry{
						Price:  price,
						Volume: volume,
					})
				}
			}
		}
	} else {
		return nil, fmt.Errorf("не удалось парсить ответ: err=%v", err)
	}

	return orderBook, nil
}

// CalculateLiquidity рассчитывает ликвидность в диапазоне ±5% от текущей цены
func (c *MEXCClient) CalculateLiquidity(symbol string, currentPrice float64) (*LiquidityInfo, error) {
	orderBook, err := c.GetOrderBook(symbol, 0) // 0 означает получить все доступные уровни
	if err != nil {
		return nil, fmt.Errorf("ошибка получения стакана: %w", err)
	}

	// fmt.Printf("DEBUG: Получен стакан для %s:\n", symbol)
	// fmt.Printf("Текущая цена: %.6f\n", currentPrice)
	// fmt.Printf("Asks: %d уровней\n", len(orderBook.Asks))
	// fmt.Printf("Bids: %d уровней\n", len(orderBook.Bids))

	// if len(orderBook.Asks) > 0 {
	//     fmt.Printf("  Первый Ask: цена=%.6f, объем=%.6f\n", orderBook.Asks[0].Price, orderBook.Asks[0].Volume)
	// }
	// if len(orderBook.Bids) > 0 {
	//     fmt.Printf("  Первый Bid: цена=%.6f, объем=%.6f\n", orderBook.Bids[0].Price, orderBook.Bids[0].Volume)
	// }

	// Вычисляем диапазон ±5%
	lowerBound := currentPrice * 0.95 // -5%
	upperBound := currentPrice * 1.05 // +5%

	// fmt.Printf("Диапазон: %.6f - %.6f\n", lowerBound, upperBound)

	info := &LiquidityInfo{}

	// Суммируем bid ордера в диапазоне (цены меньше текущей, но больше lowerBound)
	bidCount := 0
	for _, bid := range orderBook.Bids {
		if bid.Price >= lowerBound && bid.Price <= currentPrice {
			info.BidsSum += bid.Price * bid.Volume // Сумма в USD
			bidCount++
			// fmt.Printf("    Bid включен: цена=%.6f, объем=%.6f, сумма=%.2f\n", bid.Price, bid.Volume, bid.Price*bid.Volume)
		}
	}

	// Суммируем ask ордера в диапазоне (цены больше текущей, но меньше upperBound)
	askCount := 0
	for _, ask := range orderBook.Asks {
		if ask.Price >= currentPrice && ask.Price <= upperBound {
			info.AsksSum += ask.Price * ask.Volume // Сумма в USD
			askCount++
			// fmt.Printf("    Ask включен: цена=%.6f, объем=%.6f, сумма=%.2f\n", ask.Price, ask.Volume, ask.Price*ask.Volume)
		}
	}

	info.TotalSum = info.BidsSum + info.AsksSum

	// fmt.Printf("  Итого: Bids=%d ордеров на $%.2f, Asks=%d ордеров на $%.2f, Всего=$%.2f\n", bidCount, info.BidsSum, askCount, info.AsksSum, info.TotalSum)

	return info, nil
}

// CheckLiquidityRequirement проверяет требование по ликвидности
func (c *MEXCClient) CheckLiquidityRequirement(symbol string, currentPrice float64, minLiquidity float64) (bool, *LiquidityInfo, error) {
	liquidity, err := c.CalculateLiquidity(symbol, currentPrice)
	if err != nil {
		return false, nil, err
	}

	return liquidity.TotalSum >= minLiquidity, liquidity, nil
}
