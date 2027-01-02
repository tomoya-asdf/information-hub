package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"information-hub/internal/db"
	"information-hub/internal/db/sqlc"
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
	var bootstrapFile string
	if bootstrap == "" {
		configured, err := sqlc.New(pool).Configured(ctx)
		if err != nil {
			return err
		}
		if !configured {
			bootstrap = hub.Token()
			bootstrapFile, err = writeSetupToken(bootstrap, os.Getenv("HUB_BOOTSTRAP_TOKEN_FILE"))
			if err != nil {
				return fmt.Errorf("write initial setup token: %w", err)
			}
			defer os.Remove(bootstrapFile)
			slog.Info("initial setup token is available", "file", bootstrapFile)
		}
	}
	store := &hub.Store{Pool: pool}
	outbound := hub.NewOutbound(os.Getenv("HUB_PRIVATE_OUTBOUND_HOSTS"))
	if err = store.UpgradeWidgets(ctx); err != nil {
		return err
	}
	go store.ExpireUploads(ctx)
	go store.Dispatch(ctx, outbound)
	secure, _ := strconv.ParseBool(os.Getenv("HUB_SECURE_COOKIES"))
	addr := os.Getenv("HUB_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	config := httpapi.Config{
		BootstrapToken:     bootstrap,
		BootstrapTokenFile: bootstrapFile,
		SecureCookies:      secure,
		PublicOrigin:       os.Getenv("HUB_PUBLIC_ORIGIN"),
		IPhoneShortcuts: httpapi.IPhoneShortcutLinks{
			Direct: os.Getenv("HUB_IPHONE_SHORTCUT_DIRECT_URL"),
			N8N:    os.Getenv("HUB_IPHONE_SHORTCUT_N8N_URL"),
		},
	}
	server := &http.Server{Addr: addr, Handler: httpapi.New(store, outbound, config), BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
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

func writeSetupToken(token, path string) (string, error) {
	dir := ""
	if path != "" {
		dir = filepath.Dir(path)
	}
	file, err := os.CreateTemp(dir, "information-hub-setup-token-*")
	if err != nil {
		return "", err
	}
	if _, err := file.WriteString(token + "\n"); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	if path == "" {
		return file.Name(), nil
	}
	if err := os.Rename(file.Name(), path); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return path, nil
}
