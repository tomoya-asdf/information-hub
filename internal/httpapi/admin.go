package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"information-hub/internal/db/sqlc"
	"information-hub/internal/hub"
)

func (s *server) adminRoutes(r chi.Router) {
	admin := role(true)
	r.With(sessionOnly).Get("/api-keys", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.APIKeys(r.Context(), user(r).ID)
		if v == nil && e == nil {
			v = []hub.APIKey{}
		}
		return respond(w, v, e)
	}))
	r.With(sessionOnly).Post("/api-keys", body(func(w http.ResponseWriter, r *http.Request, in hub.APIKey) error {
		v, e := s.store.NewAPIKey(r.Context(), user(r), in)
		return created(w, v, e)
	}))
	r.With(sessionOnly).Delete("/api-keys/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		return empty(w, s.store.DeleteAPIKey(r.Context(), user(r), param(r, "id")))
	}))
	r.With(admin).Get("/users", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.Users(r.Context())
		return respond(w, v, e)
	}))
	r.With(admin).Post("/users", body(func(w http.ResponseWriter, r *http.Request, in hub.UserInput) error {
		v, e := s.store.NewUser(r.Context(), user(r).Email, in, false)
		return created(w, v, e)
	}))
	r.With(admin).Put("/users/{id}", body(func(w http.ResponseWriter, r *http.Request, in hub.UserInput) error {
		return empty(w, s.store.EditUser(r.Context(), user(r), param(r, "id"), in.Role, in.Password))
	}))
	r.With(admin).Delete("/users/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		return empty(w, s.store.DeleteUser(r.Context(), user(r), param(r, "id")))
	}))
	r.With(admin).Get("/audit", handle(func(w http.ResponseWriter, r *http.Request) error {
		limit, _, err := pagination(r)
		if err != nil {
			return err
		}
		v, e := sqlc.New(s.store.Pool).ListAudit(r.Context(), int32(limit))
		return respond(w, v, e)
	}))
	r.With(admin, sessionOnly).Post("/actions/request", body(func(w http.ResponseWriter, r *http.Request, in struct {
		URL  string     `json:"url"`
		Data hub.Object `json:"data"`
	}) error {
		dest, err := s.outbound.URL(in.URL)
		if err != nil || dest.Scheme != "https" {
			return hub.Invalid("HTTPS の接続先を指定してください")
		}
		payload, err := json.Marshal(in.Data)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, dest.String(), bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := s.outbound.Client.Do(req)
		if err != nil {
			return hub.Invalid("外部 API への接続に失敗しました")
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return hub.Invalid("外部 API が HTTP %d を返しました", res.StatusCode)
		}
		raw, err := hub.ReadBounded(res.Body, 256<<10)
		if err != nil {
			return err
		}
		var value any
		if len(raw) > 0 && json.Unmarshal(raw, &value) != nil {
			value = string(raw)
		}
		return ok(w, hub.Object{"status": res.StatusCode, "data": value})
	}))
	r.With(admin).Get("/webhooks", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.Webhooks(r.Context())
		if v == nil && e == nil {
			v = []hub.Webhook{}
		}
		return respond(w, v, e)
	}))
	r.With(admin).Post("/webhooks", body(func(w http.ResponseWriter, r *http.Request, in hub.Webhook) error {
		v, e := s.store.NewWebhook(r.Context(), s.outbound, user(r).Email, in)
		return created(w, v, e)
	}))
	r.With(admin).Delete("/webhooks/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		return empty(w, s.store.DeleteWebhook(r.Context(), user(r).Email, param(r, "id")))
	}))
	r.With(admin).Get("/webhook-deliveries", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.Deliveries(r.Context())
		if v == nil && e == nil {
			v = []hub.Delivery{}
		}
		return respond(w, v, e)
	}))
	r.With(admin).Get("/integrations/n8n", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.Settings(r.Context())
		return respond(w, v, e)
	}))
	r.With(admin).Put("/integrations/n8n", body(func(w http.ResponseWriter, r *http.Request, in hub.Settings) error {
		if in.N8NURL != "" {
			if _, err := s.outbound.URL(in.N8NURL); err != nil {
				return err
			}
		}
		return empty(w, s.store.SaveSettings(r.Context(), user(r).Email, in))
	}))
	r.With(admin).Post("/integrations/n8n/test", body(func(w http.ResponseWriter, r *http.Request, in n8nInput) error { return s.n8n(w, r, in, false) }))
	r.With(admin).Post("/integrations/n8n/workflows/{slug}", body(func(w http.ResponseWriter, r *http.Request, in n8nInput) error { return s.n8n(w, r, in, true) }))
}

