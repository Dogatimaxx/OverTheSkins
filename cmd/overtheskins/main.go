package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/overtheskins/overtheskins/internal/api"
	"github.com/overtheskins/overtheskins/internal/config"
	"github.com/overtheskins/overtheskins/internal/diskcache"
	_ "github.com/overtheskins/overtheskins/internal/provider/all"
	"github.com/overtheskins/overtheskins/internal/service"
	_ "github.com/overtheskins/overtheskins/internal/skintype/all"
)

func main() {
	cfg := config.Load()
	var handler slog.Handler = slog.NewTextHandler(os.Stderr, nil)
	if cfg.LogJSON {
		handler = slog.NewJSONHandler(os.Stderr, nil)
	}
	slog.SetDefault(slog.New(handler))

	svc, err := service.New(cfg.Providers)
	if err != nil {
		log.Fatal(err)
	}
	svc.SetStagger(time.Duration(cfg.ProviderStaggerMS) * time.Millisecond)
	svc.SetAdaptive(true)
	pctx, stopPrewarm := context.WithCancel(context.Background())
	defer stopPrewarm()
	svc.StartPrewarm(pctx, 15*time.Second)
	if cfg.CacheDir != "" {
		if d, err := diskcache.Open(cfg.CacheDir, int64(cfg.CacheMaxMB)<<20); err != nil {
			slog.Warn("disk cache disabled", "dir", cfg.CacheDir, "err", err)
		} else {
			svc.SetDisk(d)
			slog.Info("disk cache", "dir", cfg.CacheDir, "maxMB", cfg.CacheMaxMB)
		}
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(cfg, svc),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		slog.Info("listening", "addr", cfg.Addr)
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
