// Package sources fetches job postings from applicant tracking systems (ATS).
package sources

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Source is one ATS. company is the display name; slug is the company's ID on that ATS.
type Source interface {
	Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error)
}

var (
	ErrBadSlug = errors.New("invalid company slug")
	// ErrNotJSON means the server answered 200 with something other than the expected
	// JSON, such as a marketing page that an unknown subdomain redirects to. Discovery
	// treats it as "no board here"; for a known company it is reported like any error.
	ErrNotJSON = errors.New("response is not the expected JSON")
	// Slugs go into URL paths, so only plain identifiers are allowed (no "/", "..", "?" or "@").
	slugRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)

	// Ranges that are never the public internet but that Go's helpers don't all cover.
	blockedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, also used by Tailscale
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can reach internal IPv4
	}
)

// StatusError is a response with an unexpected HTTP status. Callers use errors.As to
// tell "this board doesn't exist" (404) from "try again later" (429, 5xx).
type StatusError struct {
	Code       int
	RetryAfter time.Duration // from the Retry-After header on 429/503; 0 if absent
}

// maxRetryAfter caps how long we honour a server's Retry-After, so a hostile or broken
// server can't park a worker for hours.
const maxRetryAfter = 60 * time.Second

func (e *StatusError) Error() string { return fmt.Sprintf("status %d", e.Code) }

// Client is a cautious HTTP client for untrusted third-party APIs.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	MaxBody   int64         // refuse responses larger than this
	Attempts  int           // total tries for 429 and 5xx responses
	Backoff   time.Duration // wait before retry n is Backoff * n²
}

// NewClient returns a client that can only reach public internet addresses on ports 80/443.
func NewClient() *Client { return newClient(false) }

// newClient with allowPrivate=true is for tests against local fake servers only.
func newClient(allowPrivate bool) *Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !allowPrivate {
		dialer.Control = publicOnly
	}
	transport := &http.Transport{
		Proxy:                 nil, // ignore proxy env vars: they could route requests around the checks
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
	}
	return &Client{
		HTTP: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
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

// publicOnly runs after DNS lookup, right before each connection (including redirects),
// so a hostname that resolves to an internal address is refused too — this also defeats
// DNS-rebinding tricks. It protects the cloud metadata service (169.254.169.254), the
// database, the cluster network and Tailscale from server-side request forgery (SSRF).
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if port != "443" && port != "80" {
		return fmt.Errorf("blocked port %s", port)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return fmt.Errorf("blocked non-public address %s", ip)
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return fmt.Errorf("blocked non-public address %s", ip)
		}
	}
	return nil
}

// GetJSON fetches rawURL and decodes its JSON body into dst, retrying on 429 and 5xx.
func (c *Client) GetJSON(ctx context.Context, rawURL string, dst any) error {
	var lastErr error
	for attempt := 0; attempt < c.Attempts; attempt++ {
		if attempt > 0 {
			wait := c.Backoff * time.Duration(attempt*attempt)
			// When the server says how long to wait, wait that long (capped).
			var se *StatusError
			if errors.As(lastErr, &se) && se.RetryAfter > wait {
				wait = min(se.RetryAfter, maxRetryAfter)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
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
		return true, &StatusError{Code: resp.StatusCode, RetryAfter: retryAfter(resp.Header.Get("Retry-After"), time.Now())}
	case resp.StatusCode != http.StatusOK:
		return false, &StatusError{Code: resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, c.MaxBody)).Decode(dst); err != nil {
		return false, fmt.Errorf("%w: %v", ErrNotJSON, err)
	}
	return false, nil
}

// GetPage fetches a web page once (no retries) and returns at most maxBytes of its body.
// Discovery uses it to read companies' careers pages. It goes through the same
// public-only dialer as every API call, so a page can't be used to reach internal hosts.
func (c *Client) GetPage(ctx context.Context, rawURL string, maxBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return "", &StatusError{Code: resp.StatusCode}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// retryAfter parses a Retry-After header: either seconds ("30") or an HTTP date.
func retryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if secs <= 0 {
			return 0
		}
		return min(time.Duration(secs)*time.Second, maxRetryAfter)
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return min(t.Sub(now), maxRetryAfter)
	}
	return 0
}
