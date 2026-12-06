// Package sources fetches job postings from applicant tracking systems (ATS).
package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Source is one ATS. company is the display name; slug is the company's ID on that ATS.
type Source interface {
	Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error)
}

var (
	ErrBadSlug = errors.New("invalid company slug")
	// Slugs go into URL paths, so only plain identifiers are allowed (no "/", "..", "?" or "@").
	slugRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
)

// Client is a cautious HTTP client for untrusted third-party APIs.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	MaxBody   int64         // refuse responses larger than this
	Attempts  int           // total tries for 429 and 5xx responses
	Backoff   time.Duration // wait before retry n is Backoff * n²
}

func NewClient() *Client {
	return &Client{
		HTTP: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				if req.URL.Scheme != "https" {
					return errors.New("refusing redirect to non-https URL")
				}
				return nil
			},
		},
		UserAgent: "job-radar/1.0 (+https://github.com/Abdirahman-Maalim/job-radar)",
		MaxBody:   10 << 20, // 10 MB
		Attempts:  3,
		Backoff:   2 * time.Second,
	}
}

// GetJSON fetches rawURL and decodes its JSON body into dst, retrying on 429 and 5xx.
func (c *Client) GetJSON(ctx context.Context, rawURL string, dst any) error {
	var lastErr error
	for attempt := 0; attempt < c.Attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.Backoff * time.Duration(attempt*attempt)):
			}
		}
		retry, err := c.getOnce(ctx, rawURL, dst)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry {
			return err
		}
	}
	return lastErr
}

func (c *Client) getOnce(ctx context.Context, rawURL string, dst any) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return true, fmt.Errorf("status %d", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return false, fmt.Errorf("status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, c.MaxBody)).Decode(dst); err != nil {
		return false, fmt.Errorf("decode response: %w", err)
	}
	return false, nil
}
