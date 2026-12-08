// Command worker runs the background jobs of the POS/MMS API:
//
//   - outbox relay:   integration.outbox_events -> webhook deliveries
//   - webhook sender: signed HTTP POSTs with retry/backoff
//   - housekeeping:   subscription lifecycle, expire reservations and loyalty points, purge idempotency keys,
//     refresh reporting summaries
//
// It loads configuration exactly like the template's main.go (./.env +
// ./envs/.env-<ENVIRONMENT>) and connects as app_platform (the PLATFORM
// pool), because it works across tenants. Run as many replicas as you like:
// work is claimed with FOR UPDATE SKIP LOCKED.
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	appconfig "golang-template-v3.2/internal/config"
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/pkg/config"
	encrypDecryptV1 "golang-template-v3.2/pkg/middleware/encryption/v1"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

type delivery struct {
	TenantID  uuid.UUID `gorm:"column:tenant_id"`
	CreatedAt time.Time `gorm:"column:created_at"`
	ID        uuid.UUID `gorm:"column:id"`
	EventType string    `gorm:"column:event_type"`
	Payload   string    `gorm:"column:payload"`
	URL       string    `gorm:"column:url"`
	Secret    string    `gorm:"column:secret_ciphertext"`
	SubStatus string    `gorm:"column:sub_status"`
}

// claimDue leases up to n due deliveries for 5 minutes (crash-safe: an
// unfinished lease simply becomes due again).
const claimDue = `
WITH due AS (
  SELECT tenant_id, created_at, id FROM integration.webhook_deliveries
   WHERE status IN ('pending','failed') AND next_retry_at <= now()
   ORDER BY next_retry_at LIMIT ? FOR UPDATE SKIP LOCKED)
UPDATE integration.webhook_deliveries d SET next_retry_at = now() + interval '5 minutes'
  FROM due, integration.webhook_subscriptions s
 WHERE d.tenant_id = due.tenant_id AND d.created_at = due.created_at AND d.id = due.id
   AND s.tenant_id = d.tenant_id AND s.id = d.subscription_id
RETURNING d.tenant_id, d.created_at, d.id, d.event_type, d.payload::text AS payload, s.url,
          s.secret_ciphertext, s.status AS sub_status`

type worker struct {
	db        *gorm.DB
	log       *slog.Logger
	secretKey string
	client    *http.Client
}

