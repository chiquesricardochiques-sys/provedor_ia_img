// Package config lê as variáveis de ambiente do serviço.
package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port          string
	AccessKeys    []string // chaves aceitas no header X-API-Key (só o Go principal usa)
	GeminiAPIKey  string
	Modelos       map[string]string // qualidade -> modelo do Google
	GeminiBaseURL string
	MaxImageBytes int64
	MaxConcurrent int
	Timeout       time.Duration
}

func Load() (*Config, error) {
	carregarDotenv(".env")

	c := &Config{
		Port:         get("PORT", "8300"),
		GeminiAPIKey: strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		Modelos: map[string]string{
			"economica": get("GEMINI_MODEL_ECONOMICA", "gemini-3.1-flash-lite-image"),
			"padrao":    get("GEMINI_MODEL_PADRAO", "gemini-3.1-flash-image"),
			"alta":      get("GEMINI_MODEL_ALTA", "gemini-3-pro-image"),
		},
		GeminiBaseURL: get("GEMINI_BASE_URL", "https://generativelanguage.googleapis.com/v1beta"),
		MaxImageBytes: int64(getInt("MAX_IMAGE_MB", 8)) << 20,
		MaxConcurrent: getInt("MAX_CONCURRENT", 4),
		Timeout:       time.Duration(getInt("TIMEOUT_SECONDS", 90)) * time.Second,
	}

	for _, k := range strings.Split(os.Getenv("PROVADOR_API_KEYS"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			c.AccessKeys = append(c.AccessKeys, k)
		}
	}

	if len(c.AccessKeys) == 0 {
		return nil, errors.New("PROVADOR_API_KEYS vazio: defina ao menos uma chave de acesso (o serviço gasta dinheiro a cada chamada)")
	}
	for _, k := range c.AccessKeys {
		if len(k) < 32 {
			return nil, errors.New("PROVADOR_API_KEYS: cada chave precisa ter pelo menos 32 caracteres")
		}
	}
	if c.GeminiAPIKey == "" {
		return nil, errors.New("GEMINI_API_KEY vazio")
	}
	return c, nil
}

func get(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func getInt(k string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(k))); err == nil && n > 0 {
		return n
	}
	return def
}
