package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkdayFetchPages(t *testing.T) {
	const total = 25 // 20 + 5
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/wday/cxs/centific/Centific_Global/jobs" ||
			r.Header.Get("Content-Type") != "application/json" {
			http.NotFound(w, r)
			return
		}
		var req struct{ Limit, Offset int }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Limit != wdPageSize {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		calls.Add(1)
		reported := total
		if req.Offset > 0 {
			reported = 0 // Workday only reports the total on the first page
		}
		var items []string
		for i := req.Offset; i < min(req.Offset+wdPageSize, total); i++ {
			remote := ""
			if i == 0 {
				remote = `"remoteType":"Fully Remote",`
			}
			items = append(items, fmt.Sprintf(`{"title":"Job %d",%s"externalPath":"/job/Remote/Job-%d_R%d",
				"locationsText":"Seattle, WA","bulletFields":["R%d"]}`, i, remote, i, i, i))
		}
		fmt.Fprintf(w, `{"total":%d,"jobPostings":[%s]}`, reported, strings.Join(items, ","))
	}))
	defer srv.Close()

	got, err := Workday{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Centific", "centific.wd1.Centific_Global")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != total || calls.Load() != 2 {
		t.Fatalf("got %d jobs in %d requests, want %d in 2", len(got), calls.Load(), total)
	}
	j := got[0]
	// Requisition ids repeat across companies, so they carry the tenant.
	if j.Source != "workday" || j.ExternalID != "centific:R0" || j.WorkMode != "remote" ||
		j.URL != "https://centific.wd1.myworkdayjobs.com/Centific_Global/job/Remote/Job-0_R0" || j.Location != "Seattle, WA" {
		t.Fatalf("unexpected job: %+v", j)
	}
	if got[1].WorkMode != "unknown" {
		t.Fatalf("second job mode = %q", got[1].WorkMode)
	}
}

func TestWorkdayRefusesPartialLists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []string
		for i := 0; i < wdPageSize; i++ {
			items = append(items, fmt.Sprintf(`{"title":"J","externalPath":"/job/x/J_%d"}`, i))
		}
		fmt.Fprintf(w, `{"total":999999,"jobPostings":[%s]}`, strings.Join(items, ","))
	}))
	defer srv.Close()
	if _, err := (Workday{Client: testClient(), BaseURL: srv.URL}).Fetch(context.Background(), "X", "acme.wd5.Careers"); err == nil {
		t.Fatal("expected an error when a company has more postings than the cap")
	}
}

func TestUKGFetch(t *testing.T) {
	const board = "1fe5e40e-4e0c-4b11-86e3-9a8e1f396263"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/SOR1001SORE/JobBoard/"+board+"/JobBoardView/LoadSearchResults" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			OpportunitySearch struct{ Top, Skip int } `json:"opportunitySearch"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.OpportunitySearch.Top != ukgPageSize {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"totalCount":2,"opportunities":[
			{"Id":"a1b2c3d4-0000-0000-0000-000000000001","Title":"Sign Language Interpreter - VRS - Remote",
			 "PostedDate":"2026-12-01T10:00:00Z","BriefDescription":"<p>Interpret &amp; relay</p>",
			 "Locations":[{"Address":{"City":"Salt Lake City","State":{"Code":"UT"},"Country":{"Code":"USA"}}}]},
			{"Id":"a1b2c3d4-0000-0000-0000-000000000002","Title":"Installer/Trainer",
			 "Locations":[{"LocalizedName":"Minneapolis, MN"}]}]}`)
	}))
	defer srv.Close()

	got, err := UKG{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Sorenson", "recruiting2.SOR1001SORE."+board)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d jobs, want 2", len(got))
	}
	j := got[0]
	if j.Source != "ukg" || j.WorkMode != "remote" || j.Location != "Salt Lake City, UT, USA" ||
		j.Description != "Interpret & relay" || j.PostedAt == nil ||
		j.URL != "https://recruiting2.ultipro.com/SOR1001SORE/JobBoard/"+board+"/OpportunityDetail?opportunityId=a1b2c3d4-0000-0000-0000-000000000001" {
		t.Fatalf("unexpected job: %+v", j)
	}
	if got[1].Location != "Minneapolis, MN" || got[1].WorkMode != "unknown" {
		t.Fatalf("unexpected second job: %+v", got[1])
	}
}

func TestWorkdayAndUKGRejectBadSlugs(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) }))
	defer srv.Close()

	bad := map[string][]string{
		// Anything that could change the host or path: extra dots, slashes, a bad data-centre code.
		"workday": {"", "centific", "centific.wd1", "evil.com.wd1.site", "centific.wdx.site", "centific.wd1.a/b",
			"centific.wd1.a b", "centific.wd1.../admin", "Centific.wd1.Site@evil.com"},
		// Only recruiting / recruiting2 hosts, an alphanumeric tenant, and a UUID board.
		"ukg": {"", "evil.SOR1001SORE.1fe5e40e-4e0c-4b11-86e3-9a8e1f396263", "recruiting2.SOR.1fe5e40e",
			"recruiting2.SOR/x.1fe5e40e-4e0c-4b11-86e3-9a8e1f396263", "recruiting2.SOR1001SORE.not-a-uuid"},
	}
	srcs := map[string]Source{"workday": Workday{Client: testClient(), BaseURL: srv.URL}, "ukg": UKG{Client: testClient(), BaseURL: srv.URL}}
	for name, slugs := range bad {
		for _, slug := range slugs {
			if _, err := srcs[name].Fetch(context.Background(), "X", slug); !errors.Is(err, ErrBadSlug) {
				t.Errorf("%s accepted slug %q (err=%v)", name, slug, err)
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("bad slugs caused %d requests", calls.Load())
	}
}

func TestPostJSONRetriesWithTheBody(t *testing.T) {
	// A retried POST must resend its body, not an empty one.
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got map[string]int
		_ = json.NewDecoder(r.Body).Decode(&got)
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if got["n"] != 7 {
			http.Error(w, "empty body on retry", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	var out struct{ OK bool }
	if err := testClient().PostJSON(context.Background(), srv.URL, map[string]int{"n": 7}, &out); err != nil || !out.OK {
		t.Fatalf("err=%v ok=%v calls=%d", err, out.OK, calls.Load())
	}
}

func TestWorkdayPosted(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 30, 0, 0, time.UTC)
	day := func(n int) string { return now.Truncate(24*time.Hour).AddDate(0, 0, -n).Format(time.DateOnly) }
	for in, want := range map[string]string{
		"Posted Today":        day(0),
		"Posted Yesterday":    day(1),
		"Posted 3 Days Ago":   day(3),
		"Posted 30+ Days Ago": day(30),
		"":                    "none",
		"Posted recently":     "none",
	} {
		got := "none"
		if p := workdayPosted(in, now); p != nil {
			got = p.Format(time.DateOnly)
		}
		if got != want {
			t.Errorf("workdayPosted(%q) = %s, want %s", in, got, want)
		}
	}
}
