package hub

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Webhook struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	URL        string    `json:"url"`
	Collection string    `json:"collection,omitempty"`
	Secret     string    `json:"secret,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

func parseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Scheme != "https" && u.Scheme != "http" || len(raw) > 2000 {
		return nil, Invalid("HTTP または HTTPS の URL を入力してください")
	}
	return u, nil
}

type Outbound struct {
	Client  *http.Client
	allowed map[string]bool
}

func NewOutbound(hosts string) *Outbound {
	o := &Outbound{allowed: map[string]bool{}}
	for _, host := range strings.Split(hosts, ",") {
		o.allowed[normalizeHost(strings.TrimSpace(host))] = true
	}
	transport := &http.Transport{DialContext: o.dial, TLSHandshakeTimeout: 5 * time.Second, MaxIdleConns: 10, IdleConnTimeout: 30 * time.Second}
	o.Client = &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return o
}
func normalizeHost(host string) string { return strings.TrimSuffix(strings.ToLower(host), ".") }

func (o *Outbound) URL(raw string) (*url.URL, error) {
	u, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && !o.allowed[normalizeHost(u.Hostname())] {
		return nil, Invalid("この接続先には HTTPS が必要です")
	}
	return u, nil
}

var reservedNetworks = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("2001::/32"),
}

func permittedIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, blocked := range reservedNetworks {
		if blocked.Contains(ip) {
			return false
		}
	}
	return true
}

func (o *Outbound) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	for _, ip := range ips {
		if !o.allowed[normalizeHost(host)] && !permittedIP(ip) {
			continue
		}
		connection, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if e == nil {
			return connection, nil
		}
	}
	return nil, errors.New("destination unavailable or denied")
}

func (s *Store) Webhooks(ctx context.Context) ([]Webhook, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,url,collection,created_at FROM webhooks ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Webhook, error) {
		var w Webhook
		err := row.Scan(&w.ID, &w.Name, &w.URL, &w.Collection, &w.CreatedAt)
		return w, err
	})
}
func (s *Store) NewWebhook(ctx context.Context, o *Outbound, actor string, in Webhook) (Webhook, error) {
	if !validateName(in.Name) {
		return Webhook{}, Invalid("Webhook の名前を入力してください")
	}
	if _, err := o.URL(in.URL); err != nil {
		return Webhook{}, err
	}
	w := Webhook{ID: id(), URL: in.URL, Name: in.Name, Collection: in.Collection, Secret: Token()}
	err := s.Mutate(ctx, func(tx pgx.Tx) error {
		if w.Collection != "" {
			if err := requireCollection(ctx, tx, w.Collection); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO webhooks(id,name,url,collection,secret) VALUES($1,$2,$3,$4,$5) RETURNING created_at`, w.ID, w.Name, w.URL, w.Collection, w.Secret).Scan(&w.CreatedAt); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "webhook.create", w.ID)
	})
	return w, err
}
func (s *Store) DeleteWebhook(ctx context.Context, actor, key string) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `DELETE FROM webhooks WHERE id=$1`, key)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return Missing("Webhook が見つかりません")
		}
		return audit(ctx, tx, actor, "webhook.delete", key)
	})
}

type Delivery struct {
	WebhookID string `json:"webhookId"`
	EventID   int64  `json:"eventId"`
	Attempts  int    `json:"attempts"`
	State     string `json:"state"`
	Error     string `json:"error,omitempty"`
}

func (s *Store) Deliveries(ctx context.Context) ([]Delivery, error) {
	rows, err := s.Pool.Query(ctx, `SELECT webhook_id,event_id,attempts,state,last_error FROM webhook_deliveries ORDER BY event_id DESC,webhook_id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Delivery, error) {
		var d Delivery
		err := row.Scan(&d.WebhookID, &d.EventID, &d.Attempts, &d.State, &d.Error)
		return d, err
	})
}

type Event struct {
	ID         int64     `json:"id"`
	Type       string    `json:"type"`
	Collection string    `json:"collection"`
	RecordID   string    `json:"recordId"`
	CreatedAt  time.Time `json:"createdAt"`
}

func (s *Store) Dispatch(ctx context.Context, outbound *Outbound) {
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		for i := 0; i < 20; i++ {
			err := s.sendDelivery(ctx, outbound)
			if errors.Is(err, pgx.ErrNoRows) {
				break
			}
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("webhook delivery worker", "error", err)
				}
				break
			}
		}
	}
}
func (s *Store) sendDelivery(ctx context.Context, outbound *Outbound) error {
	var e Event
	var hookID, address, secret string
	var attempts int
	err := s.Pool.QueryRow(ctx, `WITH queued AS (
		SELECT webhook_id,event_id FROM webhook_deliveries WHERE state='pending' AND next_attempt<=now()
		ORDER BY next_attempt,event_id FOR UPDATE SKIP LOCKED LIMIT 1
	) UPDATE webhook_deliveries d SET attempts=d.attempts+1,next_attempt=now()+interval '1 minute'
	FROM queued q,webhooks w,outbox e WHERE (d.webhook_id,d.event_id)=(q.webhook_id,q.event_id) AND w.id=q.webhook_id AND e.id=q.event_id
	RETURNING w.id,w.url,w.secret,d.attempts,e.id,e.type,e.collection,e.record_id,e.created_at`).Scan(&hookID, &address, &secret, &attempts, &e.ID, &e.Type, &e.Collection, &e.RecordID, &e.CreatedAt)
	if err != nil {
		return err
	}
	state := "delivered"
	message := ""
	if attempts <= 8 {
		message = sendWebhook(ctx, outbound, address, secret, e)
	} else {
		message = "delivery attempts exhausted"
	}
	if message != "" {
		state = "pending"
		if attempts >= 8 {
			state = "failed"
		}
	}
	_, err = s.Pool.Exec(ctx, `UPDATE webhook_deliveries SET state=$4,last_error=$5,next_attempt=$6 WHERE webhook_id=$1 AND event_id=$2 AND attempts=$3`, hookID, e.ID, attempts, state, message, time.Now().Add(time.Duration(1<<min(attempts, 10))*time.Second))
	return err
}
func sendWebhook(ctx context.Context, o *Outbound, address, secret string, e Event) string {
	u, err := o.URL(address)
	if err != nil {
		return "destination denied"
	}
	b, _ := json.Marshal(e)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(b)
	request, err := http.NewRequestWithContext(ctx, "POST", u.String(), bytes.NewReader(b))
	if err != nil {
		return "invalid destination"
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Information-Hub-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	request.Header.Set("X-Information-Hub-Event", fmt.Sprint(e.ID))
	response, err := o.Client.Do(request)
	if err != nil {
		return "connection failed"
	}
	response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Sprintf("HTTP %d", response.StatusCode)
	}
	return ""
}