func main() {
	env := strings.ToLower(os.Getenv("ENVIRONMENT"))
	_ = godotenv.Load(".env")
	if env == "" {
		env = strings.ToLower(os.Getenv("ENVIRONMENT"))
	}
	if err := godotenv.Load(fmt.Sprintf("./envs/.env-%s", env)); err != nil {
		log.Printf("no env file for %q (%v); using the process environment", env, err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "worker", "env", env)

	if !config.PostgreSQLConnect() {
		log.Fatal("database connection failed")
	}
	cfg, err := appconfig.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := database.FromTemplate(cfg, logger)
	if err != nil {
		log.Fatal(err)
	}

	w := &worker{db: db.Platform, log: logger, secretKey: cfg.SecretKey,
		client: &http.Client{Timeout: 10 * time.Second}}
	interval := 2 * time.Second
	if v, err := strconv.Atoi(os.Getenv("WORKER_INTERVAL_SECONDS")); err == nil && v > 0 {
		interval = time.Duration(v) * time.Second
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	logger.Info("worker started", "interval", interval.String())

	tick := time.NewTicker(interval)
	defer tick.Stop()
	lastHousekeeping := time.Time{}
	for {
		w.dispatch(ctx)
		w.deliver(ctx)
		if time.Since(lastHousekeeping) > time.Hour {
			w.housekeeping(ctx)
			lastHousekeeping = time.Now()
		}
		select {
		case <-ctx.Done():
			logger.Info("worker stopped")
			return
		case <-tick.C:
		}
	}
}

// dispatch fans new outbox events out into webhook deliveries.
func (w *worker) dispatch(ctx context.Context) {
	var n int
	if err := w.db.WithContext(ctx).Raw(`SELECT integration.dispatch_outbox(500)`).Scan(&n).Error; err != nil {
		w.log.Error("dispatch failed", "error", err)
	} else if n > 0 {
		w.log.Info("outbox dispatched", "events", n)
	}
}

// deliver sends due webhooks (bounded concurrency) and records the outcome.
func (w *worker) deliver(ctx context.Context) {
	var due []delivery
	if err := w.db.WithContext(ctx).Raw(claimDue, 50).Scan(&due).Error; err != nil {
		w.log.Error("claim deliveries failed", "error", err)
		return
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, d := range due {
		wg.Add(1)
		sem <- struct{}{}
		go func(d delivery) {
			defer wg.Done()
			defer func() { <-sem }()
			w.send(ctx, d)
		}(d)
	}
	wg.Wait()
}

func (w *worker) send(ctx context.Context, d delivery) {
	record := func(ok bool, code int, body string, dur time.Duration, errMsg string) {
		var codeArg, errArg any
		if code > 0 {
			codeArg = code
		}
		if errMsg != "" {
			errArg = errMsg
		}
		if err := w.db.WithContext(ctx).Exec(`SELECT integration.record_delivery(?, ?, ?, ?, ?, ?, ?, ?)`,
			d.TenantID, d.CreatedAt, d.ID, ok, codeArg, body, int(dur.Milliseconds()), errArg).Error; err != nil {
			w.log.Error("record delivery failed", "delivery_id", d.ID, "error", err)
		}
	}
	if d.SubStatus != "active" {
		record(false, 0, "", 0, "subscription is "+d.SubStatus)
		return
	}
	secret, err := encrypDecryptV1.DecryptV1(d.Secret, w.secretKey)
	if err != nil {
		record(false, 0, "", 0, "cannot decrypt the signing secret")
		return
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + d.Payload))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewBufferString(d.Payload))
	if err != nil {
		record(false, 0, "", 0, err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "pos-mms-webhooks/1")
	req.Header.Set("X-Webhook-Id", d.ID.String())
	req.Header.Set("X-Webhook-Event", d.EventType)
	req.Header.Set("X-Webhook-Timestamp", ts)
	req.Header.Set("X-Webhook-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))

	start := time.Now()
	resp, err := w.client.Do(req)
	if err != nil {
		record(false, 0, "", time.Since(start), err.Error())
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	msg := ""
	if !ok {
		msg = "HTTP " + strconv.Itoa(resp.StatusCode)
	}
	record(ok, resp.StatusCode, string(body), time.Since(start), msg)
}

// housekeeping runs per-tenant maintenance in a tenant-scoped transaction.
func (w *worker) housekeeping(ctx context.Context) {
	var purged int
	_ = w.db.WithContext(ctx).Raw(`SELECT integration.purge_idempotency_keys()`).Scan(&purged).Error

	// Subscriptions: ended trials/periods -> past_due; past grace -> expired +
	// tenant suspended (billing); scheduled cancellations -> cancelled.
	var lifecycle string
	if err := w.db.WithContext(ctx).Raw(`SELECT platform.run_subscription_lifecycle()::text`).Row().Scan(&lifecycle); err != nil {
		w.log.Error("subscription lifecycle failed", "error", err)
	} else {
		w.log.Info("subscription lifecycle", "changes", lifecycle)
	}

	var tenants []uuid.UUID
	if err := w.db.WithContext(ctx).Raw(`SELECT id FROM platform.tenants WHERE status IN ('trial','active')`).Scan(&tenants).Error; err != nil {
		w.log.Error("list tenants failed", "error", err)
		return
	}
	for _, t := range tenants {
		err := w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.tenant_id', ?, true), set_config('app.location_ids', '*', true)`, t.String()).Error; err != nil {
				return err
			}
			if err := tx.Exec(`SELECT inventory.expire_reservations()`).Error; err != nil {
				return err
			}
			if err := tx.Exec(`SELECT crm.loyalty_expire()`).Error; err != nil {
				return err
			}
			// reporting: yesterday + today (late offline sales land in yesterday) and today's stock
			return tx.Exec(`SELECT reporting.refresh_daily(current_date - 1, current_date), reporting.snapshot_stock()`).Error
		})
		if err != nil {
			w.log.Error("tenant housekeeping failed", "tenant_id", t, "error", err)
		}
	}
	w.log.Info("housekeeping done", "tenants", len(tenants), "idempotency_keys_purged", purged)
}
