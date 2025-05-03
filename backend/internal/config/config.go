package config

import (
	"github.com/joho/godotenv"
	"os"
)

type Config struct {
	BinanceAPIKey    string
	BinanceAPISecret string
	PostgresDSN      string `mapstructure:"POSTGRES_DSN"`
}

func LoadConfig(path string) (*Config, error) {
	err := godotenv.Load(path)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		BinanceAPIKey:    os.Getenv("BINANCE_API_KEY"),
		BinanceAPISecret: os.Getenv("BINANCE_API_SECRET"),
		PostgresDSN:      os.Getenv("POSTGRES_DSN"),
	}

	return cfg, nil
}
