package main

import (
	"fmt"
	"github.com/go-json-experiment/json/v1"
	"github.com/joho/godotenv"
	"io"
	"log"
	"math"
	"os"
	"strconv"
	"time"
)

func parseFloat(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case string:
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return f
		}
	case int:
		return float64(val)
	case int64:
		return float64(val)
	}
	return 0
}

type CoinDefinition struct {
	Name   string `json:"name"`
	Symbol struct {
		Mexc   string `json:"mexc"`
		Bitget string `json:"bitget"`
		Solana string `json:"solana"`
	} `json:"symbol"`
}

type ExchangeResult struct {
	Price         float64
	HasLiquidity  bool
	LiquidityInfo *LiquidityInfo
	Error         error
}

type PriceComparison struct {
	CoinName     string
	SolanaSymbol string
	SolanaPrice  float64

	// Результаты для MEXC
	MexcSymbol string
	MexcResult *ExchangeResult

	// Результаты для Bitget
	BitgetSymbol string
	BitgetResult *ExchangeResult

	// Флаги прохождения фильтров
	MexcPassed   bool
	BitgetPassed bool
}

const (
	MinPriceDelta = 0.2     // Минимальная разница в процентах для первого фильтра
	MinLiquidity  = 10000.0 // Минимальная ликвидность в USD для второго фильтра
)

func main() {
	godotenv.Read(".env")

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	jsonFile, err := os.Open("result.json")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer jsonFile.Close()

	byteValue, _ := io.ReadAll(jsonFile)

	var coins []CoinDefinition
	json.Unmarshal([]byte(byteValue), &coins)

	fmt.Printf("Найдено %d USDT пар для мониторинга\n", len(coins))

	// Читаем с тикеров
	i := 0
	for range ticker.C {
		start := time.Now()

		// Получаем цены с Solana (дня на это базовая биржа)
		geckoClient := NewCoinGeckoClient()
		solanaPrices, err := geckoClient.GetSolanaPricesDirectly()
		if err != nil {
			log.Printf("Ошибка получения цен Solana: %v", err)
			continue
		}

		// Получаем цены с MEXC
		mexcClient := NewMEXCClient()
		mexcPrices, err := mexcClient.GetAllPrices()
		if err != nil {
			log.Printf("Ошибка получения цен MEXC: %v", err)
			mexcPrices = []PriceData{}
		}

		// Получаем цены с Bitget
		bitgetClient := NewBitgetClient()
		bitgetPrices, err := bitgetClient.GetAllPrices()
		if err != nil {
			log.Printf("Ошибка получения цен Bitget: %v", err)
			bitgetPrices = []BitgetPriceData{}
		}

		// Сравнение цен и поиск возможностей
		comparisons := comparePricesMultiExchange(coins, solanaPrices, mexcPrices, bitgetPrices, mexcClient, bitgetClient)

		// Фильтруем по критериям и отправляем уведомления
		processComparisons(comparisons)

		i++
		duration := time.Since(start)
		fmt.Printf("Итерация %d выполнялась: %v. Проверено пар: %d\n", i, duration, len(comparisons))
	}
}

// comparePricesMultiExchange сравнивает цены между Solana и двумя биржами
func comparePricesMultiExchange(coins []CoinDefinition, solanaPrices map[string]float64,
	mexcPrices []PriceData, bitgetPrices []BitgetPriceData,
	mexcClient *MEXCClient, bitgetClient *BitgetClient) []PriceComparison {

	var comparisons []PriceComparison

	mexcPriceMap := make(map[string]float64)
	for _, priceData := range mexcPrices {
		mexcPriceMap[priceData.Symbol] = priceData.LastPrice
	}

	bitgetPriceMap := make(map[string]BitgetPriceData)
	for _, priceData := range bitgetPrices {
		bitgetPriceMap[priceData.Symbol] = priceData
	}

	for _, coin := range coins {
		solanaSymbol := coin.Symbol.Solana
		mexcSymbol := coin.Symbol.Mexc
		bitgetSymbol := coin.Symbol.Bitget

		// Наличие цены в Solana
		solanaPrice, solanaExists := solanaPrices[solanaSymbol]
		if !solanaExists {
			continue
		}

		comparison := PriceComparison{
			CoinName:     coin.Name,
			SolanaSymbol: solanaSymbol,
			SolanaPrice:  solanaPrice,
			MexcSymbol:   mexcSymbol,
			BitgetSymbol: bitgetSymbol,
		}

		// Проверяем MEXC
		if mexcPrice, mexcExists := mexcPriceMap[mexcSymbol]; mexcExists {
			mexcResult := &ExchangeResult{Price: mexcPrice}

			delta := mexcPrice - solanaPrice
			deltaPercent := 0.0
			if solanaPrice != 0 {
				deltaPercent = (delta / solanaPrice) * 100
			}

			if math.Abs(deltaPercent) >= MinPriceDelta {
				hasLiquidity, liquidityInfo, err := mexcClient.CheckLiquidityRequirement(mexcSymbol, mexcPrice, MinLiquidity)
				if err != nil {
					mexcResult.Error = err
				} else {
					mexcResult.HasLiquidity = hasLiquidity
					mexcResult.LiquidityInfo = liquidityInfo
					comparison.MexcPassed = hasLiquidity
				}
				time.Sleep(100 * time.Millisecond)
			}

			comparison.MexcResult = mexcResult
		}

		// Проверяем Bitget
		if bitgetPriceData, bitgetExists := bitgetPriceMap[bitgetSymbol]; bitgetExists {
			bitgetPrice, err := strconv.ParseFloat(bitgetPriceData.IndexPrice, 64)
			if err != nil {
				continue
			}

			bitgetResult := &ExchangeResult{Price: bitgetPrice}

			delta := bitgetPrice - solanaPrice
			deltaPercent := 0.0
			if solanaPrice != 0 {
				deltaPercent = (delta / solanaPrice) * 100
			}

			if math.Abs(deltaPercent) >= MinPriceDelta {
				hasLiquidity, liquidityInfo, err := CheckLiquidityFromPriceData(bitgetPriceData, MinLiquidity)
				if err != nil {
					bitgetResult.Error = err
				} else {
					bitgetResult.HasLiquidity = hasLiquidity
					bitgetResult.LiquidityInfo = liquidityInfo
					comparison.BitgetPassed = hasLiquidity
				}
			}

			comparison.BitgetResult = bitgetResult
		}

		comparisons = append(comparisons, comparison)
	}

	return comparisons
}

