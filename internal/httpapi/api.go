package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"information-hub/api"
	"information-hub/internal/db/sqlc"
	"information-hub/internal/hub"
)

const sessionName = "hub_session"
const bundleMaxBytes = 32 << 20

type Config struct {
	BootstrapToken     string
	BootstrapTokenFile string
	SecureCookies      bool
	PublicOrigin       string
	IPhoneShortcuts    IPhoneShortcutLinks
}

type IPhoneShortcutLinks struct {
	Direct string `json:"direct,omitempty"`
	N8N    string `json:"n8n,omitempty"`
}

type server struct {
	store    *hub.Store
	mcp      *mcpState
	outbound *hub.Outbound
	config   Config
	authMu   sync.Mutex
	attempts map[string][]time.Time
}

type responder func(http.ResponseWriter, *http.Request) error
type contextKey int

const principalKey contextKey = 0

var iCloudShortcutPath = regexp.MustCompile(`^/shortcuts/[A-Za-z0-9_-]{1,128}$`)

func iCloudShortcutURL(value, setting string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.User != nil ||
		(!strings.EqualFold(u.Host, "www.icloud.com") && !strings.EqualFold(u.Host, "icloud.com")) ||
		!iCloudShortcutPath.MatchString(strings.TrimSuffix(u.EscapedPath(), "/")) {
		slog.Warn("invalid iCloud shortcut link", "setting", setting)
		return ""
	}
	return "https://www.icloud.com" + strings.TrimSuffix(u.EscapedPath(), "/")
}

func New(store *hub.Store, outbound *hub.Outbound, config Config) http.Handler {
	config.IPhoneShortcuts.Direct = iCloudShortcutURL(config.IPhoneShortcuts.Direct, "HUB_IPHONE_SHORTCUT_DIRECT_URL")
	config.IPhoneShortcuts.N8N = iCloudShortcutURL(config.IPhoneShortcuts.N8N, "HUB_IPHONE_SHORTCUT_N8N_URL")
	store.Outbound = outbound
	s := &server{store: store, outbound: outbound, config: config, attempts: make(map[string][]time.Time)}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer, security)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		write(w, 404, hub.Object{"error": "エンドポイントが見つかりません"})
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		write(w, 405, hub.Object{"error": "このメソッドは使用できません"})
	})
	r.Handle("/mcp", s.mcpHandler())
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(s.sameOrigin)
		r.Get("/health", handle(func(w http.ResponseWriter, r *http.Request) error {
			if err := store.Pool.Ping(r.Context()); err != nil {
				return &hub.Error{Status: 503, Message: "データベースに接続できません"}
			}
			return ok(w, hub.Object{"status": "ok"})
		}))
		r.Get("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
			w.Write(api.OpenAPI)
		})
		r.Get("/setup", handle(func(w http.ResponseWriter, r *http.Request) error {
			configured, err := sqlc.New(store.Pool).Configured(r.Context())
			return respond(w, hub.Object{"configured": configured}, err)
		}))
		r.With(s.limitAuth).Post("/setup", handle(s.setup))
		r.With(s.limitAuth).Post("/login", handle(s.login))
		r.Group(func(r chi.Router) {
			r.Use(s.authorize)
			r.Get("/me", handle(func(w http.ResponseWriter, r *http.Request) error { return ok(w, user(r)) }))
			r.With(sessionOnly).Post("/logout", handle(s.logout))
			s.fileRoutes(r)
			r.Get("/sources", handle(func(w http.ResponseWriter, r *http.Request) error {
				out, err := store.Sources(r.Context())
				return respond(w, out, err)
			}))
			r.With(role(true), sessionOnly).Put("/sources/{slug}", body(func(w http.ResponseWriter, r *http.Request, in hub.Source) error {
				in.Slug = param(r, "slug")
				return empty(w, store.ChangeSource(r.Context(), user(r).Email, in, false))
			}))
			r.With(role(true), sessionOnly).Delete("/sources/{slug}", handle(func(w http.ResponseWriter, r *http.Request) error {
				return empty(w, store.ChangeSource(r.Context(), user(r).Email, hub.Source{Slug: param(r, "slug")}, true))
			}))
			s.dataRoutes(r)
			s.resourceRoutes(r)
			s.adminRoutes(r)
			r.With(role(true), sessionOnly).Group(s.mcpAdmin)
			r.Get("/events", handle(s.stream))
			r.Get("/events/history", handle(s.history))
		})
	})
	return r
}

