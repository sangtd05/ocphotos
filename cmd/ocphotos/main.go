package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sangtd05/ocphotos/internal/common/auth"
	"github.com/sangtd05/ocphotos/internal/common/config"
	"github.com/sangtd05/ocphotos/internal/common/httpx"
	oclog "github.com/sangtd05/ocphotos/internal/common/log"
	commonmodule "github.com/sangtd05/ocphotos/internal/common/module"
	"github.com/sangtd05/ocphotos/internal/photos"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const shutdownBudget = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

type entry struct {
	enabled bool
	mod     commonmodule.Module

	mu  sync.Mutex
	err error
}

func (e *entry) setErr(err error) {
	e.mu.Lock()
	if e.err == nil {
		e.err = err
	}
	e.mu.Unlock()
}

func (e *entry) healthy() error {
	e.mu.Lock()
	err := e.err
	e.mu.Unlock()
	if err != nil {
		return err
	}
	if !e.enabled || e.mod == nil {
		return nil
	}
	return e.mod.Healthy()
}

func (e *entry) status() string {
	if !e.enabled {
		return "disabled"
	}
	if err := e.healthy(); err != nil {
		return "failed: " + err.Error()
	}
	return "ok"
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := oclog.New(cfg.LogLevel)
	slog.SetDefault(log)

	if openCloudTLSInsecure() {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
		http.DefaultTransport = tr
		log.Warn("OCAPPS_OPENCLOUD_TLS_INSECURE: skipping OpenCloud TLS verification")
	}

	gv := auth.NewGraphValidator(cfg.OpenCloudURL, auth.MultiTenant(), log)
	e := &entry{enabled: cfg.PhotosEnabled}
	if e.enabled {
		m, err := photos.New(cfg, log, gv)
		if err != nil {
			e.setErr(err)
			log.Error("photos failed on init, its namespace serves 503", "err", err)
		} else {
			e.mod = m
		}
	}

	mux := http.NewServeMux()
	switch {
	case !e.enabled:
	case e.mod == nil:
		mux.Handle(photos.PublicPrefix+"/", commonmodule.Unavailable("photos"))
	default:
		e.mod.Register(mux)
	}

	modules := func() (map[string]string, bool) {
		s := e.status()
		return map[string]string{"photos": s}, !e.enabled || s == "ok"
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		mods, _ := modules()
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"version": version, "commit": commit, "date": date, "modules": mods,
		})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		mods, ok := modules()
		code := http.StatusOK
		if !ok {
			code = http.StatusServiceUnavailable
		}
		httpx.WriteJSON(w, code, map[string]any{
			"version": version, "commit": commit, "date": date, "modules": mods,
		})
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if sc, ok := e.mod.(interface{ CloseStreams() }); ok {
		srv.RegisterOnShutdown(sc.CloseStreams)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()
	var wg sync.WaitGroup
	if e.enabled && e.mod != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					e.setErr(fmt.Errorf("panic in Run: %v", r))
					log.Error("panic in module loop, module failed", "module", "photos", "panic", r)
				}
			}()
			if err := e.mod.Run(runCtx); err != nil && runCtx.Err() == nil {
				e.setErr(err)
				log.Error("module loop ended with an error, module failed", "module", "photos", "err", err)
			}
		}()
	}

	mods, _ := modules()
	errCh := make(chan error, 1)
	go func() {
		log.Info("ocphotos listening",
			"version", version, "commit", commit, "date", date,
			"addr", cfg.ListenAddr, "data_dir", cfg.DataDir, "auth", cfg.AuthMode,
			"modules", mods)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		log.Info("shutting down (signal)...")
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}

	deadline := time.Now().Add(shutdownBudget)
	shutdownCtx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown http", "err", err)
	}
	runCancel()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Until(deadline)):
		log.Warn("shutdown timeout: module loops did not drain in time")
	}
	if c, ok := e.mod.(io.Closer); ok && e.mod != nil {
		if err := c.Close(); err != nil {
			log.Warn("module close", "module", "photos", "err", err)
		}
	}
	return nil
}

func openCloudTLSInsecure() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("OCAPPS_OPENCLOUD_TLS_INSECURE"))) {
	case "1", "true", "yes":
		return true
	}
	return false
}
