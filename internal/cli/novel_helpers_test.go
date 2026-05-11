// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"math"
	"strings"
	"testing"
	"time"
)

// Table-driven coverage for the pure helpers behind the novel commands.
// These functions sit on the hot path of rates push, restrictions effective,
// analytics kpi, and reservations changed; regressions here would silently
// corrupt published reports, so they earn the test budget.

func TestClassifyRateChanges(t *testing.T) {
	current := map[string]float64{
		"BAR|2026-07-01": 200,
		"BAR|2026-07-02": 220,
	}
	rows := []rateChange{
		{Date: "2026-07-01", RateID: "BAR", NewAmount: 200}, // noop
		{Date: "2026-07-02", RateID: "BAR", NewAmount: 250}, // changed
		{Date: "2026-07-03", RateID: "BAR", NewAmount: 300}, // new
	}
	changed, noop, fresh := classifyRateChanges(rows, current)
	if len(noop) != 1 || noop[0].Date != "2026-07-01" {
		t.Fatalf("noop bucket wrong: %+v", noop)
	}
	if len(changed) != 1 || changed[0].OldAmount != 220 || changed[0].NewAmount != 250 {
		t.Fatalf("changed bucket wrong: %+v", changed)
	}
	if len(fresh) != 1 || fresh[0].Category != "new" {
		t.Fatalf("new bucket wrong: %+v", fresh)
	}
}

func TestParseRatesCSV(t *testing.T) {
	csv := "date,rate_id,amount\n2026-07-01,BAR,250.50\n2026-07-02,BAR,275\n"
	rows, err := parseRatesCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("parseRatesCSV: %v", err)
	}
	if len(rows) != 2 || rows[0].NewAmount != 250.50 || rows[1].RateID != "BAR" {
		t.Fatalf("rows: %+v", rows)
	}
	if _, err := parseRatesCSV(strings.NewReader("date,rate_id\n2026-07-01,BAR\n")); err == nil {
		t.Fatalf("expected error for missing 'amount' column")
	}
}

func TestResolveEffectiveRestriction(t *testing.T) {
	candidates := []applicableRestriction{
		{Scope: "house", RestrictionType: "min-stay", Value: 1},
		{Scope: "rate", RestrictionType: "min-stay", Value: 2},
		{Scope: "room-rate", RestrictionType: "min-stay", Value: 3},
		{Scope: "rate-type", RestrictionType: "min-stay", Value: 4},
	}
	winner := resolveEffectiveRestriction(candidates)
	if winner == nil || winner.Scope != "room-rate" {
		t.Fatalf("expected room-rate winner, got %+v", winner)
	}
	if resolveEffectiveRestriction(nil) != nil {
		t.Fatalf("nil input should yield nil")
	}
}

func TestComputeKPI(t *testing.T) {
	cases := []struct {
		name                         string
		sold, available              int
		revenue                      float64
		wantOcc, wantADR, wantRevPAR float64
	}{
		{"normal", 80, 100, 20000, 0.8, 250, 200},
		{"empty", 0, 100, 0, 0, 0, 0},
		{"no_inventory", 0, 0, 0, 0, 0, 0},
		{"sold_no_revenue", 50, 100, 0, 0.5, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			occ, adr, revpar := computeKPI(tc.sold, tc.available, tc.revenue)
			if !near(occ, tc.wantOcc) || !near(adr, tc.wantADR) || !near(revpar, tc.wantRevPAR) {
				t.Fatalf("computeKPI(%d,%d,%v) = (%v,%v,%v); want (%v,%v,%v)",
					tc.sold, tc.available, tc.revenue, occ, adr, revpar,
					tc.wantOcc, tc.wantADR, tc.wantRevPAR)
			}
		})
	}
}

func TestParseChangedSince(t *testing.T) {
	cases := map[string]time.Duration{
		"1h":  time.Hour,
		"30m": 30 * time.Minute,
		"2d":  48 * time.Hour,
		"45s": 45 * time.Second,
	}
	for in, want := range cases {
		got, err := parseChangedSince(in)
		if err != nil {
			t.Fatalf("parseChangedSince(%q): %v", in, err)
		}
		if got != want {
			t.Fatalf("parseChangedSince(%q) = %v, want %v", in, got, want)
		}
	}
	if _, err := parseChangedSince(""); err == nil {
		t.Fatalf("expected error for empty input")
	}
	if _, err := parseChangedSince("garbage"); err == nil {
		t.Fatalf("expected error for garbage input")
	}
}

func TestDateRange(t *testing.T) {
	got := dateRange("2026-04-01", "2026-04-03")
	want := []string{"2026-04-01", "2026-04-02", "2026-04-03"}
	if len(got) != len(want) {
		t.Fatalf("dateRange len = %d, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("dateRange[%d] = %s, want %s", i, got[i], want[i])
		}
	}
	if dateRange("bad", "2026-04-03") != nil {
		t.Fatalf("invalid input should yield nil")
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
