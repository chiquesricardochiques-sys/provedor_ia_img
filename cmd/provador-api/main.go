package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ricardo-platform/provador-api/internal/config"
	"github.com/ricardo-platform/provador-api/internal/gemini"
	"github.com/ricardo-platform/provador-api/internal/server"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuração: %v", err)
	}

	cli := gemini.New(cfg.GeminiBaseURL, cfg.GeminiAPIKey, cfg.Timeout)
	srv := server.New(cfg, cli)

	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      cfg.Timeout + 30*time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("provador-api na porta %s (economica=%s padrao=%s alta=%s)", cfg.Port, cfg.Modelos["economica"], cfg.Modelos["padrao"], cfg.Modelos["alta"])
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}