func security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && r.Method != "GET" && r.Method != "HEAD" {
			u, err := url.Parse(origin)
			if err != nil || (s.config.PublicOrigin != "" && origin != s.config.PublicOrigin) || (s.config.PublicOrigin == "" && !strings.EqualFold(u.Host, r.Host)) {
				failure(w, r, &hub.Error{Status: 403, Message: "リクエストのオリジンが一致しません"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) workflowOrigin(r *http.Request, override string) string {
	if override != "" {
		return override
	}
	if s.config.PublicOrigin != "" {
		return s.config.PublicOrigin
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: r.Host}).String()
}

func (s *server) limitAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		s.authMu.Lock()
		now := time.Now()
		for h, entries := range s.attempts {
			for len(entries) > 0 && now.Sub(entries[0]) > time.Minute {
				entries = entries[1:]
			}
			if len(entries) == 0 {
				delete(s.attempts, h)
			} else {
				s.attempts[h] = entries
			}
		}
		if len(s.attempts[host]) >= 20 || len(s.attempts) >= 10000 {
			s.authMu.Unlock()
			w.Header().Set("Retry-After", "60")
			failure(w, r, &hub.Error{Status: 429, Message: "時間をおいて再度お試しください"})
			return
		}
		s.attempts[host] = append(s.attempts[host], now)
		s.authMu.Unlock()
		next.ServeHTTP(w, r)
	})
}

func credentials(r *http.Request) (string, bool) {
	if header := r.Header.Get("Authorization"); header != "" {
		if method, token, ok := strings.Cut(header, " "); ok && strings.EqualFold(method, "Bearer") {
			return token, true
		}
		return "", true
	}
	if cookie, err := r.Cookie(sessionName); err == nil {
		return cookie.Value, false
	}
	return "", false
}

func (s *server) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, key := credentials(r)
		u, err := s.store.Authenticate(r.Context(), token, key)
		if err != nil {
			failure(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, u)))
	})
}
func user(r *http.Request) hub.User { return r.Context().Value(principalKey).(hub.User) }

func role(admin bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := user(r)
			if u.Role != "admin" && (admin || u.Role != "editor") {
				failure(w, r, &hub.Error{Status: 403, Message: "この操作を行う権限がありません"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
func sessionOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, key := credentials(r); key {
			failure(w, r, &hub.Error{Status: 403, Message: "ユーザーセッションが必要です"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handle(fn responder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			failure(w, r, err)
		}
	}
}
func body[T any](fn func(http.ResponseWriter, *http.Request, T) error) http.HandlerFunc {
	return handle(func(w http.ResponseWriter, r *http.Request) error {
		var in T
		if err := decode(w, r, &in); err != nil {
			return err
		}
		return fn(w, r, in)
	})
}

func decode(w http.ResponseWriter, r *http.Request, out any) error {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		return &hub.Error{Status: 415, Message: "Content-Type に application/json を指定してください"}
	}
	limit := int64(2 << 20)
	if r.URL.Path == "/api/v1/import" {
		limit = bundleMaxBytes
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return decodeError(err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return hub.Invalid("JSON 値は 1 個だけ指定してください")
		}
		return decodeError(err)
	}
	return nil
}

func decodeError(err error) error {
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		return &hub.Error{Status: 413, Message: "リクエストが上限サイズを超えています"}
	}
	return hub.Invalid("JSON を確認してください: %s", err)
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("write response", "error", err)
	}
}
func ok(w http.ResponseWriter, v any) error { write(w, 200, v); return nil }
func respond(w http.ResponseWriter, v any, err error) error {
	if err != nil {
		return err
	}
	return ok(w, v)
}
func created(w http.ResponseWriter, v any, err error) error {
	if err != nil {
		return err
	}
	write(w, 201, v)
	return nil
}
func empty(w http.ResponseWriter, err error) error {
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
func failure(w http.ResponseWriter, r *http.Request, err error) {
	problem := hub.PublicError(err)
	if problem.Status >= 500 {
		slog.Error("API request", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	write(w, problem.Status, hub.Object{"error": problem.Message})
}

func param(r *http.Request, name string) string { return chi.URLParam(r, name) }

func (s *server) setSession(w http.ResponseWriter, token string, age int) {
	http.SetCookie(w, &http.Cookie{Name: sessionName, Value: token, Path: "/", HttpOnly: true, Secure: s.config.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: age})
}

func (s *server) setup(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		hub.UserInput
		Token string `json:"token"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if s.config.BootstrapToken == "" || !hub.EqualSecret(s.config.BootstrapToken, in.Token) {
		return &hub.Error{Status: 403, Message: "初回設定トークンを確認してください"}
	}
	u, err := s.store.NewUser(r.Context(), "", in.UserInput, true)
	if err != nil {
		return err
	}
	if path := s.config.BootstrapTokenFile; path != "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("could not remove initial setup token file", "error", err)
		}
	}
	token, err := s.store.Session(r.Context(), u.ID)
	if err != nil {
		return err
	}
	s.setSession(w, token, int(hub.SessionLifetime.Seconds()))
	return created(w, u, nil)
}
func (s *server) login(w http.ResponseWriter, r *http.Request) error {
	var in hub.UserInput
	if err := decode(w, r, &in); err != nil {
		return err
	}
	u, token, err := s.store.Login(r.Context(), in)
	if err != nil {
		return err
	}
	s.setSession(w, token, int(hub.SessionLifetime.Seconds()))
	return ok(w, u)
}
func (s *server) logout(w http.ResponseWriter, r *http.Request) error {
	token, _ := credentials(r)
	if err := s.store.Logout(r.Context(), token); err != nil {
		return err
	}
	s.setSession(w, "", -1)
	return empty(w, nil)
}
