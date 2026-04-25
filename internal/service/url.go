package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/pratskevich/url-shortener/internal/model"
	"github.com/pratskevich/url-shortener/internal/repository/postgres"
)

var ErrURLNotFound = errors.New("url not found")

type URLService struct {
	urls    *postgres.URLRepository
	cache   *redis.Client
	baseURL string
}

func NewURLService(urls *postgres.URLRepository, cache *redis.Client, baseURL string) *URLService {
	return &URLService{urls: urls, cache: cache, baseURL: baseURL}
}

type CreateURLInput struct {
	OriginalURL string
	Title       string
	CustomCode  string
	ExpiresAt   *time.Time
}

func (s *URLService) Create(ctx context.Context, userID int64, input CreateURLInput) (*model.URL, error) {
	code := input.CustomCode
	if code == "" {
		var err error
		code, err = s.generateUniqueCode(ctx)
		if err != nil {
			return nil, err
		}
	} else {
		exists, err := s.urls.CodeExists(ctx, code)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, errors.New("short code already taken")
		}
	}

	return s.urls.Create(ctx, userID, input.OriginalURL, code, input.Title, input.ExpiresAt)
}

func (s *URLService) Resolve(ctx context.Context, code string) (*model.URL, error) {
	cached, err := s.cache.Get(ctx, cacheKey(code)).Result()
	if err == nil {
		// Cache hit: return a lightweight struct. The real URL is all we need for a redirect.
		return &model.URL{OriginalURL: cached}, nil
	}

	u, err := s.urls.GetByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrURLNotFound
	}

	ttl := 24 * time.Hour
	if u.ExpiresAt != nil {
		ttl = time.Until(*u.ExpiresAt)
	}
	// Cache original URL; ignore error (best-effort).
	s.cache.Set(ctx, cacheKey(code), u.OriginalURL, ttl)

	return u, nil
}

// RecordClick records a click asynchronously so the redirect is not delayed.
func (s *URLService) RecordClick(urlID int64, ip, userAgent string) {
	go func() {
		if err := s.urls.IncrementClicks(context.Background(), urlID, ip, userAgent); err != nil {
			// Non-critical: analytics failure should not affect the user.
			_ = err
		}
	}()
}

func (s *URLService) List(ctx context.Context, userID int64) ([]*model.URL, error) {
	return s.urls.ListByUser(ctx, userID)
}

func (s *URLService) Delete(ctx context.Context, userID int64, code string) error {
	deleted, err := s.urls.DeleteByCode(ctx, userID, code)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrURLNotFound
	}
	s.cache.Del(ctx, cacheKey(code))
	return nil
}

func (s *URLService) Stats(ctx context.Context, userID int64, code string) (*model.URL, []*model.Click, error) {
	u, clicks, err := s.urls.GetStats(ctx, userID, code)
	if err != nil {
		return nil, nil, err
	}
	if u == nil {
		return nil, nil, ErrURLNotFound
	}
	return u, clicks, nil
}

func (s *URLService) ShortLink(code string) string {
	return s.baseURL + "/" + code
}

func (s *URLService) generateUniqueCode(ctx context.Context) (string, error) {
	for range 5 {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return "", fmt.Errorf("generate random bytes: %w", err)
		}
		// 8 URL-safe characters from 6 random bytes.
		code := base64.RawURLEncoding.EncodeToString(b)

		exists, err := s.urls.CodeExists(ctx, code)
		if err != nil {
			return "", err
		}
		if !exists {
			return code, nil
		}
	}
	return "", errors.New("failed to generate a unique short code, try again")
}

func cacheKey(code string) string {
	return "url:" + code
}
