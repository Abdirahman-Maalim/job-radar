package scanner

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/classify"
	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

type Scanner struct {
	Store   *Store
	Sources map[string]sources.Source // key: ATS name, e.g. "greenhouse"
	Logger  *slog.Logger
	Workers int // companies scanned at the same time, across all careers systems
	// Pause between two companies on the same careers system (default 1s). Systems such as
	// Workday limit requests per caller across all their customers, so back-to-back
	// companies there would trip the limit (HTTP 429).
	Pause time.Duration
}

// slowPause is how many pauses a system needs that refuses callers at the normal pace.
var slowPause = map[string]time.Duration{"workable": 5}

// RunOnce scans every active company once.
func (s *Scanner) RunOnce(ctx context.Context) {
	start := time.Now()
	names := make([]string, 0, len(s.Sources))
	for name := range s.Sources {
		names = append(names, name)
	}
	all, err := s.Store.ActiveCompanies(ctx, names)
	if err != nil {
		s.Logger.Error("load companies failed", "err", err)
		return
	}
	// Boards only when their turn has come: their daily request limits are small.
	companies := all[:0]
	for _, c := range all {
		if b, ok := s.Sources[c.ATS].(sources.Board); ok && c.ScannedAt != nil && time.Since(*c.ScannedAt) < b.Every() {
			continue
		}
		companies = append(companies, c)
	}

	workers := s.Workers
	if workers <= 0 {
		workers = 4
	}
	pause := s.Pause
	if pause <= 0 {
		pause = time.Second
	}
	scanAll(ctx, companies, workers, pause, func(c Company) { s.scanCompany(ctx, c) })
	s.Logger.Info("scan finished", "companies", len(companies), "duration_ms", time.Since(start).Milliseconds())
}

// scanAll scans every company once. Each careers system (ATS) gets one queue, worked
// through one company at a time with a pause in between, so no system ever sees two of
// our requests at once; different systems run side by side, at most `workers` at a time.
func scanAll(ctx context.Context, companies []Company, workers int, pause time.Duration, scan func(Company)) {
	queues := map[string][]Company{}
	var order []string // keep the companies' order within each system, and between systems
	for _, c := range companies {
		if _, ok := queues[c.ATS]; !ok {
			order = append(order, c.ATS)
		}
		queues[c.ATS] = append(queues[c.ATS], c)
	}
	slots := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, ats := range order {
		wg.Add(1)
		go func(queue []Company) {
			defer wg.Done()
			pause := pause * max(slowPause[queue[0].ATS], 1)
			for i, c := range queue {
				if i > 0 {
					select { // pause without holding a slot, so other systems keep going
					case <-time.After(pause):
					case <-ctx.Done():
						return
					}
				}
				select {
				case slots <- struct{}{}:
				case <-ctx.Done():
					return
				}
				scan(c)
				<-slots
			}
		}(queues[ats])
	}
	wg.Wait()
}

func (s *Scanner) scanCompany(ctx context.Context, c Company) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	found, err := s.Sources[c.ATS].Fetch(ctx, c.Name, c.Slug)
	if errors.Is(err, sources.ErrNotConfigured) {
		s.Logger.Debug("no API key for this board and country; skipped", "company", c.Name)
		return
	}
	if errors.Is(err, sources.ErrBotCheck) {
		// Not a passing outage: the company needs a decision (pause it, or find its jobs
		// elsewhere). Logged at error level so it stands out and can be alerted on.
		s.Logger.Error("site asks for a browser check; skipped, existing jobs kept open",
			"company", c.Name, "ats", c.ATS)
		return
	}
	if err != nil {
		// Keep existing jobs open: an API outage must not look like "all jobs closed".
		s.Logger.Warn("fetch failed; existing jobs kept open", "company", c.Name, "ats", c.ATS, "err", err)
		return
	}
	clean := make([]jobs.Job, 0, len(found))
	skipped := 0
	for _, j := range found {
		cj, err := j.Clean()
		if err != nil {
			skipped++
			continue
		}
		cj = classify.Apply(cj)
		if len(cj.ServiceTypes) == 0 {
			continue // not language work: nobody is ever sent it, so it isn't stored
		}
		if isBoard(c.ATS) && len(cj.Countries) == 0 {
			// A country's job board lists jobs in that country when the place says nothing more.
			cj.Countries = []string{strings.ToUpper(c.Slug)}
		}
		clean = append(clean, cj)
	}
	added, closed, suspicious, err := s.Store.SaveJobs(ctx, c, clean)
	if err != nil {
		s.Logger.Error("save failed", "company", c.Name, "err", err)
		return
	}
	if err := s.Store.MarkScanned(ctx, c.ID); err != nil {
		s.Logger.Warn("could not record the scan time", "company", c.Name, "err", err)
	}
	if suspicious {
		s.Logger.Warn("most open jobs missing from this scan; keeping them open for now",
			"company", c.Name, "ats", c.ATS, "found", len(found), "wait", MassCloseWait.String())
	}
	s.Logger.Info("company scanned", "company", c.Name, "ats", c.ATS, "found", len(found),
		"language_jobs", len(clean), "new", added, "closed", closed, "skipped", skipped)
}
