package gecko

import (
	"arbitrage-bot/internal/exchange"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"
)

// -----------------------------------------------------------------------------
// настройки
// -----------------------------------------------------------------------------

// GeckoClient клиент для GeckoTerminal API
type GeckoClient struct {
	httpClient  *http.Client
	targetPools []string // массив названий пулов для фильтрации
}

// NewGeckoClient создает новый клиент
func NewGeckoClient(targetPools []string) *GeckoClient {
	return &GeckoClient{
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		targetPools: targetPools,
	}
}

// Структуры для десериализации JSON ответа
type PoolsResponse struct {
	Data []PoolData `json:"data"`
}

type PoolData struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	Attributes PoolAttributes `json:"attributes"`
}

type PoolAttributes struct {
	BaseTokenPriceUSD     string                     `json:"base_token_price_usd"`
	Name                  string                     `json:"name"`
	PriceChangePercentage map[string]string          `json:"price_change_percentage"`
	Transactions          map[string]TransactionData `json:"transactions"`
	VolumeUSD             map[string]string          `json:"volume_usd"`
}

type TransactionData struct {
	Buys    int `json:"buys"`
	Sells   int `json:"sells"`
	Buyers  int `json:"buyers"`
	Sellers int `json:"sellers"`
}

// StartPriceStream запускает стрим цен с GeckoTerminal API
func (c *GeckoClient) StartPriceStream(out chan<- exchange.PriceUpdate) error {
	log.Println("[Gecko] Connecting to GeckoTerminal…")

	const baseURL = "https://api.geckoterminal.com/api/v2/networks/solana/dexes/raydium/pools?include=base_token&page="

	ticker := time.NewTicker(3000 * time.Millisecond) // 3 секунды
	defer ticker.Stop()

	currentPage := 1
	const maxPages = 10

	for {
		select {
		case <-ticker.C:
			apiURL := fmt.Sprintf("%s%d", baseURL, currentPage)

			if err := c.fetchAndSendPrices(apiURL, out); err != nil {
				fmt.Printf("Ошибка при получении данных со страницы %d: %v\n", currentPage, err)
			}

			// Переходим к следующей странице (циклически)
			currentPage++
			if currentPage > maxPages {
				currentPage = 1
			}
		}
	}
}

// fetchAndSendPrices получает данные с API и отправляет обновления цен
func (c *GeckoClient) fetchAndSendPrices(url string, out chan<- exchange.PriceUpdate) error {
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return fmt.Errorf("ошибка HTTP запроса: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP статус: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	var poolsResponse PoolsResponse
	if err := json.Unmarshal(body, &poolsResponse); err != nil {
		return fmt.Errorf("ошибка парсинга JSON: %w", err)
	}

	// Фильтруем и отправляем данные
	for _, pool := range poolsResponse.Data {
		if c.shouldIncludePool(pool.Attributes.Name) {
			price, err := strconv.ParseFloat(pool.Attributes.BaseTokenPriceUSD, 64)
			if err != nil {
				fmt.Printf("Ошибка парсинга цены для %s: %v\n", pool.Attributes.Name, err)
				continue
			}

			update := exchange.PriceUpdate{
				Exchange: "Gecko",
				Symbol:   pool.Attributes.Name,
				Price:    price,
			}

			select {
			case out <- update:
				fmt.Printf("Отправлено обновление: %s = $%.8f\n", update.Symbol, update.Price)
			default:
				fmt.Println("Канал заблокирован, пропускаем обновление")
			}
		}
	}

	return nil
}

// shouldIncludePool проверяет, нужно ли включать пул в результат
func (c *GeckoClient) shouldIncludePool(poolName string) bool {
	if len(c.targetPools) == 0 {
		return true // Если фильтр пустой, включаем все
	}

	for _, target := range c.targetPools {
		if poolName == target {
			return true
		}
	}
	return false
}
