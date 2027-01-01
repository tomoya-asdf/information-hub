package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"information-hub/internal/hub"
)

func (s *server) dataRoutes(r chi.Router) {
	edit := role(false)
	r.Get("/collections", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.Collections(r.Context())
		if v == nil && e == nil {
			v = []hub.Collection{}
		}
		return respond(w, v, e)
	}))
	r.With(edit).Post("/collections", body(func(w http.ResponseWriter, r *http.Request, in hub.CollectionInput) error {
		v, e := s.store.SaveCollection(r.Context(), user(r).Email, "", in)
		return created(w, v, e)
	}))
	r.Route("/collections/{collection}", func(r chi.Router) {
		r.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
			v, e := s.store.Collection(r.Context(), param(r, "collection"))
			return respond(w, v, e)
		}))
		r.With(edit).Put("/", body(func(w http.ResponseWriter, r *http.Request, in hub.CollectionInput) error {
			v, e := s.store.SaveCollection(r.Context(), user(r).Email, param(r, "collection"), in)
			return respond(w, v, e)
		}))
		r.With(edit).Delete("/", handle(func(w http.ResponseWriter, r *http.Request) error {
			return empty(w, s.store.DeleteCollection(r.Context(), user(r).Email, param(r, "collection")))
		}))
		r.Get("/versions", handle(func(w http.ResponseWriter, r *http.Request) error {
			v, e := s.store.Versions(r.Context(), param(r, "collection"))
			return respond(w, v, e)
		}))
		r.Get("/records", handle(func(w http.ResponseWriter, r *http.Request) error {
			limit, offset, err := pagination(r)
			if err != nil {
				return err
			}
			v, err := s.store.Query(r.Context(), hub.Query{Collection: param(r, "collection"), Limit: limit, Offset: offset, Text: r.URL.Query().Get("q")})
			return respond(w, v, err)
		}))
		r.With(edit).Post("/records", s.singleRecord("create", true))
		r.With(edit).Post("/upsert", s.singleRecord("upsert", false))
		r.With(edit).Post("/deduplicate", body(func(w http.ResponseWriter, r *http.Request, in hub.Deduplication) error {
			v, err := s.store.Deduplicate(r.Context(), user(r).Email, param(r, "collection"), in)
			return respond(w, v, err)
		}))
		r.With(edit).Post("/batch", body(func(w http.ResponseWriter, r *http.Request, in struct {
			Operations []hub.Operation `json:"operations"`
		}) error {
			v, e := s.store.Batch(r.Context(), user(r).Email, param(r, "collection"), in.Operations)
			return respond(w, v, e)
		}))
		r.Get("/records/{record}", handle(func(w http.ResponseWriter, r *http.Request) error {
			v, e := s.store.Record(r.Context(), param(r, "collection"), param(r, "record"))
			return respond(w, v, e)
		}))
		r.With(edit).Put("/records/{record}", s.singleRecord("update", false))
		r.With(edit).Delete("/records/{record}", handle(func(w http.ResponseWriter, r *http.Request) error {
			rev, err := unsigned(r.URL.Query().Get("revision"), 0)
			if err != nil {
				return err
			}
			_, err = s.store.Batch(r.Context(), user(r).Email, param(r, "collection"), []hub.Operation{{Action: "delete", RecordInput: hub.RecordInput{ID: param(r, "record"), Revision: rev}}})
			return empty(w, err)
		}))
	})
	r.Post("/evaluate", body(func(w http.ResponseWriter, r *http.Request, in hub.Evaluation) error {
		out, err := hub.Evaluate(r.Context(), in)
		return respond(w, out, err)
	}))
	r.Post("/collections/{collection}/calculate", body(func(w http.ResponseWriter, r *http.Request, in hub.RecordInput) error {
		c, err := s.store.Collection(r.Context(), param(r, "collection"))
		if err != nil {
			return err
		}
		out, err := hub.Calculate(r.Context(), c.Schema, in.Data, false)
		return respond(w, out, err)
	}))
	r.With(edit).Post("/transaction", body(func(w http.ResponseWriter, r *http.Request, in struct {
		Changes []hub.Change `json:"changes"`
	}) error {
		out, err := s.store.Transaction(r.Context(), user(r).Email, in.Changes)
		return respond(w, out, err)
	}))
	r.Post("/query", body(func(w http.ResponseWriter, r *http.Request, in hub.Query) error {
		v, e := s.store.Query(r.Context(), in)
		return respond(w, v, e)
	}))
	r.Get("/search", handle(func(w http.ResponseWriter, r *http.Request) error {
		limit, offset, err := pagination(r)
		if err != nil {
			return err
		}
		v, e := s.store.Search(r.Context(), r.URL.Query().Get("q"), limit, offset)
		return respond(w, v, e)
	}))
}

func (s *server) singleRecord(action string, create bool) http.HandlerFunc {
	return body(func(w http.ResponseWriter, r *http.Request, in hub.RecordInput) error {
		if action == "update" {
			in.ID = param(r, "record")
		}
		v, e := s.store.Batch(r.Context(), user(r).Email, param(r, "collection"), []hub.Operation{{Action: action, RecordInput: in}})
		if e != nil {
			return e
		}
		if create {
			return created(w, v[0], nil)
		}
		return ok(w, v[0])
	})
}

func unsigned(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, hub.Invalid("負でない整数を指定してください")
	}
	return n, nil
}
func pagination(r *http.Request) (int, int, error) {
	q := r.URL.Query()
	limit, err := unsigned(q.Get("limit"), 100)
	if err != nil {
		return 0, 0, err
	}
	if limit < 1 || limit > 500 {
		return 0, 0, hub.Invalid("limit は 1〜500 の範囲で指定してください")
	}
	offset, err := unsigned(q.Get("offset"), 0)
	return limit, offset, err
}

