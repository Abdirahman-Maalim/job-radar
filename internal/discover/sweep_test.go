package discover

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

type titles map[string][]string

func (t titles) Fetch(_ context.Context, company, slug string) ([]jobs.Job, error) {
	switch slug {
	case "gone":
		return nil, &sources.StatusError{Code: 404}
	case "offline":
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	case "refuses":
		return nil, &sources.StatusError{Code: 429}
	}
	var out []jobs.Job
	for i, title := range t[slug] {
		out = append(out, jobs.Job{Source: "lever", ExternalID: fmt.Sprintf("%s-%d", slug, i), CompanyName: company,
			Title: title, URL: "https://example.com/" + slug})
	}
	return out, nil
}

func TestSweepKeepsBoardsWithLanguageJobs(t *testing.T) {
	src := titles{
		"clinic": {"Nurse", "Spanish Medical Interpreter", "Spanish Medical Interpreter", "Somali Interpreter"},
		"shop":   {"Cashier", "Truck Driver"},
	}
	done := map[string]*Swept{}
	s := Sweep{
		Sources: map[string]sources.Source{"lever": src}, PauseAfter: 3,
		OnDone:    func(b Board, f *Swept) error { done[b.Slug] = f; return nil },
		OnUnclear: func(Board, error) {},
		OnGiveUp:  func(string, int) { t.Error("one refusal must not end a system's turn") },
	}
	err := s.Run(context.Background(), []Board{{"lever", "refuses", "R"}, {"lever", "offline", "O"}, {"lever", "clinic", "A Clinic"},
		{"lever", "shop", "Shop"}, {"lever", "gone", "Gone"}, {"icims", "x", "X"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 3 {
		t.Errorf("clear answers: %v; refused and unreachable boards must be tried again later", done)
	}
	f := done["clinic"]
	if f == nil || f.Jobs != 4 || f.LanguageJobs != 3 || !slices.Equal(f.Titles, []string{"Spanish Medical Interpreter", "Somali Interpreter"}) {
		t.Errorf("clinic: %+v", f)
	}
	if done["shop"] != nil || done["gone"] != nil {
		t.Error("boards without language jobs must not be kept")
	}
}

func TestSweepLeavesASystemThatRefuses(t *testing.T) {
	boards := make([]Board, 20)
	for i := range boards {
		boards[i] = Board{"lever", "refuses", "R"}
	}
	asked, left := 0, 0
	s := Sweep{Sources: map[string]sources.Source{"lever": titles{}}, PauseAfter: 3, Pauses: 2,
		OnDone:    func(Board, *Swept) error { return nil },
		OnUnclear: func(Board, error) { asked++ }, OnGiveUp: func(_ string, n int) { left = n }}
	if err := s.Run(context.Background(), boards); err != nil || asked != 9 || left != 11 {
		t.Errorf("err %v, asked %d, left %d", err, asked, left)
	}
}

func TestSweepStopsWhenResultsCannotBeSaved(t *testing.T) {
	full := errors.New("disk full")
	s := Sweep{Sources: map[string]sources.Source{"lever": titles{}}, PauseAfter: 3,
		OnDone: func(Board, *Swept) error { return full }}
	if err := s.Run(context.Background(), []Board{{"lever", "a", "A"}, {"lever", "b", "B"}}); !errors.Is(err, full) {
		t.Errorf("got %v", err)
	}
}

func TestBoardList(t *testing.T) {
	var l BoardList
	if err := l.AddCSV(strings.NewReader("ats,slug,company_name,open_jobs\nlever,Acme,Acme  Inc,3\nrippling,x,X,1\nashby,,None,1\nbreezy,lingo,Lingo,1\n")); err != nil {
		t.Fatal(err)
	}
	if err := l.AddJSON(strings.NewReader(`{"boards":{"lever":["acme","other"]}}`)); err != nil {
		t.Fatal(err)
	}
	want := []Board{{"breezy", "lingo", "Lingo"}, {"lever", "Acme", "Acme Inc"}, {"lever", "other", "other"}}
	if got := l.Boards(nil); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if got := l.Boards(map[string]bool{"lever:acme": true}); len(got) != 2 {
		t.Errorf("done boards must be skipped: %v", got)
	}
	if err := l.AddCSV(strings.NewReader("a,b\n")); err == nil {
		t.Error("a list without the expected columns must be refused")
	}
}
