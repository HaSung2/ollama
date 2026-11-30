package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ollama/ollama/api"
)

func TestStatsFilePath(t *testing.T) {
	t.Run("environment override", func(t *testing.T) {
		want := filepath.Join(t.TempDir(), "custom-stats.jsonl")
		t.Setenv("OLLAMA_STATS_FILE", want)

		got, err := statsFilePath()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("statsFilePath() = %q, want %q", got, want)
		}
	})

	t.Run("default path", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("OLLAMA_STATS_FILE", "")
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		got, err := statsFilePath()
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(home, ".ollama", "stats.jsonl")
		if got != want {
			t.Fatalf("statsFilePath() = %q, want %q", got, want)
		}
	})
}

func TestNewStatsRecord(t *testing.T) {
	prompt := strings.Repeat("한", 38) + "\r\n" + "😀extra"
	metrics := api.Metrics{
		EvalCount:     25,
		EvalDuration:  2 * time.Second,
		TotalDuration: 1499 * time.Millisecond,
	}
	result := ProfileResult{
		OS:         "darwin",
		CPUAvg:     38.2,
		CPUPeak:    71,
		RAMPeak:    12025908224,
		GPUAvg:     92.1,
		GPUPeak:    100,
		GPUMemPeak: 2791728742,
	}

	record := newStatsRecord("llama3.2:3b", prompt, metrics, result)

	if record.Time.IsZero() {
		t.Error("Time is zero")
	}
	if record.Model != "llama3.2:3b" {
		t.Errorf("Model = %q, want llama3.2:3b", record.Model)
	}
	wantPrompt := strings.Repeat("한", 38) + " 😀"
	if record.Prompt != wantPrompt {
		t.Errorf("Prompt = %q, want %q", record.Prompt, wantPrompt)
	}
	if record.OS != result.OS {
		t.Errorf("OS = %q, want %q", record.OS, result.OS)
	}
	if record.EvalCount != 25 || record.EvalRate != 12.5 || record.TotalMs != 1499 {
		t.Errorf("metrics fields = count %d, rate %v, total %d; want 25, 12.5, 1499", record.EvalCount, record.EvalRate, record.TotalMs)
	}
	if record.CPUAvg != result.CPUAvg || record.CPUPeak != result.CPUPeak ||
		record.RAMPeak != result.RAMPeak || record.GPUAvg != result.GPUAvg ||
		record.GPUPeak != result.GPUPeak || record.GPUMemPeak != result.GPUMemPeak {
		t.Errorf("profile fields do not match result: %+v", record)
	}

	zeroDuration := newStatsRecord("model", "prompt", api.Metrics{EvalCount: 25}, result)
	if zeroDuration.EvalRate != 0 {
		t.Errorf("EvalRate with zero duration = %v, want 0", zeroDuration.EvalRate)
	}
}

func TestStatsAppendAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "stats.jsonl")
	records := []StatsRecord{
		{
			Time:       time.Date(2026, time.November, 20, 14, 3, 11, 0, time.FixedZone("JST", 9*60*60)),
			Model:      "llama3.2:3b",
			Prompt:     "first prompt",
			OS:         "darwin",
			EvalCount:  198,
			EvalRate:   24.8,
			TotalMs:    8120,
			CPUAvg:     38.2,
			CPUPeak:    71,
			RAMPeak:    12025908224,
			GPUAvg:     92.1,
			GPUPeak:    100,
			GPUMemPeak: 2791728742,
		},
		{
			Time:      time.Date(2026, time.November, 21, 10, 0, 0, 0, time.UTC),
			Model:     "qwen3:8b",
			Prompt:    "second prompt",
			OS:        "windows",
			EvalCount: 42,
		},
	}

	for _, record := range records {
		if err := appendStats(path, record); err != nil {
			t.Fatalf("appendStats() error = %v", err)
		}
	}

	got, err := loadStats(path)
	if err != nil {
		t.Fatalf("loadStats() error = %v", err)
	}
	if len(got) != len(records) {
		t.Fatalf("loadStats() returned %d records, want %d", len(got), len(records))
	}
	for i := range records {
		assertStatsRecordEqual(t, got[i], records[i])
	}
}

func TestStatsLoadMissingAndMalformedLines(t *testing.T) {
	missing, err := loadStats(filepath.Join(t.TempDir(), "missing.jsonl"))
	if err != nil {
		t.Fatalf("loadStats() for missing file error = %v", err)
	}
	if missing != nil {
		t.Fatalf("loadStats() for missing file = %#v, want nil", missing)
	}

	path := filepath.Join(t.TempDir(), "stats.jsonl")
	want := StatsRecord{Model: "llama3.2:1b", EvalCount: 12}
	validLine, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	content := append([]byte("{broken json}\n"), validLine...)
	content = append(content, '\n')
	content = append(content, []byte("{also broken}\n")...)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	got, err := loadStats(path)
	if err != nil {
		t.Fatalf("loadStats() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("loadStats() returned %d records, want 1", len(got))
	}
	assertStatsRecordEqual(t, got[0], want)
}

func TestStatsLoadLargeLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.jsonl")
	want := StatsRecord{Prompt: strings.Repeat("x", 70*1024)}
	if err := appendStats(path, want); err != nil {
		t.Fatal(err)
	}

	got, err := loadStats(path)
	if err != nil {
		t.Fatalf("loadStats() error = %v", err)
	}
	if len(got) != 1 || got[0].Prompt != want.Prompt {
		t.Fatalf("loadStats() did not return the large record")
	}
}

func assertStatsRecordEqual(t *testing.T, got, want StatsRecord) {
	t.Helper()

	gotTime, wantTime := got.Time, want.Time
	got.Time = time.Time{}
	want.Time = time.Time{}
	if !reflect.DeepEqual(got, want) || !gotTime.Equal(wantTime) {
		t.Errorf("record mismatch:\n got: %#v\nwant: %#v", got, want)
	}
}
