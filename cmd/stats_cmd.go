package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
)

// statsGiB is one gibibyte; stats output reports bytes in GB using 1024^3,
// matching the --profile output (7.4).
const statsGiB = 1024 * 1024 * 1024

// formatStatsGB renders a byte count as "%.1f GB".
func formatStatsGB(b uint64) string {
	return fmt.Sprintf("%.1f GB", float64(b)/statsGiB)
}

// pct renders a percentage, or "N/A" for the -1 sentinel.
func pct(v float64) string {
	if v < 0 {
		return "N/A"
	}
	return fmt.Sprintf("%.0f%%", v)
}

// matchesModel reports whether a record belongs to the requested model. A query
// without a tag (no ':') matches every tag of that model.
func matchesModel(recModel, query string) bool {
	if query == "" {
		return true
	}
	if strings.Contains(query, ":") {
		return recModel == query
	}
	base := recModel
	if i := strings.Index(recModel, ":"); i >= 0 {
		base = recModel[:i]
	}
	return base == query
}

// modelSummary is one row of the per-model average table.
type modelSummary struct {
	Model      string
	Runs       int
	EvalRate   float64
	CPUAvg     float64
	CPUPeak    float64
	RAMPeak    uint64
	GPUAvg     float64 // -1 if every run was N/A
	GPUPeak    float64 // -1 if every run was N/A
	GPUMemPeak uint64
}

// summarizeByModel averages each metric per model, sorted by model name. GPU
// averages ignore N/A (-1) runs; a model with only N/A runs reports -1.
func summarizeByModel(recs []StatsRecord) []modelSummary {
	type acc struct {
		runs                  int
		rate, cpuAvg, cpuPeak float64
		ram, gpuMem           float64
		gpuAvgSum, gpuPeakSum float64
		gpuAvgN, gpuPeakN     int
	}
	byModel := map[string]*acc{}
	for _, r := range recs {
		a := byModel[r.Model]
		if a == nil {
			a = &acc{}
			byModel[r.Model] = a
		}
		a.runs++
		a.rate += r.EvalRate
		a.cpuAvg += r.CPUAvg
		a.cpuPeak += r.CPUPeak
		a.ram += float64(r.RAMPeak)
		a.gpuMem += float64(r.GPUMemPeak)
		if r.GPUAvg >= 0 {
			a.gpuAvgSum += r.GPUAvg
			a.gpuAvgN++
		}
		if r.GPUPeak >= 0 {
			a.gpuPeakSum += r.GPUPeak
			a.gpuPeakN++
		}
	}

	out := make([]modelSummary, 0, len(byModel))
	for model, a := range byModel {
		n := float64(a.runs)
		s := modelSummary{
			Model:      model,
			Runs:       a.runs,
			EvalRate:   a.rate / n,
			CPUAvg:     a.cpuAvg / n,
			CPUPeak:    a.cpuPeak / n,
			RAMPeak:    uint64(a.ram/n + 0.5),
			GPUMemPeak: uint64(a.gpuMem/n + 0.5),
			GPUAvg:     -1,
			GPUPeak:    -1,
		}
		if a.gpuAvgN > 0 {
			s.GPUAvg = a.gpuAvgSum / float64(a.gpuAvgN)
		}
		if a.gpuPeakN > 0 {
			s.GPUPeak = a.gpuPeakSum / float64(a.gpuPeakN)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Model < out[j].Model })
	return out
}

func newStatsTable() *tablewriter.Table {
	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	table.SetAlignment(tablewriter.ALIGN_LEFT)
	table.SetHeaderLine(false)
	table.SetBorder(false)
	table.SetNoWhiteSpace(true)
	table.SetTablePadding("    ")
	return table
}

// StatsHandler implements `ollama stats [MODEL]`. It reads only the local
// records file, so no running server is required.
func StatsHandler(cmd *cobra.Command, args []string) error {
	path, err := statsFilePath()
	if err != nil {
		return err
	}

	if clear, _ := cmd.Flags().GetBool("clear"); clear {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			fmt.Println("No profile records to clear.")
			return nil
		}
		bak := path + ".bak"
		if err := os.Rename(path, bak); err != nil {
			return err
		}
		fmt.Printf("Cleared profile records (backed up to %s).\n", bak)
		return nil
	}

	recs, err := loadStats(path)
	if err != nil {
		return err
	}

	query := ""
	if len(args) > 0 {
		query = args[0]
	}
	filtered := recs[:0:0]
	for _, r := range recs {
		if matchesModel(r.Model, query) {
			filtered = append(filtered, r)
		}
	}

	if len(filtered) == 0 {
		fmt.Println("No profile records yet. Run 'ollama run MODEL --profile' first.")
		return nil
	}

	summaryOnly, _ := cmd.Flags().GetBool("summary")
	limit, _ := cmd.Flags().GetInt("limit")

	if !summaryOnly {
		rows := filtered
		if limit > 0 && len(rows) > limit {
			rows = rows[len(rows)-limit:] // most recent N
		}
		table := newStatsTable()
		table.SetHeader([]string{
			"TIME", "MODEL", "PROMPT", "TOKENS/S",
			"CPU AVG", "CPU PEAK", "RAM PEAK", "GPU AVG", "GPU PEAK", "GPU MEM",
		})
		for _, r := range rows {
			table.Append([]string{
				r.Time.Format("2006-01-02 15:04"),
				r.Model,
				r.Prompt,
				fmt.Sprintf("%.1f", r.EvalRate),
				pct(r.CPUAvg), pct(r.CPUPeak), formatStatsGB(r.RAMPeak),
				pct(r.GPUAvg), pct(r.GPUPeak), formatStatsGB(r.GPUMemPeak),
			})
		}
		table.Render()
		fmt.Println()
	}

	summary := summarizeByModel(filtered)
	table := newStatsTable()
	table.SetHeader([]string{
		"MODEL", "RUNS", "TOKENS/S",
		"CPU AVG", "CPU PEAK", "RAM PEAK", "GPU AVG", "GPU PEAK", "GPU MEM",
	})
	for _, s := range summary {
		table.Append([]string{
			s.Model,
			fmt.Sprintf("%d", s.Runs),
			fmt.Sprintf("%.1f", s.EvalRate),
			pct(s.CPUAvg), pct(s.CPUPeak), formatStatsGB(s.RAMPeak),
			pct(s.GPUAvg), pct(s.GPUPeak), formatStatsGB(s.GPUMemPeak),
		})
	}
	table.Render()
	return nil
}

// statsCommand builds the `ollama stats` cobra command. No server heartbeat is
// attached because reading local records needs no running server.
func statsCommand() *cobra.Command {
	statsCmd := &cobra.Command{
		Use:   "stats [MODEL]",
		Short: "Show saved --profile measurements",
		Args:  cobra.MaximumNArgs(1),
		RunE:  StatsHandler,
	}
	statsCmd.Flags().Int("limit", 20, "Show only the most recent N records")
	statsCmd.Flags().Bool("summary", false, "Show only the per-model average table")
	statsCmd.Flags().Bool("clear", false, "Back up and clear the records file")
	return statsCmd
}
