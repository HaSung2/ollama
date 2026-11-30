package cmd

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestSummarizeByModel(t *testing.T) {
	recs := []StatsRecord{
		{Model: "b:1", EvalRate: 10, CPUAvg: 20, CPUPeak: 40, RAMPeak: 2 * statsGiB, GPUAvg: 50, GPUPeak: 60, GPUMemPeak: 1 * statsGiB},
		{Model: "b:1", EvalRate: 30, CPUAvg: 40, CPUPeak: 60, RAMPeak: 4 * statsGiB, GPUAvg: -1, GPUPeak: -1, GPUMemPeak: 0},
		{Model: "a:1", EvalRate: 20, CPUAvg: 10, CPUPeak: 10, RAMPeak: 1 * statsGiB, GPUAvg: -1, GPUPeak: -1},
		{Model: "a:1", EvalRate: 40, CPUAvg: 30, CPUPeak: 30, RAMPeak: 3 * statsGiB, GPUAvg: -1, GPUPeak: -1},
		{Model: "a:1", EvalRate: 60, CPUAvg: 50, CPUPeak: 50, RAMPeak: 5 * statsGiB, GPUAvg: -1, GPUPeak: -1},
	}
	sums := summarizeByModel(recs)
	if len(sums) != 2 {
		t.Fatalf("got %d models, want 2", len(sums))
	}
	if sums[0].Model != "a:1" || sums[1].Model != "b:1" {
		t.Fatalf("models not sorted: %q, %q", sums[0].Model, sums[1].Model)
	}
	a := sums[0]
	if a.Runs != 3 || a.EvalRate != 40 || a.CPUAvg != 30 || a.RAMPeak != 3*statsGiB {
		t.Errorf("a:1 summary wrong: %+v", a)
	}
	if a.GPUAvg != -1 || a.GPUPeak != -1 {
		t.Errorf("a:1 GPU should be N/A (all -1): %+v", a)
	}
	b := sums[1]
	if b.Runs != 2 || b.EvalRate != 20 {
		t.Errorf("b:1 runs/rate wrong: %+v", b)
	}
	if b.GPUAvg != 50 || b.GPUPeak != 60 {
		t.Errorf("b:1 GPU avg should exclude the N/A run: %+v", b)
	}
}

func TestMatchesModel(t *testing.T) {
	cases := []struct {
		rec, query string
		want       bool
	}{
		{"llama3.2:3b", "", true},
		{"llama3.2:3b", "llama3.2", true}, // tagless matches any tag
		{"llama3.2:1b", "llama3.2", true},
		{"llama3.2:3b", "llama3.2:3b", true},  // exact
		{"llama3.2:3b", "llama3.2:1b", false}, // wrong tag
		{"llama3.2:3b", "llama3.1", false},
	}
	for _, c := range cases {
		if got := matchesModel(c.rec, c.query); got != c.want {
			t.Errorf("matchesModel(%q, %q) = %v, want %v", c.rec, c.query, got, c.want)
		}
	}
}

func TestPctFormatting(t *testing.T) {
	if pct(-1) != "N/A" {
		t.Errorf("pct(-1) = %q, want N/A", pct(-1))
	}
	if pct(0) != "0%" || pct(71) != "71%" {
		t.Errorf("pct rounding wrong: %q %q", pct(0), pct(71))
	}
}

func TestStatsCommandRegistered(t *testing.T) {
	root := NewCLI()
	var statsCmd *cobra.Command
	for _, c := range root.Commands() {
		if c.Name() == "stats" {
			statsCmd = c
			break
		}
	}
	if statsCmd == nil {
		t.Fatal("stats command not found")
	}
	if statsCmd.PreRunE != nil {
		t.Error("stats should not have a PreRunE (no server needed)")
	}
	for _, name := range []string{"limit", "summary", "clear"} {
		if statsCmd.Flags().Lookup(name) == nil {
			t.Errorf("stats missing --%s flag", name)
		}
	}
}
