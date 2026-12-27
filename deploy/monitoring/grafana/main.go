// Command grafana writes job-radar's alerts and dashboard to Grafana Cloud. The files here are
// the only place to change them: Grafana shows the alerts as read-only.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	folderUID    = "job-radar"
	contactPoint = "job-radar email"
	contactUID   = "job-radar-email"
)

func main() {
	test := flag.Bool("test", false, "also add an alert that fires at once, to test the emails")
	flag.Parse()
	if err := run(*test); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(test bool) error {
	base, err := grafanaURL(os.Getenv("GRAFANA_URL"))
	if err != nil {
		return err
	}
	token, email := os.Getenv("GRAFANA_ADMIN_TOKEN"), os.Getenv("ALERT_EMAIL")
	if token == "" {
		return errors.New("GRAFANA_ADMIN_TOKEN is not set in .env")
	}
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		return errors.New("ALERT_EMAIL in .env must be one email address")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c := client{base: base, token: token, http: &http.Client{
		Timeout: 30 * time.Second,
		// A redirect would mean a wrong address; the token goes nowhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	return c.install(ctx, email, test, os.Stdout)
}

// grafanaURL accepts only a Grafana Cloud address, because the token is sent there.
func grafanaURL(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Host, ".grafana.net") || strings.Trim(u.Path, "/") != "" {
		return "", errors.New("GRAFANA_URL in .env must look like https://NAME.grafana.net")
	}
	return "https://" + u.Host, nil
}

type client struct {
	base, token string
	http        *http.Client
}

func (c client) install(ctx context.Context, email string, test bool, out io.Writer) error {
	uids, err := c.dataSources(ctx)
	if err != nil {
		return err
	}

	switch err := c.do(ctx, http.MethodGet, "/api/folders/"+folderUID, nil, nil); {
	case isNotFound(err):
		if err := c.do(ctx, http.MethodPost, "/api/folders", object{"uid": folderUID, "title": "job-radar"}, nil); err != nil {
			return err
		}
	case err != nil:
		return err
	}

	const contacts = "/api/v1/provisioning/contact-points"
	contact := object{
		"uid": contactUID, "name": contactPoint, "type": "email",
		"settings": object{"addresses": email, "singleEmail": true},
	}
	err = c.do(ctx, http.MethodPut, contacts+"/"+contactUID, contact, nil)
	if isNotFound(err) {
		err = c.do(ctx, http.MethodPost, contacts, contact, nil)
	}
	if err != nil {
		return err
	}

	count := 0
	for _, g := range groups {
		if err := c.do(ctx, http.MethodPut, groupPath(g), ruleGroup(g, uids), nil); err != nil {
			return err
		}
		count += len(g.Alerts)
	}
	_, _ = fmt.Fprintf(out, "%d alerts installed, sent by email\n", count)

	if test {
		if err := c.do(ctx, http.MethodPut, groupPath(testGroup), ruleGroup(testGroup, uids), nil); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(out, "Test alert added: an email should arrive within 5 minutes. Then run: make grafana")
	} else if err := c.do(ctx, http.MethodDelete, groupPath(testGroup), nil, nil); err != nil && !isNotFound(err) {
		return err
	}

	var saved struct {
		URL string `json:"url"`
	}
	err = c.do(ctx, http.MethodPost, "/api/dashboards/db",
		object{"dashboard": dashboard(uids), "folderUid": folderUID, "overwrite": true}, &saved)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Dashboard: %s%s\n", c.base, saved.URL)
	return nil
}

func groupPath(g group) string {
	return "/api/v1/provisioning/folder/" + folderUID + "/rule-groups/" + g.Name
}

// dataSources finds the two that Grafana Cloud creates with every account.
func (c client) dataSources(ctx context.Context) (map[source]string, error) {
	var list []struct {
		UID  string `json:"uid"`
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/datasources", nil, &list); err != nil {
		return nil, err
	}
	uids := map[source]string{}
	for _, d := range list {
		switch {
		case d.Type == "prometheus" && strings.HasSuffix(d.Name, "-prom"):
			uids[metrics] = d.UID
		case d.Type == "loki" && strings.HasSuffix(d.Name, "-logs"):
			uids[logs] = d.UID
		}
	}
	if len(uids) != 2 {
		return nil, fmt.Errorf("expected Grafana Cloud's metrics (-prom) and logs (-logs) data sources, found %v", list)
	}
	return uids, nil
}

type statusError struct {
	call, body string
	code       int
}

func (e *statusError) Error() string {
	hint := ""
	switch {
	case e.code == http.StatusUnauthorized:
		hint = " (the token is wrong or has expired: make a new one)"
	case e.code == http.StatusForbidden:
		hint = " (the token's service account needs the Admin role)"
	case e.code >= 500:
		hint = " (if Grafana was asleep, open it in the browser and try again)"
	}
	return fmt.Sprintf("%s: %d%s: %.500s", e.call, e.code, hint, e.body)
}

func isNotFound(err error) bool {
	var e *statusError
	return errors.As(err, &e) && e.code == http.StatusNotFound
}

func (c client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req) // #nosec G704 -- grafanaURL allows only Grafana Cloud's own addresses
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return &statusError{call: method + " " + path, code: resp.StatusCode, body: string(b)}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}
