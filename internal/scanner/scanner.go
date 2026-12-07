package scanner

import (
	"context"
	"log/slog"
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
	Workers int // companies scanned at the same time
}

// RunOnce scans every active company once.
func (s *Scanner) RunOnce(ctx context.Context) {
	start := time.Now()
	names := make([]string, 0, len(s.Sources))
	for name := range s.Sources {
		names = append(names, name)
	}
	companies, err := s.Store.ActiveCompanies(ctx, names)
	if err != nil {
		s.Logger.Error("load companies failed", "err", err)
		return
	}

	workers := s.Workers
	if workers <= 0 {
		workers = 4
	}
	work := make(chan Company)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range work {
				s.scanCompany(ctx, c)
			}
		}()
	}
feed:
	for _, c := range companies {
		select {
		case work <- c:
		case <-ctx.Done():
			break feed
		}
	}
	close(work)
	wg.Wait()
	s.Logger.Info("scan finished", "companies", len(companies), "duration_ms", time.Since(start).Milliseconds())
}

func (s *Scanner) scanCompany(ctx context.Context, c Company) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	found, err := s.Sources[c.ATS].Fetch(ctx, c.Name, c.Slug)
	if err != nil {
		// Keep existing jobs open: an API outage must not look like "all jobs closed".
		s.Logger.Warn("fetch failed; existing jobs kept open", "company", c.Name, "ats", c.ATS, "err", err)
		return
	}
	clean := make([]jobs.Job, 0, len(found))
	skipped, languageJobs := 0, 0
	for _, j := range found {
		cj, err := j.Clean()
		if err != nil {
			skipped++
			continue
		}
		cj = classify.Apply(cj)
		if len(cj.ServiceTypes) > 0 {
			languageJobs++
		}
		clean = append(clean, cj)
	}
	added, closed, err := s.Store.SaveJobs(ctx, c, clean)
	if err != nil {
		s.Logger.Error("save failed", "company", c.Name, "err", err)
		return
	}
	s.Logger.Info("company scanned", "company", c.Name, "ats", c.ATS, "found", len(found),
		"language_jobs", languageJobs, "new", added, "closed", closed, "skipped", skipped)
}
