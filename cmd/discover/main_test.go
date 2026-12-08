package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Abdirahman-Maalim/job-radar/internal/discover"
)

func writeList(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "watchlist.txt")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadList(t *testing.T) {
	path := writeList(t, "# comment\n\nAcme | acme.com\nt'works\nACME | other.com\n")
	got, err := readList(path)
	if err != nil {
		t.Fatal(err)
	}
	// Duplicate names (any case) are dropped; the website is optional.
	if len(got) != 2 || got[0] != (discover.Company{Name: "Acme", Website: "acme.com"}) || got[1].Name != "t'works" {
		t.Fatalf("got %+v", got)
	}
}

func TestReadListRejectsBadWebsites(t *testing.T) {
	for _, site := range []string{"169.254.169.254", "localhost", "acme.com:8443", "user@acme.com"} {
		if _, err := readList(writeList(t, "Acme | "+site+"\n")); err == nil {
			t.Errorf("accepted website %q", site)
		}
	}
}

func TestPrintSQLQuotesNames(t *testing.T) {
	list := []discover.Company{{Name: "t'works"}, {Name: "Nobody"}, {Name: "Busy API"}}
	results := []*discover.Result{
		{Company: list[0], ATS: "workable", Slug: "tworks", Jobs: 3, Via: discover.ViaGuess}, nil, nil,
	}
	statuses := []discover.Status{discover.Found, discover.NotFound, discover.Unsure}
	var buf bytes.Buffer
	printSQL(&buf, "list.txt", list, results, statuses)
	out := buf.String()
	if !strings.Contains(out, "VALUES ('t''works', 'workable', 'tworks')") {
		t.Fatalf("name not quoted safely:\n%s", out)
	}
	if !strings.Contains(out, "Not found on a supported ATS with open jobs (1):\n--   Nobody") {
		t.Fatalf("missing not-found list:\n%s", out)
	}
	if !strings.Contains(out, "run discovery again later (1):\n--   Busy API") {
		t.Fatalf("missing could-not-check list:\n%s", out)
	}
}

func TestWriteRetryList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "retry.txt")
	list := []discover.Company{{Name: "Found Co"}, {Name: "Busy Co", Website: "busy.com"}, {Name: "Gone Co"}}
	statuses := []discover.Status{discover.Found, discover.Unsure, discover.NotFound}
	if err := writeRetryList(path, list, statuses); err != nil {
		t.Fatal(err)
	}
	// The file must be a valid watch list holding only the unsure company.
	got, err := readList(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != (discover.Company{Name: "Busy Co", Website: "busy.com"}) {
		t.Fatalf("retry list = %+v", got)
	}
}
