package main

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const root = "../../../"

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func allAlerts() []alert {
	var all []alert
	for _, g := range groups {
		all = append(all, g.Alerts...)
	}
	return all
}

func TestEveryAlertHasARunbook(t *testing.T) {
	text := "\n" + read(t, root+"docs/runbooks.md")
	seen := map[string]bool{}
	for _, a := range allAlerts() {
		if !strings.Contains(text, "\n## "+a.Title+"\n") {
			t.Errorf("docs/runbooks.md has no heading %q", a.Title)
		}
		if seen[a.ID] || seen[a.Title] || len("jr-"+a.ID) > 40 {
			t.Errorf("%s: the ID and title must be unique, the ID at most 37 characters", a.ID)
		}
		seen[a.ID], seen[a.Title] = true, true
	}
	if got := len(regexp.MustCompile(`(?m)^## `).FindAllString(text, -1)); got != len(allAlerts()) {
		t.Errorf("docs/runbooks.md has %d headings for %d alerts", got, len(allAlerts()))
	}
}

// A metric the collector doesn't send would leave its alert silent for ever.
func TestQueriesUseOnlyMetricsThatAreSent(t *testing.T) {
	m := regexp.MustCompile(`regex\s+= "(up\|.+)"`).FindStringSubmatch(read(t, "../config.alloy"))
	if m == nil {
		t.Fatal("the list of metrics is not in config.alloy")
	}
	sent := regexp.MustCompile("^(" + m[1] + ")$")
	name := regexp.MustCompile(`\b(?:up|(?:machine|container|argocd|cnpg|barman)_\w+)\b`)
	check := func(where, query string) {
		for _, metric := range name.FindAllString(query, -1) {
			if !sent.MatchString(metric) {
				t.Errorf("%s: %s is not in config.alloy", where, metric)
			}
		}
	}
	for _, a := range allAlerts() {
		if a.Source == metrics {
			check(a.ID, a.Query)
		}
	}
	for _, p := range panels {
		for _, q := range p.queries {
			if p.source == metrics {
				check(p.title, q.expr)
			}
		}
	}
}

// Rewording a log message must not silence the alert that looks for it.
func TestQueriesLookForMessagesThatExist(t *testing.T) {
	var code strings.Builder
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(root+dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				code.WriteString(read(t, path))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	code.WriteString(read(t, root+"deploy/k8s/base/b2.sh"))
	fromKubernetes := []string{"BackOff", "BackoffLimitExceeded", "dump-"}
	filter := regexp.MustCompile(`(?:\|=|\|~|!=) "([a-zA-Z][^"\\]+)"`)
	checked := 0
	check := func(where, query string) {
		for _, m := range filter.FindAllStringSubmatch(query, -1) {
			for text := range strings.SplitSeq(m[1], "|") {
				checked++
				if !slices.Contains(fromKubernetes, text) && !strings.Contains(code.String(), `"`+text) {
					t.Errorf("%s: no program logs %q", where, text)
				}
			}
		}
	}
	for _, a := range allAlerts() {
		if a.Source == logs {
			check(a.ID, a.Query)
		}
	}
	for _, p := range panels {
		for _, q := range p.queries {
			if p.source == logs {
				check(p.title, q.expr)
			}
		}
	}
	if checked < 15 {
		t.Errorf("only %d messages checked", checked)
	}
}

func TestGrafanaURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://name.grafana.net":          "https://name.grafana.net",
		"https://name.grafana.net/":         "https://name.grafana.net",
		"http://name.grafana.net":           "",
		"https://name.grafana.net.evil.com": "",
		"https://evil.com/x.grafana.net":    "",
		"https://evil.com#.grafana.net":     "",
		"name.grafana.net":                  "",
		"":                                  "",
	} {
		if got, _ := grafanaURL(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// fakeGrafana keeps what is written, and answers 404 for what isn't there.
type fakeGrafana struct {
	saved map[string]string
	calls []string
}

func (f *fakeGrafana) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	body, _ := io.ReadAll(r.Body)
	_, exists := f.saved[r.URL.Path]
	isGroup := strings.Contains(r.URL.Path, "/rule-groups/")
	switch {
	case r.URL.Path == "/api/datasources":
		_, _ = io.WriteString(w, `[{"uid":"m","name":"grafanacloud-x-prom","type":"prometheus"},{"uid":"u","name":"grafanacloud-usage","type":"prometheus"},
			{"uid":"l","name":"grafanacloud-x-logs","type":"loki"},{"uid":"h","name":"grafanacloud-x-alert-state-history","type":"loki"}]`)
	case r.Method == http.MethodPost && r.URL.Path == "/api/dashboards/db":
		f.saved[r.URL.Path] = string(body)
		_, _ = io.WriteString(w, `{"url":"/d/job-radar/job-radar"}`)
	case r.Method == http.MethodPost:
		var in struct {
			UID string `json:"uid"`
		}
		_ = json.Unmarshal(body, &in)
		f.saved[r.URL.Path+"/"+in.UID] = string(body)
	case !exists && (r.Method != http.MethodPut || !isGroup):
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodPut:
		f.saved[r.URL.Path] = string(body)
	case r.Method == http.MethodDelete:
		delete(f.saved, r.URL.Path)
	}
}

func TestInstall(t *testing.T) {
	f := &fakeGrafana{saved: map[string]string{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := client{base: srv.URL, token: "secret", http: srv.Client()}
	testPath := "/api/v1/provisioning/folder/job-radar/rule-groups/test"

	for _, test := range []bool{true, true, false, false} {
		f.calls = nil
		if err := c.install(context.Background(), "me@example.com", test, io.Discard); err != nil {
			t.Fatal(err)
		}
		if _, ok := f.saved[testPath]; ok != test {
			t.Errorf("test alert present: %v, want %v", ok, test)
		}
	}
	if slices.ContainsFunc(f.calls, func(s string) bool {
		return strings.HasPrefix(s, "POST") && s != "POST /api/dashboards/db"
	}) {
		t.Errorf("a second run must update, not create: %v", f.calls)
	}

	var g struct {
		Rules []struct {
			UID, Condition string
			Data           []struct{ DatasourceUID string }
			Settings       struct{ Receiver string } `json:"notification_settings"`
		}
	}
	saved := f.saved["/api/v1/provisioning/folder/job-radar/rule-groups/every-5-minutes"]
	if err := json.Unmarshal([]byte(saved), &g); err != nil || len(g.Rules) != len(groups[0].Alerts) {
		t.Fatalf("saved group: %v, %d rules", err, len(g.Rules))
	}
	for i, r := range g.Rules {
		want := map[source]string{metrics: "m", logs: "l"}[groups[0].Alerts[i].Source]
		if r.Data[0].DatasourceUID != want || r.Settings.Receiver != contactPoint {
			t.Errorf("%s: %+v", r.UID, r)
		}
	}

	c.token = "wrong"
	err := c.install(context.Background(), "me@example.com", false, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "make a new one") || strings.Contains(err.Error(), "wrong token") {
		t.Errorf("a refused token: %v", err)
	}
}
