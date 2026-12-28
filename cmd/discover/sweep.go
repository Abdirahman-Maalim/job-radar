package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/time/rate"

	"github.com/Abdirahman-Maalim/job-radar/internal/discover"
	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

// sweep reads the boards in dir's lists and appends those with language jobs to found.sql.
// done.txt holds the boards already read, so a stopped run goes on where it was.
func sweep(logger *slog.Logger, dir string, perSecond float64) error {
	var list discover.BoardList
	if err := readFile(filepath.Join(dir, "boards.csv"), list.AddCSV); err != nil {
		return err
	}
	if err := readFile(filepath.Join(dir, "boards.json"), list.AddJSON); err != nil {
		return err
	}
	done := map[string]bool{}
	donePath := filepath.Join(dir, "done.txt")
	err := readFile(donePath, func(r io.Reader) error {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			done[sc.Text()] = true
		}
		return sc.Err()
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	boards := list.Boards(done)
	fmt.Printf("%d boards to read, %d already done\n", len(boards), len(done))

	doneFile, err := appendTo(donePath)
	if err != nil {
		return err
	}
	defer doneFile.Close()
	foundFile, err := appendTo(filepath.Join(dir, "found.sql"))
	if err != nil {
		return err
	}
	defer foundFile.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	limits := discover.NewLimits(perSecond)
	limits["workable"] = rate.NewLimiter(0.2, 1) // refuses long bursts, even slow ones
	read, found := 0, 0
	s := discover.Sweep{
		Sources: allSources(sources.NewClient()), Limits: limits,
		PauseAfter: 5, Pause: 10 * time.Minute, Pauses: 3,
		OnDone: func(b discover.Board, f *discover.Swept) error {
			if f != nil {
				found++
				if _, err := fmt.Fprintln(foundFile, sqlLine(f)); err != nil {
					return err
				}
			}
			// Last, so a board is never marked as done without its line in found.sql.
			if _, err := fmt.Fprintln(doneFile, b.Key()); err != nil {
				return err
			}
			if read++; read%500 == 0 {
				fmt.Printf("%s  %d of %d read, %d with language jobs\n", time.Now().Format("15:04"), read, len(boards), found)
			}
			return nil
		},
		OnUnclear: func(b discover.Board, err error) {
			logger.Warn("unclear", "ats", b.ATS, "slug", b.Slug, "err", err.Error())
		},
		OnGiveUp: func(ats string, left int) {
			logger.Warn("ats left for the next run: it keeps refusing", "ats", ats, "left", left)
			fmt.Printf("%s keeps refusing; its last %d boards wait for the next run\n", ats, left)
		},
	}
	err = s.Run(ctx, boards)
	fmt.Printf("%d read, %d with language jobs (in %s), %d left for another run\n",
		read, found, foundFile.Name(), len(boards)-read)
	if errors.Is(err, context.Canceled) {
		return nil // Ctrl+C: everything so far is saved
	}
	return err
}

// sqlLine keeps the job titles in a comment, on one line whatever a title contains.
func sqlLine(f *discover.Swept) string {
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	return fmt.Sprintf("INSERT INTO companies (name, ats, ats_slug) VALUES ('%s', '%s', '%s') ON CONFLICT (ats, ats_slug) DO NOTHING; -- %d of %d: %s",
		strings.ReplaceAll(oneLine(f.Name), "'", "''"), f.ATS, strings.ReplaceAll(f.Slug, "'", "''"),
		f.LanguageJobs, f.Jobs, oneLine(strings.Join(f.Titles, " | ")))
}

func readFile(path string, read func(io.Reader) error) error {
	f, err := os.Open(path) // #nosec G304 -- the folder is a flag given by the person running the tool
	if err != nil {
		return err
	}
	defer f.Close()
	if err := read(f); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func appendTo(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 -- as above
}