func (s *server) resourceRoutes(r chi.Router) {
	edit, admin := role(false), role(true)
	r.With(edit).Put("/order/{kind}", body(func(w http.ResponseWriter, r *http.Request, in struct {
		Slugs []string `json:"slugs"`
	}) error {
		return empty(w, s.store.Reorder(r.Context(), user(r).Email, param(r, "kind"), in.Slugs))
	}))
	r.Get("/pages", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.Pages(r.Context())
		if v == nil && e == nil {
			v = []hub.Page{}
		}
		return respond(w, v, e)
	}))
	r.With(edit).Put("/pages/{slug}", saveResource[hub.Page](s, "pages"))
	r.With(edit).Delete("/pages/{slug}", s.deleteResource("pages"))
	r.Get("/queries", handle(func(w http.ResponseWriter, r *http.Request) error {
		v, e := s.store.Queries(r.Context())
		if v == nil && e == nil {
			v = []hub.SavedQuery{}
		}
		return respond(w, v, e)
	}))
	r.With(edit).Post("/queries/{slug}/apply", body(func(w http.ResponseWriter, r *http.Request, in hub.ApplyOptions) error {
		if in.Action == "" {
			return hub.Invalid("操作の種類が必要です")
		}
		out, err := s.store.ApplyQuery(r.Context(), user(r).Email, param(r, "slug"), in, nil)
		return respond(w, out, err)
	}))
	r.Post("/queries/{slug}/run", handle(func(w http.ResponseWriter, r *http.Request) error {
		q, e := s.store.SavedQuery(r.Context(), param(r, "slug"))
		if e != nil {
			return e
		}
		if r.ContentLength != 0 {
			var in struct {
				Params hub.Object `json:"params"`
			}
			if err := decode(w, r, &in); err != nil {
				return err
			}
			if in.Params != nil {
				q.Query.Params = in.Params
			}
		}
		v, e := s.store.Query(r.Context(), q.Query)
		return respond(w, v, e)
	}))
	r.With(edit).Put("/queries/{slug}", saveResource[hub.SavedQuery](s, "queries"))
	r.With(edit).Delete("/queries/{slug}", s.deleteResource("queries"))
	r.Get("/templates", handle(func(w http.ResponseWriter, r *http.Request) error {
		templates, err := s.store.Templates(r.Context())
		if err != nil {
			return err
		}
		type templateResponse struct {
			hub.Template
			ShortcutLinks *IPhoneShortcutLinks `json:"shortcutLinks,omitempty"`
		}
		result := make([]templateResponse, len(templates))
		for i, template := range templates {
			result[i].Template = template
			if template.Slug == "iphone-events" && s.config.IPhoneShortcuts != (IPhoneShortcutLinks{}) {
				result[i].ShortcutLinks = &s.config.IPhoneShortcuts
			}
		}
		return ok(w, result)
	}))
	r.With(edit).Put("/templates/{slug}", saveResource[hub.Template](s, "templates"))
	r.With(edit).Delete("/templates/{slug}", s.deleteResource("templates"))
	r.With(edit).Post("/templates/{slug}/install", handle(func(w http.ResponseWriter, r *http.Request) error {
		t, e := s.store.Template(r.Context(), param(r, "slug"))
		if e != nil {
			return e
		}
		return empty(w, s.store.Import(r.Context(), user(r).Email, t.Bundle, false))
	}))
	r.Get("/templates/{slug}/workflow", handle(func(w http.ResponseWriter, r *http.Request) error {
		t, e := s.store.Template(r.Context(), param(r, "slug"))
		if e != nil {
			return e
		}
		query := r.URL.Query()
		options := hub.WorkflowOptions{
			HubURL: s.workflowOrigin(r, query.Get("hubUrl")), SourceURL: query.Get("sourceUrl"), MailSource: query.Get("mailSource"),
		}
		if raw := query.Get("intervalMinutes"); raw != "" {
			minutes, err := strconv.Atoi(raw)
			if err != nil {
				return hub.Invalid("実行間隔は 1〜59 分で指定してください")
			}
			options.IntervalMinutes = &minutes
		}
		workflow, e := t.WorkflowJSON(options)
		if e != nil {
			return e
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+t.Slug+`-n8n.json"`)
		return ok(w, workflow)
	}))
	r.With(admin).Get("/export", handle(func(w http.ResponseWriter, r *http.Request) error {
		b, e := s.store.Export(r.Context(), r.URL.Query().Get("data") == "true", r.URL.Query()["section"])
		if e != nil {
			return e
		}
		raw, err := json.Marshal(b)
		if err != nil {
			return err
		}
		if len(raw) > bundleMaxBytes {
			return &hub.Error{Status: 413, Message: "Export が32 MiBを超えています。全件の移行には PostgreSQL バックアップを使用してください"}
		}
		w.Header().Set("Content-Disposition", `attachment; filename="information-hub.json"`)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(raw)
		return nil
	}))
	r.With(admin).Post("/import", body(func(w http.ResponseWriter, r *http.Request, in hub.Bundle) error {
		return empty(w, s.store.Import(r.Context(), user(r).Email, in, r.URL.Query().Get("replace") == "true"))
	}))
}

func saveResource[T any](s *server, kind string) http.HandlerFunc {
	return body(func(w http.ResponseWriter, r *http.Request, in T) error {
		return empty(w, s.store.SaveResource(r.Context(), user(r).Email, kind, param(r, "slug"), in))
	})
}
func (s *server) deleteResource(kind string) http.HandlerFunc {
	return handle(func(w http.ResponseWriter, r *http.Request) error {
		return empty(w, s.store.DeleteResource(r.Context(), user(r).Email, kind, param(r, "slug")))
	})
}
