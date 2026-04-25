package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratskevich/url-shortener/internal/model"
)

type URLRepository struct {
	db *pgxpool.Pool
}

func NewURLRepository(db *pgxpool.Pool) *URLRepository {
	return &URLRepository{db: db}
}

func (r *URLRepository) Create(ctx context.Context, userID int64, originalURL, shortCode, title string, expiresAt *time.Time) (*model.URL, error) {
	u := &model.URL{}
	err := r.db.QueryRow(ctx,
		`INSERT INTO urls (user_id, original_url, short_code, title, expires_at)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, user_id, original_url, short_code, title, clicks, created_at, expires_at`,
		userID, originalURL, shortCode, title, expiresAt,
	).Scan(&u.ID, &u.UserID, &u.OriginalURL, &u.ShortCode, &u.Title, &u.Clicks, &u.CreatedAt, &u.ExpiresAt)
	if err != nil {
		return nil, fmt.Errorf("create url: %w", err)
	}
	return u, nil
}

func (r *URLRepository) GetByCode(ctx context.Context, code string) (*model.URL, error) {
	u := &model.URL{}
	err := r.db.QueryRow(ctx,
		`SELECT id, user_id, original_url, short_code, title, clicks, created_at, expires_at
		 FROM urls
		 WHERE short_code = $1 AND (expires_at IS NULL OR expires_at > NOW())`,
		code,
	).Scan(&u.ID, &u.UserID, &u.OriginalURL, &u.ShortCode, &u.Title, &u.Clicks, &u.CreatedAt, &u.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get url by code: %w", err)
	}
	return u, nil
}

func (r *URLRepository) ListByUser(ctx context.Context, userID int64) ([]*model.URL, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, user_id, original_url, short_code, title, clicks, created_at, expires_at
		 FROM urls
		 WHERE user_id = $1
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list urls: %w", err)
	}
	defer rows.Close()

	var urls []*model.URL
	for rows.Next() {
		u := &model.URL{}
		if err := rows.Scan(&u.ID, &u.UserID, &u.OriginalURL, &u.ShortCode, &u.Title, &u.Clicks, &u.CreatedAt, &u.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scan url row: %w", err)
		}
		urls = append(urls, u)
	}
	return urls, rows.Err()
}

func (r *URLRepository) DeleteByCode(ctx context.Context, userID int64, code string) (bool, error) {
	tag, err := r.db.Exec(ctx,
		`DELETE FROM urls WHERE short_code = $1 AND user_id = $2`,
		code, userID,
	)
	if err != nil {
		return false, fmt.Errorf("delete url: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *URLRepository) IncrementClicks(ctx context.Context, urlID int64, ip, userAgent string) error {
	if _, err := r.db.Exec(ctx,
		`UPDATE urls SET clicks = clicks + 1 WHERE id = $1`,
		urlID,
	); err != nil {
		return fmt.Errorf("increment clicks: %w", err)
	}

	if _, err := r.db.Exec(ctx,
		`INSERT INTO clicks (url_id, ip, user_agent) VALUES ($1, $2, $3)`,
		urlID, ip, userAgent,
	); err != nil {
		return fmt.Errorf("insert click: %w", err)
	}
	return nil
}

func (r *URLRepository) GetStats(ctx context.Context, userID int64, code string) (*model.URL, []*model.Click, error) {
	u := &model.URL{}
	err := r.db.QueryRow(ctx,
		`SELECT id, user_id, original_url, short_code, title, clicks, created_at, expires_at
		 FROM urls WHERE short_code = $1 AND user_id = $2`,
		code, userID,
	).Scan(&u.ID, &u.UserID, &u.OriginalURL, &u.ShortCode, &u.Title, &u.Clicks, &u.CreatedAt, &u.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get url for stats: %w", err)
	}

	rows, err := r.db.Query(ctx,
		`SELECT id, url_id, ip, user_agent, created_at
		 FROM clicks
		 WHERE url_id = $1
		 ORDER BY created_at DESC
		 LIMIT 20`,
		u.ID,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("get clicks: %w", err)
	}
	defer rows.Close()

	var clicks []*model.Click
	for rows.Next() {
		c := &model.Click{}
		if err := rows.Scan(&c.ID, &c.URLID, &c.IP, &c.UserAgent, &c.CreatedAt); err != nil {
			return nil, nil, fmt.Errorf("scan click row: %w", err)
		}
		clicks = append(clicks, c)
	}
	return u, clicks, rows.Err()
}

func (r *URLRepository) CodeExists(ctx context.Context, code string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM urls WHERE short_code = $1)`,
		code,
	).Scan(&exists)
	return exists, err
}
