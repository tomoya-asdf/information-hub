package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"information-hub/internal/db"
	"information-hub/internal/httpapi"
	"information-hub/internal/hub"
)

func main() {
	if err := run(); err != nil {
		slog.Error("information-hub", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	bootstrap := os.Getenv("HUB_BOOTSTRAP_TOKEN")
	if bootstrap != "" && len(bootstrap) < 32 {
		return errors.New("HUB_BOOTSTRAP_TOKEN must contain at least 32 characters")
	}
	migrate, cancel := context.WithTimeout(ctx, 45*time.Second)
	pool, err := db.Open(migrate, dsn)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()
	store := &hub.Store{Pool: pool}
	outbound := hub.NewOutbound(os.Getenv("HUB_PRIVATE_OUTBOUND_HOSTS"))
	go store.Dispatch(ctx, outbound)
	secure, _ := strconv.ParseBool(os.Getenv("HUB_SECURE_COOKIES"))
	addr := os.Getenv("HUB_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := &http.Server{Addr: addr, Handler: httpapi.New(store, outbound, httpapi.Config{BootstrapToken: bootstrap, SecureCookies: secure, PublicOrigin: os.Getenv("HUB_PUBLIC_ORIGIN")}), BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	serverErrors := make(chan error, 1)
	go func() { slog.Info("listening", "address", addr); serverErrors <- server.ListenAndServe() }()
	select {
	case err := <-serverErrors:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
