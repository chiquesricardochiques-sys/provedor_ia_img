package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCarregarDotenv(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	_ = os.WriteFile(p, []byte("\ufeff# c\r\nTESTE_A=um\r\nTESTE_B=\"dois\"\r\nTESTE_C=tres\r\n"), 0o600)
	t.Setenv("TESTE_C", "sistema")
	os.Unsetenv("TESTE_A")
	os.Unsetenv("TESTE_B")
	carregarDotenv(p)
	if os.Getenv("TESTE_A") != "um" || os.Getenv("TESTE_B") != "dois" || os.Getenv("TESTE_C") != "sistema" {
		t.Fatal("dotenv mal lido")
	}
	os.Unsetenv("TESTE_A")
	os.Unsetenv("TESTE_B")
}
