package httpapi

import (
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"information-hub/internal/hub"
)

func (s *server) fileRoutes(r chi.Router) {
	edit := role(false)
	r.With(edit).Post("/uploads/{id}", body(func(w http.ResponseWriter, r *http.Request, in struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}) error {
		out, err := s.store.StartUpload(r.Context(), user(r).ID, hub.File{ID: param(r, "id"), Name: in.Name, Size: in.Size})
		return respond(w, out, err)
	}))
	r.With(edit).Put("/uploads/{id}/{part}", handle(func(w http.ResponseWriter, r *http.Request) error {
		index, err := strconv.Atoi(param(r, "part"))
		if err != nil {
			return hub.Invalid("番号を指定してください")
		}
		data, err := hub.ReadBounded(r.Body, hub.PartSize)
		if err != nil {
			return err
		}
		return empty(w, s.store.PutPart(r.Context(), user(r).ID, param(r, "id"), index, r.URL.Query().Get("sha256"), data))
	}))
	r.With(edit).Post("/uploads/{id}/complete", handle(func(w http.ResponseWriter, r *http.Request) error {
		out, err := s.store.CompleteFile(r.Context(), user(r).ID, param(r, "id"))
		return respond(w, out, err)
	}))
	r.With(edit).Delete("/uploads/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		_, err := s.store.Pool.Exec(r.Context(), "DELETE FROM attachments WHERE id=$1 AND owner_id=$2 AND NOT complete", param(r, "id"), user(r).ID)
		return empty(w, err)
	}))
	r.Get("/files/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		f, reader, err := s.store.OpenFile(r.Context(), param(r, "id"))
		if err != nil {
			return err
		}
		disposition := "attachment"
		w.Header().Set("Content-Type", "application/octet-stream")
		if f.Image() && r.URL.Query().Get("preview") == "1" {
			disposition = "inline"
			w.Header().Set("Content-Type", f.Mime)
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}))
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, f.Name, time.Time{}, reader)
		return nil
	}))
}
