// Command discover finds the ATS board of each company in a watch list and prints SQL
// for the companies table. It never touches the database: a person reviews the output
// (name guesses especially) and adds the lines they trust to db/seed/discovered.sql.
//
//	go run ./cmd/discover -in db/seed/watchlist.txt > /tmp/discovered.sql
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/Abdirahman-Maalim/job-radar/internal/discover"
	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

const maxCompanies = 1000

func main() {
	// Progress goes to stderr so stdout stays clean SQL.
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	in := flag.String("in", "db/seed/watchlist.txt", "watch list: one \"Company name | website\" per line")
	workers := flag.Int("workers", 4, "companies checked at the same time (1-8)")
	perSecond := flag.Float64("rate", 2, "probes per second to each ATS (0.2-10); Workable is always slower")
	retryFile := flag.String("retry-file", "", "also write the companies that could not be checked here, in watch-list format")
	pauseAfter := flag.Int("pause-after", 3, "stop probing an ATS after this many unclear answers in a row (0 = never)")
	linksOnly := flag.Bool("links-only", false, "only follow links on careers pages; skip the name guesses (fast)")
	sweepDir := flag.String("sweep", "", "read every board in this folder's boards.csv and boards.json, and keep those with language jobs")
	only := flag.String("only", "", "ask just this ATS, e.g. workable: for a retry after it refused")
	flag.Parse()
	if *workers < 1 || *workers > 8 {
		return errors.New("-workers must be between 1 and 8")
	}
	if *perSecond < 0.2 || *perSecond > 10 {
		return errors.New("-rate must be between 0.2 and 10")
	}

	if *sweepDir != "" {
		return sweep(logger, *sweepDir, *perSecond)
	}

	list, err := readList(*in)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The client's normal retries stay on: a 404 is never retried, but a 429 or 5xx is,
	// after a pause, so a busy API doesn't turn a real board into a miss.
	client := sources.NewClient()
	var mu sync.Mutex
	unclear := map[string]int{}     // unclear probes per ATS, for the summary
	unsupported := map[string]int{} // companies per careers system we can't read yet
	finder := &discover.Finder{
		Pages:  client,
		Limits: discover.NewLimits(*perSecond),
		OnUnclear: func(ats, slug string, err error) {
			mu.Lock()
			unclear[ats]++
			mu.Unlock()
			logger.Warn("probe unclear", "ats", ats, "slug", slug, "err", err.Error())
		},
		PauseAfter: *pauseAfter,
		LinksOnly:  *linksOnly,
		OnPause: func(ats string) {
			logger.Warn("ats paused for the rest of this run: it keeps refusing; its companies go on the retry list", "ats", ats)
		},
		Sources: allSources(client),
	}

	if *only != "" {
		src, ok := finder.Sources[*only]
		if !ok {
			return fmt.Errorf("-only: unknown ATS %q", *only)
		}
		finder.Sources = map[string]sources.Source{*only: src}
	}

	start := time.Now()
	results := make([]*discover.Result, len(list))
	statuses := make([]discover.Status, len(list))
	for i := range statuses {
		statuses[i] = discover.Unsure // companies never reached (Ctrl+C) go on the retry list
	}
	work := make(chan int)
	var wg sync.WaitGroup
	for range *workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				res, status := finder.Find(ctx, list[i])
				statuses[i] = status
				switch status {
				case discover.Found:
					results[i] = &res
					logger.Info("found", "company", list[i].Name, "ats", res.ATS, "slug", res.Slug, "jobs", res.Jobs, "via", res.Via)
				case discover.Unsure:
					logger.Warn("could not check", "company", list[i].Name)
				default:
					logger.Info("not found", "company", list[i].Name)
				}
				if status != discover.Found && len(res.Unsupported) > 0 {
					mu.Lock()
					for _, name := range res.Unsupported {
						unsupported[name]++
					}
					mu.Unlock()
					logger.Info("careers page uses a system we can't read yet", "company", list[i].Name,
						"systems", strings.Join(res.Unsupported, ","))
				}
			}
		}()
	}
