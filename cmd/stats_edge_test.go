package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// N-2 경계값 테스트. stats_test.go / stats_cmd_test.go 가 이미 다루는
// (없는·깨진 파일, prompt 자르기, 큰 줄, summarizeByModel/matchesModel 기본)과
// 겹치지 않는 경계 상황만 보강한다. captureStdout 헬퍼는 cmd_test.go 공용.

// 빈 파일(0바이트)과 공백/빈 줄만 있는 파일은 기록 0개로 읽힌다.
func TestStatsLoadEmptyAndBlankLines(t *testing.T) {
	dir := t.TempDir()

	empty := filepath.Join(dir, "empty.jsonl")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if recs, err := loadStats(empty); err != nil || len(recs) != 0 {
		t.Fatalf("empty file: got %d records, err %v; want 0, nil", len(recs), err)
	}

	blank := filepath.Join(dir, "blank.jsonl")
	if err := os.WriteFile(blank, []byte("\n   \n\t\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if recs, err := loadStats(blank); err != nil || len(recs) != 0 {
		t.Fatalf("blank lines: got %d records, err %v; want 0, nil", len(recs), err)
	}
}

// 입력이 없으면 집계도 빈 결과다.
func TestStatsSummarizeEmpty(t *testing.T) {
	if got := summarizeByModel(nil); len(got) != 0 {
		t.Fatalf("summarizeByModel(nil) = %d rows, want 0", len(got))
	}
	if got := summarizeByModel([]StatsRecord{}); len(got) != 0 {
		t.Fatalf("summarizeByModel(empty) = %d rows, want 0", len(got))
	}
}

// GPU 값이 전부 N/A(-1)인 모델은 평균도 -1, RAM·GPU 메모리는 반올림 평균이다.
func TestStatsSummarizeGPUAllNAAndRounding(t *testing.T) {
	recs := []StatsRecord{
		{Model: "m:1", EvalRate: 10, CPUAvg: 10, CPUPeak: 20, RAMPeak: 1, GPUAvg: -1, GPUPeak: -1, GPUMemPeak: 1},
		{Model: "m:1", EvalRate: 20, CPUAvg: 20, CPUPeak: 40, RAMPeak: 2, GPUAvg: -1, GPUPeak: -1, GPUMemPeak: 2},
	}
	got := summarizeByModel(recs)
	if len(got) != 1 {
		t.Fatalf("got %d rows, want 1", len(got))
	}
	s := got[0]
	if s.GPUAvg != -1 || s.GPUPeak != -1 {
		t.Errorf("GPU should stay -1 when every run is N/A: avg %v peak %v", s.GPUAvg, s.GPUPeak)
	}
	// (1+2)/2 = 1.5 -> uint64(1.5+0.5) = 2 (반올림)
	if s.RAMPeak != 2 || s.GPUMemPeak != 2 {
		t.Errorf("rounding wrong: RAMPeak %d GPUMemPeak %d, want 2, 2", s.RAMPeak, s.GPUMemPeak)
	}
	if s.Runs != 2 || s.EvalRate != 15 || s.CPUAvg != 15 || s.CPUPeak != 30 {
		t.Errorf("averages wrong: %+v", s)
	}
}

// 기록이 없거나 MODEL 필터에 걸리는 게 없으면 안내 문구를 출력한다.
func TestStatsHandlerNoRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.jsonl")
	t.Setenv("OLLAMA_STATS_FILE", path)

	// 파일 자체가 없는 경우
	out := captureStdout(t, func() {
		if err := StatsHandler(statsCommand(), nil); err != nil {
			t.Fatal(err)
		}
	})
	if want := "No profile records yet"; !strings.Contains(out, want) {
		t.Errorf("missing file: output %q, want it to contain %q", out, want)
	}

	// 기록은 있지만 MODEL 필터에 하나도 안 맞는 경우
	if err := appendStats(path, StatsRecord{Model: "llama3.2:1b", GPUAvg: -1, GPUPeak: -1}); err != nil {
		t.Fatal(err)
	}
	out = captureStdout(t, func() {
		if err := StatsHandler(statsCommand(), []string{"mistral"}); err != nil {
			t.Fatal(err)
		}
	})
	if want := "No profile records yet"; !strings.Contains(out, want) {
		t.Errorf("no filter match: output %q, want it to contain %q", out, want)
	}
}

// --limit 이 기록 수보다 커도 전체를 그대로 출력한다(패닉·슬라이스 오류 없음).
func TestStatsHandlerLimitLargerThanRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.jsonl")
	t.Setenv("OLLAMA_STATS_FILE", path)
	for i := 0; i < 2; i++ {
		if err := appendStats(path, StatsRecord{Model: "llama3.2:1b", EvalRate: 10, GPUAvg: -1, GPUPeak: -1}); err != nil {
			t.Fatal(err)
		}
	}
	cmd := statsCommand()
	if err := cmd.Flags().Set("limit", "100"); err != nil {
		t.Fatal(err)
	}
	out := captureStdout(t, func() {
		if err := StatsHandler(cmd, nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "llama3.2:1b") {
		t.Errorf("limit > records: output should list the model, got %q", out)
	}
}

// --clear 는 파일을 .bak 으로 옮기고, 없으면 안내만 한다.
func TestStatsHandlerClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.jsonl")
	t.Setenv("OLLAMA_STATS_FILE", path)
	if err := appendStats(path, StatsRecord{Model: "m:1", GPUAvg: -1, GPUPeak: -1}); err != nil {
		t.Fatal(err)
	}
	cmd := statsCommand()
	if err := cmd.Flags().Set("clear", "true"); err != nil {
		t.Fatal(err)
	}
	captureStdout(t, func() {
		if err := StatsHandler(cmd, nil); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("원본 파일이 남아있음, .bak 으로 옮겨져야 함")
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Errorf(".bak 백업이 없음: %v", err)
	}
}
