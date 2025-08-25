package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

type Message struct {
	ChatID                string `json:"chat_id"`
	Text                  string `json:"text"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview"`
}

func sendMessage(chatID, text string) error {
	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", os.Getenv("TELEGRAM_BOT_TOKEN"))

	message := Message{
		ChatID:                chatID,
		Text:                  text,
		DisableWebPagePreview: true,
	}

	jsonData, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("ошибка маршалинга JSON: %v", err)
	}

	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("ошибка HTTP запроса: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("неуспешный статус код: %d", resp.StatusCode)
	}

	return nil
}

func sendMessageToChats(chatIDs []string, text string) {
	for _, chatID := range chatIDs {
		err := sendMessage(chatID, text)
		if err != nil {
			fmt.Printf("Ошибка отправки сообщения в чат %s: %v\n", chatID, err)
		} else {
			fmt.Printf("Сообщение успешно отправлено в чат %s\n", chatID)
		}

		// Небольшая задержка между запросами, чтобы не превышать лимиты API
		time.Sleep(100 * time.Millisecond)
	}
}

// func main() {
//     // Список ID чатов, куда нужно отправить сообщение
//     chatIDs := []string{
//         "-1001234567890", // ID первого чата
//         "-1009876543210", // ID второго чата
//     }
//
//     message := "Привет! Это тестовое сообщение от бота 🤖"
//
//     sendMessageToChats(chatIDs, message)
// }
