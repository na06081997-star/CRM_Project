// Command server runs the CRM API, WebSocket hub and background scheduler.
// It also carries the operator commands (see `server help`).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/na06081997-star/CRM_Project/backend/internal/api"
	"github.com/na06081997-star/CRM_Project/backend/internal/config"
	"github.com/na06081997-star/CRM_Project/backend/internal/db"
	"github.com/na06081997-star/CRM_Project/backend/internal/mailer"
	"github.com/na06081997-star/CRM_Project/backend/internal/notify"
	"github.com/na06081997-star/CRM_Project/backend/internal/opensign"
	"github.com/na06081997-star/CRM_Project/backend/internal/realtime"
	"github.com/na06081997-star/CRM_Project/backend/internal/release"
	"github.com/na06081997-star/CRM_Project/backend/internal/service"
	"github.com/na06081997-star/CRM_Project/backend/internal/storage"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

// version tracks the release (release-please bumps it with VERSION); the
// Dockerfile overrides it from VERSION and bakes in the branch and commit.
var (
	version = "0.2.0" // x-release-please-version
	ref     = ""
	sha     = ""
	builtAt = ""
)

func main() {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
		os.Exit(command(os.Args[1], os.Args[2:]))
	}
	healthcheck := flag.Bool("healthcheck", false, "probe the local /api/health endpoint and exit")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// app is what both the server and the operator commands need.
type app struct {
	cfg   *config.Config
	st    *store.Store
	svc   *service.Service
	close func()
}

func open(ctx context.Context, events service.Publisher) (*app, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	st := store.New(pool)
	files, err := storage.NewS3(cfg.S3Endpoint, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3Bucket, cfg.S3Region)
	if err != nil {
		pool.Close()
		return nil, err
	}
	var mail mailer.Sender
	if cfg.SMTPHost != "" && cfg.MailFrom != "" {
		m, err := mailer.NewSMTP(mailer.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, TLS: cfg.SMTPTLS,
			Username: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.MailFrom})
		if err != nil {
			pool.Close()
			return nil, err
		}
		mail = m
	}
	// The dispatcher needs the service for the e-mail branding, and the
	// service needs the dispatcher: brand is resolved lazily.
	var svc *service.Service
	brand := func(ctx context.Context) mailer.Brand { return svc.MailBrand(ctx) }
	dispatcher := notify.NewDispatcher(st, mail, brand)
	svc = service.New(cfg, st, events, dispatcher, files)
	if mail != nil {
		svc.SetMailer(mail)
	}
	if cfg.OpenSignPublicURL != "" {
		company := cfg.OrgName
		if company == "" {
			company = cfg.AppName
		}
		svc.SetOpenSign(opensign.New(opensign.Config{BaseURL: cfg.OpenSignURL, PublicURL: cfg.OpenSignPublicURL,
			MasterKeyFile: cfg.OpenSignKeyFile, Email: cfg.OpenSignEmail, Name: cfg.AppName, Company: company}))
	}
	return &app{cfg: cfg, st: st, svc: svc, close: pool.Close}, nil
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var rdb *redis.Client
	if cfg.RedisURL != "" {
		opts, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			return fmt.Errorf("redis url: %w", err)
		}
		rdb = redis.NewClient(opts)
		if err := rdb.Ping(ctx).Err(); err != nil {
			slog.Warn("redis unavailable, realtime runs in single-instance mode", "err", err)
			rdb = nil
		}
	}
	hub := realtime.NewHub(rdb, cfg.CORSOrigins)
	go hub.Run(ctx)

	a, err := open(ctx, hub)
	if err != nil {
		return err
	}
	defer a.close()
	svc := a.svc

	if err := svc.BootstrapOrganization(ctx); err != nil {
		return fmt.Errorf("organization: %w", err)
	}
	if seed := os.Getenv("SEED_DEMO"); seed == "true" || (!cfg.IsProduction() && seed != "false") {
		if err := svc.SeedDemo(ctx); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
	}
	if err := svc.BootstrapSuperAdmin(ctx); err != nil {
		return err
	}

	go runScheduler(ctx, svc)

	files, err := storage.NewS3(cfg.S3Endpoint, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3Bucket, cfg.S3Region)
	if err != nil {
		return err
	}
	build := release.New(version, ref, sha, builtAt)
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.NewServer(cfg, svc, hub, files, build).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx) //nolint:errcheck
		svc.WaitBackground()
	}()

	slog.Info("server listening", "addr", cfg.HTTPAddr, "version", build.Label(), "auth", cfg.AuthMode, "env", cfg.Env,
		"opensign", svc.OpenSignEnabled())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	slog.Info("server stopped")
	return nil
}

// runScheduler drives recurring background jobs.
func runScheduler(ctx context.Context, svc *service.Service) {
	svc.MaterializeSchedules(ctx)
	svc.SyncOpenSign(ctx) // also claims the OpenSign account right away
	minute := time.NewTicker(time.Minute)
	hourly := time.NewTicker(time.Hour)
	defer minute.Stop()
	defer hourly.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-minute.C:
			svc.SendDueReminders(ctx)
			svc.SignageTick(ctx)
			svc.SyncOpenSign(ctx)
		case <-hourly.C:
			svc.MaterializeSchedules(ctx)
			svc.PurgeAuth(ctx)
			svc.PurgeNotifications(ctx)
			svc.SendBookingReminders(ctx)
			svc.SendContractReminders(ctx)
			svc.SendRequestsDigest(ctx)
		}
	}
}

func probe() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" || addr[0] == ':' {
		addr = "127.0.0.1" + addr
	}
	if addr == "127.0.0.1" {
		addr += ":8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/api/health")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
