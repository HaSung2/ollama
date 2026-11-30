package cmd

import (
	"fmt"
	"os"

	"github.com/ollama/ollama/api"
)

// saveProfileStats appends a record for one --profile response (J-4). Responses
// with no samples are skipped, and a save failure only warns so it never fails
// the run.
func saveProfileStats(model, prompt string, m api.Metrics, res ProfileResult) {
	if res.Samples == 0 {
		return
	}
	path, err := statsFilePath()
	if err != nil {
		return
	}
	rec := newStatsRecord(model, prompt, m, res)
	if err := appendStats(path, rec); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not save profile stats: %v\n", err)
	}
}

// lastUserContent returns the content of the last user message, used as the
// saved prompt for chat profiling.
func lastUserContent(msgs []api.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return msgs[i].Content
		}
	}
	return ""
}
