package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type CoinGeckoSearchResponse struct {
	Coins []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Symbol string `json:"symbol"`
	} `json:"coins"`
}

type CoinGeckoPrice struct {
	USD float64 `json:"usd"`
}

type CoinGeckoPriceResponse map[string]CoinGeckoPrice

type CoinGeckoClient struct {
	client  *http.Client
	baseURL string
}

func NewCoinGeckoClient() *CoinGeckoClient {
	return &CoinGeckoClient{
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		baseURL: "https://api.coingecko.com/api/v3",
	}
}

// SearchCoin ищет монету по символу
func (c *CoinGeckoClient) SearchCoin(symbol string) (string, error) {
	// Убираем USDT из символа если есть
	cleanSymbol := strings.TrimSuffix(symbol, "USDT")

	url := fmt.Sprintf("%s/search?query=%s", c.baseURL, cleanSymbol)

	resp, err := c.client.Get(url)
	if err != nil {
		return "", fmt.Errorf("ошибка поиска: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API вернул код: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	var searchResult CoinGeckoSearchResponse
	if err := json.Unmarshal(body, &searchResult); err != nil {
		return "", fmt.Errorf("ошибка парсинга JSON: %w", err)
	}

	// Ищем точное совпадение по символу
	for _, coin := range searchResult.Coins {
		if strings.EqualFold(coin.Symbol, cleanSymbol) {
			return coin.ID, nil
		}
	}

	// Если точного совпадения нет, возвращаем первый результат
	if len(searchResult.Coins) > 0 {
		return searchResult.Coins[0].ID, nil
	}

	return "", fmt.Errorf("монета %s не найдена", symbol)
}

// GetPriceByID получает цену монеты по CoinGecko ID
func (c *CoinGeckoClient) GetPriceByID(coinID string) (float64, error) {
	url := fmt.Sprintf("%s/simple/price?ids=%s&vs_currencies=usd", c.baseURL, coinID)

	resp, err := c.client.Get(url)
	if err != nil {
		return 0, fmt.Errorf("ошибка получения цены: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("API вернул код: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	var priceResponse CoinGeckoPriceResponse
	if err := json.Unmarshal(body, &priceResponse); err != nil {
		return 0, fmt.Errorf("ошибка парсинга JSON: %w", err)
	}

	if price, exists := priceResponse[coinID]; exists {
		return price.USD, nil
	}

	return 0, fmt.Errorf("цена для %s не найдена", coinID)
}

func (c *CoinGeckoClient) GetSolanaPricesDirectly() (map[string]float64, error) {
	// Используем эндпоинт markets с категорией Solana
	url := fmt.Sprintf("%s/coins/markets?vs_currency=usd&category=solana-ecosystem&order=market_cap_desc&per_page=1000&page=1&sparkline=false",
		c.baseURL)

	resp, err := c.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения цен Solana: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API вернул код: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	var markets []struct {
		ID           string  `json:"id"`
		CurrentPrice float64 `json:"current_price"`
	}

	if err := json.Unmarshal(body, &markets); err != nil {
		return nil, fmt.Errorf("ошибка парсинга JSON: %w", err)
	}

	result := make(map[string]float64)
	for _, market := range markets {
		result[market.ID] = market.CurrentPrice
	}

	return result, nil
}
