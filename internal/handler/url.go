package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pratskevich/url-shortener/internal/middleware"
	"github.com/pratskevich/url-shortener/internal/model"
	"github.com/pratskevich/url-shortener/internal/service"
)

type URLHandler struct {
	urls *service.URLService
}

func NewURLHandler(urls *service.URLService) *URLHandler {
	return &URLHandler{urls: urls}
}

func (h *URLHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	var input struct {
		URL        string  `json:"url"`
		Title      string  `json:"title"`
		CustomCode string  `json:"custom_code"`
		ExpiresAt  *string `json:"expires_at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if input.URL == "" {
		writeError(w, http.StatusBadRequest, "url is required")
		return
	}

	svcInput := service.CreateURLInput{
		OriginalURL: input.URL,
		Title:       input.Title,
		CustomCode:  input.CustomCode,
	}
	if input.ExpiresAt != nil {
		t, err := time.Parse(time.RFC3339, *input.ExpiresAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "expires_at must be RFC3339 format (e.g. 2025-12-31T23:59:59Z)")
			return
		}
		svcInput.ExpiresAt = &t
	}

	url, err := h.urls.Create(r.Context(), userID, svcInput)
	if err != nil {
		if err.Error() == "short code already taken" {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create short url")
		return
	}

	writeJSON(w, http.StatusCreated, envelope{
		"url":        url,
		"short_link": h.urls.ShortLink(url.ShortCode),
	})
}

func (h *URLHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	urls, err := h.urls.List(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list urls")
		return
	}

	type urlResponse struct {
		*model.URL
		ShortLink string `json:"short_link"`
	}

	resp := make([]urlResponse, len(urls))
	for i, u := range urls {
		resp[i] = urlResponse{
			URL:       u,
			ShortLink: h.urls.ShortLink(u.ShortCode),
		}
	}

	writeJSON(w, http.StatusOK, envelope{"urls": resp})
}

func (h *URLHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	code := chi.URLParam(r, "code")

	if err := h.urls.Delete(r.Context(), userID, code); err != nil {
		if errors.Is(err, service.ErrURLNotFound) {
			writeError(w, http.StatusNotFound, "url not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete url")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *URLHandler) Stats(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	code := chi.URLParam(r, "code")

	url, clicks, err := h.urls.Stats(r.Context(), userID, code)
	if errors.Is(err, service.ErrURLNotFound) {
		writeError(w, http.StatusNotFound, "url not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get stats")
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"url":    url,
		"clicks": clicks,
	})
}

func (h *URLHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	url, err := h.urls.Resolve(r.Context(), code)
	if errors.Is(err, service.ErrURLNotFound) {
		writeError(w, http.StatusNotFound, "short url not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.urls.RecordClick(url.ID, r.RemoteAddr, r.UserAgent())
	http.Redirect(w, r, url.OriginalURL, http.StatusMovedPermanently)
}
