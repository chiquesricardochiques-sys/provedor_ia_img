package gemini

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEditarImagem(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNGfake"))
	var caminho, chave, corpo string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caminho, chave = r.URL.Path, r.Header.Get("x-goog-api-key")
		b, _ := io.ReadAll(r.Body)
		corpo = string(b)
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"},{"inlineData":{"mimeType":"image/png","data":"` + png + `"}}]}}]}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "KEY", 5*time.Second)
	img, mime, err := c.EditarImagem(context.Background(), "modelo-x", []byte("foto"), "image/jpeg", "instrucao")
	if err != nil || mime != "image/png" || string(img) != "\x89PNGfake" {
		t.Fatalf("img=%q mime=%q err=%v", img, mime, err)
	}
	if caminho != "/models/modelo-x:generateContent" || chave != "KEY" {
		t.Fatalf("caminho %q chave %q", caminho, chave)
	}
	if !strings.Contains(corpo, `"inline_data"`) || !strings.Contains(corpo, base64.StdEncoding.EncodeToString([]byte("foto"))) {
		t.Fatalf("corpo sem a foto: %s", corpo)
	}
}

func TestSoTextoEBloqueio(t *testing.T) {
	respostas := map[string]error{
		`{"candidates":[{"content":{"parts":[{"text":"NO_PERSON"}]}}]}`: ErrSemImagem,
		`{"promptFeedback":{"blockReason":"SAFETY"},"candidates":[]}`:   ErrBloqueada,
	}
	for corpo, esperado := range respostas {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(corpo)) }))
		_, _, err := New(srv.URL, "k", time.Second).EditarImagem(context.Background(), "m", []byte("f"), "image/png", "i")
		srv.Close()
		if err != esperado {
			t.Fatalf("%s: esperava %v, veio %v", corpo, esperado, err)
		}
	}
}

func TestStatus429(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) }))
	defer srv.Close()
	_, _, err := New(srv.URL, "k", time.Second).EditarImagem(context.Background(), "m", []byte("f"), "image/png", "i")
	if err != ErrOcupado {
		t.Fatalf("esperava ErrOcupado, veio %v", err)
	}
}
