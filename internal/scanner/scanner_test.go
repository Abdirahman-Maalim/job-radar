package scanner

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestScanAllNeverHitsOneSystemTwiceAtOnce(t *testing.T) {
	var companies []Company
	for i := range 6 {
		companies = append(companies,
			Company{Name: fmt.Sprintf("wd%d", i), ATS: "workday"},
			Company{Name: fmt.Sprintf("gh%d", i), ATS: "greenhouse"},
			Company{Name: fmt.Sprintf("lv%d", i), ATS: "lever"})
	}
	var mu sync.Mutex
	running := map[string]int{}
	var total, maxTotal int
	scanned := map[string]bool{}
	var orderWD []string
	scan := func(c Company) {
		mu.Lock()
		running[c.ATS]++
		total++
		if running[c.ATS] > 1 {
			t.Errorf("%s: two companies at once", c.ATS)
		}
		maxTotal = max(maxTotal, total)
		if c.ATS == "workday" {
			orderWD = append(orderWD, c.Name)
		}
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		running[c.ATS]--
		total--
		scanned[c.Name] = true
		mu.Unlock()
	}

	start := time.Now()
	scanAll(context.Background(), companies, 2, 10*time.Millisecond, scan)
	if len(scanned) != len(companies) {
		t.Fatalf("scanned %d of %d companies", len(scanned), len(companies))
	}
	if maxTotal > 2 {
		t.Fatalf("%d companies at once, want at most 2 workers", maxTotal)
	}
	if fmt.Sprint(orderWD) != "[wd0 wd1 wd2 wd3 wd4 wd5]" {
		t.Fatalf("workday order %v", orderWD)
	}
	// 6 companies per system: 5 pauses of 10ms each, at least.
	if time.Since(start) < 50*time.Millisecond {
		t.Fatalf("finished in %v: the pauses were skipped", time.Since(start))
	}
}

func TestScanAllWaitsLongerOnWorkable(t *testing.T) {
	took := func(ats string) time.Duration {
		start := time.Now()
		scanAll(context.Background(), []Company{{ATS: ats}, {ATS: ats}}, 1, 20*time.Millisecond, func(Company) {})
		return time.Since(start)
	}
	if d := took("workable"); d < 100*time.Millisecond {
		t.Errorf("workable: waited %v, want 5 pauses", d)
	}
	if d := took("lever"); d < 20*time.Millisecond {
		t.Errorf("lever: waited %v, want 1 pause", d)
	}
}

func TestScanAllStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var n int
	var mu sync.Mutex
	companies := []Company{{Name: "a", ATS: "workday"}, {Name: "b", ATS: "workday"}, {Name: "c", ATS: "workday"}}
	scanAll(ctx, companies, 4, time.Hour, func(Company) {
		mu.Lock()
		n++
		mu.Unlock()
		cancel()
	})
	if n != 1 {
		t.Fatalf("scanned %d after cancel, want 1", n)
	}
}
