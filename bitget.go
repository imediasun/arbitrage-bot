package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// BitgetPriceData структура для данных о цене Bitget
type BitgetPriceData struct {
	Symbol             string `json:"symbol,omitempty"`
	Last               string `json:"last,omitempty"`
	BestAsk            string `json:"bestAsk,omitempty"`
	BestBid            string `json:"bestBid,omitempty"`
	BidSz              string `json:"bidSz,omitempty"`
	AskSz              string `json:"askSz,omitempty"`
	High24H            string `json:"high24h,omitempty"`
	Low24H             string `json:"low24h,omitempty"`
	Timestamp          string `json:"timestamp,omitempty"`
	PriceChangePercent string `json:"priceChangePercent,omitempty"`
	BaseVolume         string `json:"baseVolume,omitempty"`
	QuoteVolume        string `json:"quoteVolume,omitempty"`
	UsdtVolume         string `json:"usdtVolume,omitempty"`
	OpenUtc            string `json:"openUtc,omitempty"`
	ChgUtc             string `json:"chgUtc,omitempty"`
	IndexPrice         string `json:"indexPrice,omitempty"`
	FundingRate        string `json:"fundingRate,omitempty"`
	HoldingAmount      string `json:"holdingAmount,omitempty"`
	DeliveryStartTime  any    `json:"deliveryStartTime,omitempty"`
	DeliveryTime       any    `json:"deliveryTime,omitempty"`
	DeliveryStatus     string `json:"deliveryStatus,omitempty"`
}

type BitgetPriceResponse struct {
	Code        string            `json:"code"`
	Msg         string            `json:"msg"`
	RequestTime int64             `json:"requestTime"`
	Data        []BitgetPriceData `json:"data"`
}

type BitgetClient struct {
	baseURL string
	client  *http.Client
}

func NewBitgetClient() *BitgetClient {
	return &BitgetClient{
		baseURL: "https://api.bitget.com",
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GetAllPrices получает все цены фьючерсов USDT
func (c *BitgetClient) GetAllPrices() ([]BitgetPriceData, error) {
	url := c.baseURL + "/api/mix/v1/market/tickers?productType=umcbl"

	resp, err := c.client.Get(url)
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

	var prices BitgetPriceResponse
	// log.Println(string(body))
	// os.Exit(1)
	if err := json.Unmarshal(body, &prices); err != nil {
		return nil, fmt.Errorf("ошибка парсинга JSON: %w", err)
	}

	if prices.Code != "00000" {
		return nil, fmt.Errorf("API вернул ошибку: %s", prices.Msg)
	}

	return prices.Data, nil
}

// CheckLiquidityFromPriceData проверяет ликвидность на основе данных из BitgetPriceData
func CheckLiquidityFromPriceData(priceData BitgetPriceData, minLiquidity float64) (bool, *LiquidityInfo, error) {
	bidSize, err := strconv.ParseFloat(priceData.BidSz, 64)
	if err != nil {
		return false, nil, fmt.Errorf("failed to parse bid size: %v", err)
	}

	askSize, err := strconv.ParseFloat(priceData.AskSz, 64)
	if err != nil {
		return false, nil, fmt.Errorf("failed to parse ask size: %v", err)
	}

	bestBid, err := strconv.ParseFloat(priceData.BestBid, 64)
	if err != nil {
		return false, nil, fmt.Errorf("failed to parse best bid: %v", err)
	}

	bestAsk, err := strconv.ParseFloat(priceData.BestAsk, 64)
	if err != nil {
		return false, nil, fmt.Errorf("failed to parse best ask: %v", err)
	}

	// Объемы торгов
	usdtVolume, err := strconv.ParseFloat(priceData.UsdtVolume, 64)
	if err != nil {
		usdtVolume = 0 // Если не удалось распарсить, используем 0
	}

	// Общая ликвидность
	bidLiquidityUSDT := bidSize * bestBid
	askLiquidityUSDT := askSize * bestAsk
	totalLiquidity := bidLiquidityUSDT + askLiquidityUSDT

	liquidityInfo := &LiquidityInfo{
		BidSize:   bidSize,
		AskSize:   askSize,
		BidPrice:  bestBid,
		AskPrice:  bestAsk,
		TotalSum:  totalLiquidity,
		Volume24h: usdtVolume,
	}

	return totalLiquidity >= minLiquidity, liquidityInfo, nil
}