// processComparisons обрабатываем сравнения и отправляем уведомления
func processComparisons(comparisons []PriceComparison) {
	hasOpportunities := false

	for _, comp := range comparisons {
		// Проверяем, прошла ли хотя бы одна биржа оба фильтра
		if comp.MexcPassed || comp.BitgetPassed {
			if !hasOpportunities {
				fmt.Printf("\n=== НАЙДЕНЫ ВОЗМОЖНОСТИ ===\n")
				hasOpportunities = true
			}

			fmt.Printf("Монета: %s\n", comp.CoinName)
			fmt.Printf("  Solana (%s): $%.6f\n", comp.SolanaSymbol, comp.SolanaPrice)

			var messageLines []string
			messageLines = append(messageLines, "🚀 АРБИТРАЖ НАЙДЕН!")
			messageLines = append(messageLines, "")
			messageLines = append(messageLines, fmt.Sprintf("💎 Монета: %s", comp.CoinName))
			messageLines = append(messageLines, fmt.Sprintf("🟣 Solana (%s): $%.6f", comp.SolanaSymbol, comp.SolanaPrice))
			messageLines = append(messageLines, "")

			// Показываем результаты MEXC если прошли фильтры
			if comp.MexcPassed && comp.MexcResult != nil {
				delta := comp.MexcResult.Price - comp.SolanaPrice
				deltaPercent := (delta / comp.SolanaPrice) * 100

				fmt.Printf("  MEXC (%s): $%.6f\n", comp.MexcSymbol, comp.MexcResult.Price)
				fmt.Printf("    https://www.mexc.com/exchange/%s\n", comp.MexcSymbol)
				fmt.Printf("    Дельта: $%.6f (%.2f%%)\n", delta, deltaPercent)

				if comp.MexcResult.LiquidityInfo != nil {
					fmt.Printf("    Ликвидность MEXC: $%.2f\n", comp.MexcResult.LiquidityInfo.TotalSum)
				}

				messageLines = append(messageLines, "🔴 MEXC:")
				messageLines = append(messageLines, fmt.Sprintf("   💰 Цена (%s): $%.6f", comp.MexcSymbol, comp.MexcResult.Price))
				messageLines = append(messageLines, fmt.Sprintf("   📊 Дельта: $%.6f (%.2f%%)", delta, deltaPercent))
				if comp.MexcResult.LiquidityInfo != nil {
					messageLines = append(messageLines, fmt.Sprintf("   💧 Ликвидность: $%.0f", comp.MexcResult.LiquidityInfo.TotalSum))
				}
				messageLines = append(messageLines, fmt.Sprintf("   🔗 https://www.mexc.com/exchange/%s", comp.MexcSymbol))
				messageLines = append(messageLines, "")
			}

			// Показываем результаты Bitget если прошли фильтры
			if comp.BitgetPassed && comp.BitgetResult != nil {
				delta := comp.BitgetResult.Price - comp.SolanaPrice
				deltaPercent := (delta / comp.SolanaPrice) * 100

				fmt.Printf("  Bitget (%s): $%.6f\n", comp.BitgetSymbol, comp.BitgetResult.Price)
				fmt.Printf("    https://www.bitget.com/futures/usdt/%s\n", comp.BitgetSymbol)
				fmt.Printf("    Дельта: $%.6f (%.2f%%)\n", delta, deltaPercent)

				if comp.BitgetResult.LiquidityInfo != nil {
					fmt.Printf("    Ликвидность Bitget: $%.2f\n", comp.BitgetResult.LiquidityInfo.TotalSum)
				}

				messageLines = append(messageLines, "🟡 BITGET:")
				messageLines = append(messageLines, fmt.Sprintf("   💰 Цена (%s): $%.6f", comp.BitgetSymbol, comp.BitgetResult.Price))
				messageLines = append(messageLines, fmt.Sprintf("   📊 Дельта: $%.6f (%.2f%%)", delta, deltaPercent))
				if comp.BitgetResult.LiquidityInfo != nil {
					messageLines = append(messageLines, fmt.Sprintf("   💧 Ликвидность: $%.0f", comp.BitgetResult.LiquidityInfo.TotalSum))
				}
				messageLines = append(messageLines, fmt.Sprintf("   🔗 https://www.bitget.com/futures/usdt/%s", comp.BitgetSymbol))
				messageLines = append(messageLines, "")
			}

			fmt.Printf("  ---\n")

			// Отправка в телеграм
			// message := strings.Join(messageLines, "\n")
			// sendMessageToChats([]string{"343917940", "804131780"}, message)
		}
	}
}
