package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ricardo-platform/provador-api/internal/config"
	"github.com/ricardo-platform/provador-api/internal/gemini"
)

const chave = "0123456789abcdef0123456789abcdef"

type fake struct {
	modelo string
	err    error
	chamou int
}

func (f *fake) EditarImagem(_ context.Context, model string, _ []byte, _ string, instr string) ([]byte, string, error) {
	f.chamou++
	f.modelo = model
	if f.err != nil {
		return nil, "", f.err
	}
	return pngBytes(), "image/png", nil
}

func pngBytes() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}

func novo(f *fake) http.Handler {
	cfg := &config.Config{
		AccessKeys:    []string{chave},
		MaxImageBytes: 1 << 20,
		MaxConcurrent: 1,
		Modelos:       map[string]string{"economica": "m-lite", "padrao": "m-std", "alta": "m-pro"},
	}
	return New(cfg, f).Handler()
}

func multipartReq(t *testing.T, foto []byte, campos map[string]string, key string) *http.Request {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if foto != nil {
		fw, _ := w.CreateFormFile("foto", "f.png")
		_, _ = fw.Write(foto)
	}
	for k, v := range campos {
		_ = w.WriteField(k, v)
	}
	_ = w.Close()
	r := httptest.NewRequest("POST", "/v1/provar", &buf)
	r.Header.Set("Content-Type", w.FormDataContentType())
	if key != "" {
		r.Header.Set("X-API-Key", key)
	}
	return r
}

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestSemChave(t *testing.T) {
	f := &fake{}
	rec := do(novo(f), multipartReq(t, pngBytes(), map[string]string{"descricao": "degradê"}, ""))
	if rec.Code != 401 || f.chamou != 0 {
		t.Fatalf("esperava 401 sem chamar o Google, veio %d (chamou=%d)", rec.Code, f.chamou)
	}
	rec = do(novo(f), multipartReq(t, pngBytes(), map[string]string{"descricao": "degradê"}, "errada"))
	if rec.Code != 401 || f.chamou != 0 {
		t.Fatalf("chave errada deveria dar 401, veio %d", rec.Code)
	}
}

func TestQualidadeEscolheModelo(t *testing.T) {
	casos := map[string]string{"": "m-std", "padrao": "m-std", "economica": "m-lite", "ALTA": "m-pro"}
	for q, esperado := range casos {
		f := &fake{}
		rec := do(novo(f), multipartReq(t, pngBytes(), map[string]string{"descricao": "corte degradê", "qualidade": q}, chave))
		if rec.Code != 200 || f.modelo != esperado {
			t.Fatalf("qualidade %q: código %d modelo %q (esperava %q)", q, rec.Code, f.modelo, esperado)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
			t.Fatalf("content-type %q", ct)
		}
	}
}

func TestQualidadeInvalida(t *testing.T) {
	f := &fake{}
	rec := do(novo(f), multipartReq(t, pngBytes(), map[string]string{"descricao": "x", "qualidade": "ultra"}, chave))
	if rec.Code != 400 || f.chamou != 0 {
		t.Fatalf("esperava 400 sem chamar o Google, veio %d", rec.Code)
	}
}

func TestValidacoes(t *testing.T) {
	f := &fake{}
	h := novo(f)
	if rec := do(h, multipartReq(t, nil, map[string]string{"descricao": "x"}, chave)); rec.Code != 400 {
		t.Fatalf("sem foto: %d", rec.Code)
	}
	if rec := do(h, multipartReq(t, []byte("%PDF-1.4 não sou imagem"), map[string]string{"descricao": "x"}, chave)); rec.Code != 415 {
		t.Fatalf("arquivo não imagem: %d", rec.Code)
	}
	if rec := do(h, multipartReq(t, pngBytes(), map[string]string{"descricao": "   "}, chave)); rec.Code != 400 {
		t.Fatalf("sem descrição: %d", rec.Code)
	}
	grande := append(pngBytes(), make([]byte, 2<<20)...)
	if rec := do(h, multipartReq(t, grande, map[string]string{"descricao": "x"}, chave)); rec.Code != 413 {
		t.Fatalf("foto grande: %d", rec.Code)
	}
	if f.chamou != 0 {
		t.Fatalf("nenhuma validação ruim pode chamar o Google (chamou %d)", f.chamou)
	}
}

func TestJSON(t *testing.T) {
	f := &fake{}
	corpo, _ := json.Marshal(map[string]string{
		"foto_base64": "data:image/png;base64," + b64(pngBytes()),
		"descricao":   "mullet curto",
		"qualidade":   "economica",
	})
	r := httptest.NewRequest("POST", "/v1/provar", bytes.NewReader(corpo))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-API-Key", chave)
	rec := do(novo(f), r)
	if rec.Code != 200 || f.modelo != "m-lite" {
		t.Fatalf("json: %d modelo %q: %s", rec.Code, f.modelo, rec.Body.String())
	}
	var out struct {
		Data struct {
			Imagem    string `json:"imagem_base64"`
			Qualidade string `json:"qualidade"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data.Imagem == "" || out.Data.Qualidade != "economica" {
		t.Fatalf("resposta json inesperada: %s", rec.Body.String())
	}
}

func TestErrosDoGoogle(t *testing.T) {
	casos := []struct {
		err  error
		code int
	}{
		{gemini.ErrSemImagem, 422},
		{gemini.ErrBloqueada, 422},
		{gemini.ErrOcupado, 503},
	}
	for _, c := range casos {
		rec := do(novo(&fake{err: c.err}), multipartReq(t, pngBytes(), map[string]string{"descricao": "x"}, chave))
		if rec.Code != c.code {
			t.Fatalf("%v: esperava %d, veio %d", c.err, c.code, rec.Code)
		}
	}
}

func TestLimparDescricao(t *testing.T) {
	got := limparDescricao("  corte\n\n  degradê\x00  ")
	if got != "corte degradê" {
		t.Fatalf("got %q", got)
	}
	if n := len([]rune(limparDescricao(strings.Repeat("a", 500)))); n != 300 {
		t.Fatalf("não cortou em 300: %d", n)
	}
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