type n8nInput struct {
	APIKey string `json:"apiKey"`
	hub.WorkflowOptions
}

func (s *server) n8n(w http.ResponseWriter, r *http.Request, in n8nInput, create bool) error {
	if in.APIKey == "" || len(in.APIKey) > 4096 {
		return hub.Invalid("n8n の API キーを入力してください")
	}
	settings, err := s.store.Settings(r.Context())
	if err != nil {
		return err
	}
	if settings.N8NURL == "" {
		return hub.Invalid("n8n の URL を保存してください")
	}
	destination, err := s.outbound.URL(settings.N8NURL)
	if err != nil {
		return err
	}
	destination.Path = "/api/v1/workflows"
	method := "GET"
	var workflow json.RawMessage
	if create {
		method = "POST"
		t, err := s.store.Template(r.Context(), param(r, "slug"))
		if err != nil {
			return err
		}
		in.HubURL = s.workflowOrigin(r, in.HubURL)
		workflow, err = t.WorkflowJSON(in.WorkflowOptions)
		if err != nil {
			return err
		}
	} else {
		destination.RawQuery = "limit=1"
	}
	req, err := http.NewRequestWithContext(r.Context(), method, destination.String(), bytes.NewReader(workflow))
	if err != nil {
		return err
	}
	req.Header.Set("X-N8N-API-KEY", in.APIKey)
	if create {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := s.outbound.Client.Do(req)
	if err != nil {
		return &hub.Error{Status: 502, Message: "n8n へ接続できません"}
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &hub.Error{Status: 502, Message: fmt.Sprintf("n8n が HTTP %d を返しました", res.StatusCode)}
	}
	if !create {
		return ok(w, hub.Object{"connected": true})
	}
	b, err := hub.ReadBounded(res.Body, 2<<20)
	if err != nil {
		return err
	}
	var result struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(b, &result); err != nil || result.ID == "" {
		return &hub.Error{Status: 502, Message: "n8n のワークフロー ID を読み取れません"}
	}
	return created(w, hub.Object{"id": result.ID, "url": settings.N8NURL + "/workflow/" + url.PathEscape(result.ID)}, nil)
}

func event(row sqlc.Outbox) hub.Event {
	return hub.Event{ID: row.ID, Type: row.Type, Collection: row.Collection, RecordID: row.RecordID, CreatedAt: row.CreatedAt.Time}
}

func cursor(raw string) (int64, error) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, hub.Invalid("イベントカーソルが無効です")
	}
	return v, nil
}

func (s *server) history(w http.ResponseWriter, r *http.Request) error {
	q := sqlc.New(s.store.Pool)
	items := []hub.Event{}
	var last int64
	var err error
	if raw := r.URL.Query().Get("after"); raw != "" {
		last, err = cursor(raw)
		if err != nil {
			return err
		}
		rows, err := q.EventsAfter(r.Context(), last)
		if err != nil {
			return err
		}
		for _, row := range rows {
			items = append(items, event(row))
			last = row.ID
		}
	} else {
		last, err = q.CurrentEventID(r.Context())
		if err != nil {
			return err
		}
	}
	return ok(w, hub.Object{"cursor": last, "events": items})
}

func (s *server) stream(w http.ResponseWriter, r *http.Request) error {
	ctl := http.NewResponseController(w)
	q := sqlc.New(s.store.Pool)
	var last int64
	var err error
	raw := r.Header.Get("Last-Event-ID")
	if raw == "" {
		raw = r.URL.Query().Get("after")
	}
	if raw != "" {
		last, err = cursor(raw)
	} else {
		last, err = q.CurrentEventID(r.Context())
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	if _, err = fmt.Fprintf(w, "id: %d\nevent: ready\ndata: {}\n\n", last); err != nil {
		return nil
	}
	if ctl.Flush() != nil {
		return nil
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-heartbeat.C:
			token, key := credentials(r)
			if _, err = s.store.Authenticate(r.Context(), token, key); err != nil {
				return nil
			}
			if _, err = fmt.Fprint(w, ": heartbeat\n\n"); err != nil || ctl.Flush() != nil {
				return nil
			}
		case <-tick.C:
			rows, err := q.EventsAfter(r.Context(), last)
			if err != nil {
				return nil
			}
			for _, row := range rows {
				b, _ := json.Marshal(event(row))
				if _, err = fmt.Fprintf(w, "id: %d\nevent: change\ndata: %s\n\n", row.ID, b); err != nil {
					return nil
				}
				last = row.ID
			}
			if len(rows) > 0 && ctl.Flush() != nil {
				return nil
			}
		}
	}
}
