package eval

import (
	"fmt"
	"strings"
)

// BaselineReport renders a deterministic baseline run: each task's
// independent check, effort, usage and context occupancy, then the total
// observable usage and the data the run cannot supply.
func BaselineReport(results []Result) string {
	var b strings.Builder
	b.WriteString("Baseline report\n\n")
	if len(results) > 0 {
		b.WriteString("Settings\n")
		writeSettings(&b, "Baseline", results[0].Settings)
		fmt.Fprintf(&b, "  Live model: %s\n", yesNo(results[0].Settings.Live))
		if !results[0].Settings.Live {
			b.WriteString("  Latency: unknown (fixture run)\n")
			b.WriteString("  Usage source: recorded provider replies\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("Tasks\n")
	for _, r := range results {
		writeQuality(&b, "  "+r.TaskID, r.Check)
	}

	for _, r := range results {
		fmt.Fprintf(&b, "\nTask %s\n", r.TaskID)
		writeEffort(&b, "  Effort", r)
		writeUsage(&b, "  Usage", r.Usage)
		writeContext(&b, "  Context", r.Context)
	}

	b.WriteString("\nTotal observable usage\n")
	writeUsage(&b, "  Total", TotalUsage(results))

	b.WriteString("\nMissing data\n")
	writeLimits(&b)
	return b.String()
}

// writeLimits states what the evidence does not include.
func writeLimits(b *strings.Builder) {
	b.WriteString("  One trial per setting; repeat live trials to measure variance.\n")
	b.WriteString("  Preparation and coordination costs are not measured.\n")
	b.WriteString("  Child-agent usage: not reported by the direct-API loop.\n")
	b.WriteString("  Allowance: unknown; costs are API-equivalent estimates only.\n")
}

// yesNo names a boolean in a report.
func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
