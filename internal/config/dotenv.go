package config

import (
	"bufio"
	"os"
	"strings"
)

// CarregarDotenv é a versão pública, para as ferramentas em cmd/.
func CarregarDotenv(caminho string) { carregarDotenv(caminho) }

// carregarDotenv lê o arquivo .env (se existir) e define as variáveis que
// ainda não estão no ambiente. Variáveis já definidas no sistema têm prioridade.
func carregarDotenv(caminho string) {
	f, err := os.Open(caminho)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		linha := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if linha == "" || strings.HasPrefix(linha, "#") {
			continue
		}
		linha = strings.TrimPrefix(linha, "export ")
		i := strings.Index(linha, "=")
		if i <= 0 {
			continue
		}
		k := strings.TrimSpace(linha[:i])
		v := strings.TrimSpace(linha[i+1:])
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		if _, ja := os.LookupEnv(k); !ja {
			_ = os.Setenv(k, v)
		}
	}
}
