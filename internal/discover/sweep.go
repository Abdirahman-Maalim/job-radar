package discover

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/Abdirahman-Maalim/job-radar/internal/classify"
	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

// Board is one company's job board, from a public list of boards.
type Board struct{ ATS, Slug, Name string }

func (b Board) Key() string { return b.ATS + ":" + strings.ToLower(b.Slug) }

// Swept is a board with at least one language job.
type Swept struct {
	Board
	Jobs, LanguageJobs int
	Titles             []string // a few of the language jobs, to judge the board by
}

// Sweep reads whole boards and reports those with language jobs. Most small employers'
// names say nothing about languages, so the job titles are what counts.
type Sweep struct {
	Sources    map[string]sources.Source
	Limits     map[string]*rate.Limiter
	PauseAfter int           // stop asking an ATS for a while after this many unclear answers in a row
	Pause      time.Duration // how long that is
	Pauses     int           // leave an ATS for the next run after this many pauses without one clear answer
	// OnDone is told about every board that gave a clear answer; found is nil without
	// language jobs. Never called twice at the same time.
	OnDone    func(b Board, found *Swept) error
	OnUnclear func(b Board, err error)
	OnGiveUp  func(ats string, left int)
}

// Run asks the systems side by side, each one board at a time. Boards without a clear
// answer are not reported, so the next run tries them again.
func (s *Sweep) Run(ctx context.Context, boards []Board) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	queues := map[string][]Board{}
	for _, b := range boards {
		if _, ok := s.Sources[b.ATS]; ok {
			queues[b.ATS] = append(queues[b.ATS], b)
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for ats, queue := range queues {
		wg.Go(func() {
			strikes, pauses := 0, 0
			for i, b := range queue {
				if lim := s.Limits[ats]; lim != nil && lim.Wait(ctx) != nil {
					return
				}
				found, err := s.read(ctx, b)
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					s.OnUnclear(b, err)
					if strikes++; strikes < s.PauseAfter {
						continue
					}
					if pauses++; pauses > s.Pauses {
						s.OnGiveUp(ats, len(queue)-i-1)
						return
					}
					strikes = 0
					select {
					case <-time.After(s.Pause):
					case <-ctx.Done():
						return
					}
					continue
				}
				strikes, pauses = 0, 0
				mu.Lock()
				err = s.OnDone(b, found)
				mu.Unlock()
				if err != nil {
					cancel(err)
					return
				}
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

func (s *Sweep) read(ctx context.Context, b Board) (*Swept, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	list, err := s.Sources[b.ATS].Fetch(ctx, b.Name, b.Slug)
	// A name that can't be looked up may be our own connection, and every listed board was
	// there a few weeks ago: not a clear "no board", unlike for a guess.
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return nil, err
	}
	if noBoard(err) || errors.Is(err, sources.ErrTooLarge) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := Swept{Board: b, Jobs: len(list)}
	for _, j := range list {
		c, err := j.Clean()
		if err != nil {
			continue
		}
		if len(classify.Apply(c).ServiceTypes) == 0 {
			continue
		}
		out.LanguageJobs++
		if len(out.Titles) < 4 && !slices.Contains(out.Titles, c.Title) {
			out.Titles = append(out.Titles, c.Title)
		}
	}
	if out.LanguageJobs == 0 {
		return nil, nil
	}
	return &out, nil
}

// languageName marks boards that are asked first, in case a system stops answering.
var languageName = regexp.MustCompile(`(?i)translat|interpret|lingu|lingo|locali[sz]|language|tolk|sprach|dolmetsch|bersetz|traduc|subtitl|caption|transcri|deaf`)

// BoardList collects boards from the public lists that `make discover-boards` downloads. Add
// the list with company names first: a board that is on both keeps its first name.
type BoardList struct {
	boards []Board
	seen   map[string]bool
}

func (l *BoardList) add(b Board) {
	b.ATS = strings.ToLower(strings.TrimSpace(b.ATS))
	b.Slug = strings.TrimSpace(b.Slug)
	b.Name = strings.Join(strings.Fields(b.Name), " ")
	if b.Name == "" {
		b.Name = b.Slug
	}
	if r := []rune(b.Name); len(r) > 200 {
		b.Name = string(r[:200])
	}
	if !slices.Contains(Order, b.ATS) || b.Slug == "" || l.seen[b.Key()] {
		return
	}
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	l.seen[b.Key()] = true
	l.boards = append(l.boards, b)
}

// AddCSV reads rows with the columns ats, slug and company_name.
func (l *BoardList) AddCSV(r io.Reader) error {
	rows := csv.NewReader(r)
	head, err := rows.Read()
	if err != nil {
		return err
	}
	ats, slug, name := slices.Index(head, "ats"), slices.Index(head, "slug"), slices.Index(head, "company_name")
	if ats < 0 || slug < 0 || name < 0 {
		return fmt.Errorf("expected the columns ats, slug and company_name, found %v", head)
	}
	for {
		row, err := rows.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		l.add(Board{ATS: row[ats], Slug: row[slug], Name: row[name]})
	}
}

// AddJSON reads {"boards": {"greenhouse": ["acme", ...], ...}}.
func (l *BoardList) AddJSON(r io.Reader) error {
	var in struct {
		Boards map[string][]string `json:"boards"`
	}
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return err
	}
	for ats, slugs := range in.Boards {
		for _, slug := range slugs {
			l.add(Board{ATS: ats, Slug: slug})
		}
	}
	return nil
}

// Boards returns the list without the boards in skip, language companies first.
func (l *BoardList) Boards(skip map[string]bool) []Board {
	out := slices.DeleteFunc(slices.Clone(l.boards), func(b Board) bool { return skip[b.Key()] })
	rank := func(b Board) int {
		if languageName.MatchString(b.Name) || languageName.MatchString(b.Slug) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b Board) int { return rank(a) - rank(b) })
	return out
}