feed:
	for i := range list {
		select {
		case work <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(work)
	wg.Wait()

	// Write what was found even after Ctrl+C: unfinished companies are listed as
	// "could not check" and go on the retry list, so no work is thrown away.
	printSQL(os.Stdout, *in, list, results, statuses)
	if *retryFile != "" {
		if err := writeRetryList(*retryFile, list, statuses); err != nil {
			return err
		}
	}
	logger.Info("discovery finished", "companies", len(list), "unclear_probes_by_ats", unclear,
		"unsupported_systems", unsupported,
		"duration_s", int(time.Since(start).Seconds()))
	if ctx.Err() != nil {
		return errors.New("interrupted: partial results written")
	}
	return nil
}

func allSources(client *sources.Client) map[string]sources.Source {
	return map[string]sources.Source{
		"greenhouse":      sources.Greenhouse{Client: client},
		"lever":           sources.Lever{Client: client},
		"ashby":           sources.Ashby{Client: client},
		"workable":        sources.Workable{Client: client},
		"recruitee":       sources.Recruitee{Client: client},
		"breezy":          sources.Breezy{Client: client},
		"bamboohr":        sources.BambooHR{Client: client},
		"teamtailor":      sources.Teamtailor{Client: client},
		"personio":        sources.Personio{Client: client},
		"workday":         sources.Workday{Client: client},
		"ukg":             sources.UKG{Client: client},
		"smartrecruiters": sources.SmartRecruiters{Client: client},
	}
}

// readList parses "Company name | website" lines; the website is optional and
// lines starting with # are comments.
func readList(path string) ([]discover.Company, error) {
	f, err := os.Open(path) // #nosec G304 -- the path is a flag given by the person running the tool
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []discover.Company
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		name, site, _ := strings.Cut(text, "|")
		c := discover.Company{Name: strings.TrimSpace(name), Website: strings.TrimSpace(site)}
		if c.Name == "" || len(c.Name) > 200 || strings.IndexFunc(c.Name, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("%s:%d: company name must be 1-200 printable characters", path, line)
		}
		if c.Website != "" {
			if _, ok := discover.Host(c.Website); !ok {
				return nil, fmt.Errorf("%s:%d: %q is not a plain website like example.com", path, line, c.Website)
			}
		}
		key := strings.ToLower(c.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 || len(out) > maxCompanies {
		return nil, fmt.Errorf("%s: expected 1-%d companies, found %d", path, maxCompanies, len(out))
	}
	return out, nil
}

// printSQL writes one self-contained INSERT per company, so deleting a line you don't
// trust can't break the others.
func printSQL(w io.Writer, source string, list []discover.Company, results []*discover.Result, statuses []discover.Status) {
	fmt.Fprintf(w, "-- Generated by cmd/discover from %s on %s.\n", source, time.Now().UTC().Format(time.DateOnly))
	fmt.Fprintln(w, "-- A \"name guess\" can be a different company with the same name: open its board URL")
	fmt.Fprintln(w, "-- and check it before keeping the line. Safe to re-run: existing rows are left alone.")
	var missing, unsure []string
	for i, r := range results {
		switch {
		case r != nil:
			// Slugs passed the sources' strict checks, so only the name needs quoting.
			fmt.Fprintf(w, "INSERT INTO companies (name, ats, ats_slug) VALUES ('%s', '%s', '%s') ON CONFLICT (ats, ats_slug) DO NOTHING; -- %d jobs, %s, %s\n",
				strings.ReplaceAll(r.Company.Name, "'", "''"), r.ATS, r.Slug, r.Jobs, r.Via, discover.BoardURL(r.ATS, r.Slug))
		case statuses[i] == discover.Unsure:
			unsure = append(unsure, list[i].Name)
		default:
			missing = append(missing, list[i].Name)
		}
	}
	printNames(w, "Could not check: rate-limited or network errors, run discovery again later", unsure)
	printNames(w, "Not found on a supported ATS with open jobs", missing)
}

func printNames(w io.Writer, title string, names []string) {
	if len(names) == 0 {
		return
	}
	fmt.Fprintf(w, "\n-- %s (%d):\n", title, len(names))
	for _, name := range names {
		fmt.Fprintf(w, "--   %s\n", name)
	}
}

// writeRetryList saves the companies that could not be checked, in watch-list format,
// so the next run can be limited to them: -in <this file>.
func writeRetryList(path string, list []discover.Company, statuses []discover.Status) error {
	var b strings.Builder
	b.WriteString("# Companies that could not be checked; re-run with: go run ./cmd/discover -in " + path + "\n")
	for i, c := range list {
		if statuses[i] != discover.Unsure {
			continue
		}
		b.WriteString(c.Name)
		if c.Website != "" {
			b.WriteString(" | " + c.Website)
		}
		b.WriteString("\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}
