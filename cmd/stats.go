package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ollama/ollama/api"
)

type StatsRecord struct {
	Time       time.Time `json:"time"`
	Model      string    `json:"model"`
	Prompt     string    `json:"prompt"`
	OS         string    `json:"os"`
	EvalCount  int       `json:"eval_count"`
	EvalRate   float64   `json:"eval_rate"`
	TotalMs    int64     `json:"total_ms"`
	CPUAvg     float64   `json:"cpu_avg"`
	CPUPeak    float64   `json:"cpu_peak"`
	RAMPeak    uint64    `json:"ram_peak"`
	GPUAvg     float64   `json:"gpu_avg"`
	GPUPeak    float64   `json:"gpu_peak"`
	GPUMemPeak uint64    `json:"gpu_mem_peak"`
}

func statsFilePath() (string, error) {
	if path := os.Getenv("OLLAMA_STATS_FILE"); path != "" {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get user home directory: %w", err)
	}

	return filepath.Join(home, ".ollama", "stats.jsonl"), nil
}

func newStatsRecord(model, prompt string, m api.Metrics, r ProfileResult) StatsRecord {
	prompt = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(prompt)
	if runes := []rune(prompt); len(runes) > 40 {
		prompt = string(runes[:40])
	}

	var evalRate float64
	if m.EvalDuration > 0 {
		evalRate = float64(m.EvalCount) / m.EvalDuration.Seconds()
	}

	return StatsRecord{
		Time:       time.Now(),
		Model:      model,
		Prompt:     prompt,
		OS:         r.OS,
		EvalCount:  m.EvalCount,
		EvalRate:   evalRate,
		TotalMs:    m.TotalDuration.Milliseconds(),
		CPUAvg:     r.CPUAvg,
		CPUPeak:    r.CPUPeak,
		RAMPeak:    r.RAMPeak,
		GPUAvg:     r.GPUAvg,
		GPUPeak:    r.GPUPeak,
		GPUMemPeak: r.GPUMemPeak,
	}
}

func appendStats(path string, rec StatsRecord) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("marshal stats record: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create stats directory: %w", err)
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open stats file: %w", err)
	}

	line := make([]byte, 0, len(data)+1)
	line = append(line, data...)
	line = append(line, '\n')

	n, writeErr := file.Write(line)
	if writeErr == nil && n != len(line) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		writeErr = fmt.Errorf("write stats record: %w", writeErr)
	}

	if closeErr := file.Close(); closeErr != nil {
		closeErr = fmt.Errorf("close stats file: %w", closeErr)
		writeErr = errors.Join(writeErr, closeErr)
	}

	return writeErr
}

func loadStats(path string) ([]StatsRecord, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open stats file: %w", err)
	}

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var records []StatsRecord
	for scanner.Scan() {
		var rec StatsRecord
		if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
			continue
		}
		records = append(records, rec)
	}

	readErr := scanner.Err()
	if closeErr := file.Close(); closeErr != nil {
		readErr = errors.Join(readErr, closeErr)
	}
	if readErr != nil {
		return nil, fmt.Errorf("read stats file: %w", readErr)
	}

	return records, nil
}
