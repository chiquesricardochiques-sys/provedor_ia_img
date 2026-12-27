// Package gemini chama a API de imagem do Google (Nano Banana) via REST.
package gemini

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

var (
	// ErrSemImagem: o modelo respondeu só texto (recusou ou não achou pessoa).
	ErrSemImagem = errors.New("o modelo não devolveu imagem")
	// ErrOcupado: limite do Google (429) ou indisponibilidade momentânea.
	ErrOcupado = errors.New("serviço de imagem ocupado")
	// ErrBloqueada: o filtro de segurança do Google barrou o pedido.
	ErrBloqueada = errors.New("pedido bloqueado pelo filtro de segurança")
)

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func New(baseURL, apiKey string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{Timeout: timeout},
	}
}

type blob struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

type part struct {
	Text       string `json:"text,omitempty"`
	InlineData *blob  `json:"inline_data,omitempty"`
}

type request struct {
	Contents []struct {
		Parts []part `json:"parts"`
	} `json:"contents"`
	GenerationConfig struct {
		ResponseModalities []string `json:"responseModalities"`
	} `json:"generationConfig"`
}

// A resposta pode vir em camelCase (REST) ou snake_case; aceita os dois.
type respBlob struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type respPart struct {
	Text        string    `json:"text"`
	InlineCamel *respBlob `json:"inlineData"`
	InlineSnake *struct {
		MimeType string `json:"mime_type"`
		Data     string `json:"data"`
	} `json:"inline_data"`
}

type response struct {
	Candidates []struct {
		FinishReason string `json:"finishReason"`
		Content      struct {
			Parts []respPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
}

// EditarImagem envia a foto + instrução e devolve a imagem gerada.
// Nada é gravado em disco; a foto só existe em memória durante a chamada.
func (c *Client) EditarImagem(ctx context.Context, model string, foto []byte, mime, instrucao string) ([]byte, string, error) {
	return c.executar(ctx, model, []part{
		{Text: instrucao},
		{InlineData: &blob{MimeType: mime, Data: base64.StdEncoding.EncodeToString(foto)}},
	})
}

// GerarImagem cria uma imagem só a partir de um texto (sem foto). Usada pela
// ferramenta que gera as imagens de exemplo dos estilos.
func (c *Client) GerarImagem(ctx context.Context, model, prompt string) ([]byte, string, error) {
	return c.executar(ctx, model, []part{{Text: prompt}})
}

func (c *Client) executar(ctx context.Context, model string, parts []part) ([]byte, string, error) {
	var body request
	body.Contents = make([]struct {
		Parts []part `json:"parts"`
	}, 1)
	body.Contents[0].Parts = parts
	body.GenerationConfig.ResponseModalities = []string{"TEXT", "IMAGE"}

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, "", err
	}

	url := fmt.Sprintf("%s/models/%s:generateContent", c.baseURL, model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.apiKey)

	res, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("chamada ao Google falhou: %w", err)
	}
	defer res.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(res.Body, 40<<20))
	if err != nil {
		return nil, "", err
	}

	if res.StatusCode != http.StatusOK {
		// O corpo de erro do Google não contém a foto; só os 300 primeiros bytes vão pro log.
		trecho := string(payload)
		if len(trecho) > 300 {
			trecho = trecho[:300]
		}
		log.Printf("gemini: modelo %s status %d: %s", model, res.StatusCode, trecho)
		if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
			return nil, "", ErrOcupado
		}
		return nil, "", fmt.Errorf("google respondeu %d", res.StatusCode)
	}

	var out response
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, "", fmt.Errorf("resposta do Google ilegível: %w", err)
	}

	if out.PromptFeedback.BlockReason != "" {
		return nil, "", ErrBloqueada
	}

	for _, cand := range out.Candidates {
		for _, p := range cand.Content.Parts {
			data, m := "", ""
			switch {
			case p.InlineCamel != nil && p.InlineCamel.Data != "":
				data, m = p.InlineCamel.Data, p.InlineCamel.MimeType
			case p.InlineSnake != nil && p.InlineSnake.Data != "":
				data, m = p.InlineSnake.Data, p.InlineSnake.MimeType
			}
			if data == "" {
				continue
			}
			img, err := base64.StdEncoding.DecodeString(data)
			if err != nil {
				return nil, "", fmt.Errorf("imagem inválida na resposta: %w", err)
			}
			if m == "" {
				m = "image/png"
			}
			return img, m, nil
		}
		if cand.FinishReason == "SAFETY" || cand.FinishReason == "IMAGE_SAFETY" || cand.FinishReason == "PROHIBITED_CONTENT" {
			return nil, "", ErrBloqueada
		}
	}
	return nil, "", ErrSemImagem
}
