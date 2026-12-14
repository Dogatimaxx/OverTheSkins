package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/overtheskins/overtheskins/internal/api"
	"github.com/overtheskins/overtheskins/internal/config"
	_ "github.com/overtheskins/overtheskins/internal/provider/all"
	"github.com/overtheskins/overtheskins/internal/service"
	_ "github.com/overtheskins/overtheskins/internal/skintype/all"
)

func main() {
	cfg := config.Load()
	svc, err := service.New(cfg.Providers)
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(cfg, svc),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Printf("listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}
