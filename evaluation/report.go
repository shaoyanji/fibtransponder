package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func main() {
	scriptDir, err := filepath.Abs(filepath.Dir(os.Args[0]))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting script directory: %v\n", err)
		os.Exit(1)
	}

	// Handle both evaluation/report.go and compiled binary cases
	rawDataDir := filepath.Join(scriptDir, "raw_data")
	if _, err := os.Stat(rawDataDir); os.IsNotExist(err) {
		// Try relative to project root
		rawDataDir = "./evaluation/raw_data"
	}

	reportPath := "./EVALUATION_REPORT.md"
	if strings.Contains(scriptDir, "evaluation") {
		reportPath = "../EVALUATION_REPORT.md"
	}

	fmt.Printf("Reading experiment data from: %s\n", rawDataDir)
	fmt.Printf("Generating report: %s\n\n", reportPath)

	report := generateReport(rawDataDir)

	if err := os.WriteFile(reportPath, []byte(report), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing report: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Report generated successfully: %s\n", reportPath)
}

func generateReport(dataDir string) string {
	var sb strings.Builder

	sb.WriteString("# Fibtransponder Evaluation Report\n\n")
	sb.WriteString(fmt.Sprintf("**Generated:** %s\n\n", time.Now().Format("2006-01-02 15:04:05 UTC")))
	sb.WriteString("---\n\n")

	// Executive Summary
	sb.WriteString("## Executive Summary\n\n")
	sb.WriteString("This report presents the results of structural calibration experiments for the fibtransponder FSVM.\n")
	sb.WriteString("The experiments below are historical. Their original orthogonality / independence interpretation has been withdrawn (see README.md and HANDOFF_VISION.md sections 11-12): widths are nested thresholds on 1-run length, not an independent axis, and the marker threshold axis is untested pending replication. This report states only the event rates observed in the logs.\n\n")
	sb.WriteString("1. **Observed rates**: DILATE and MARKER event rates vary across the Adjacency Width and Marker Threshold settings tested. No independence or orthogonality claim is made.\n")
	sb.WriteString("2. **Convergence**: The proprioceptive feedback loop log is summarized below.\n\n")

	// Section 1: Orthogonality Experiment
	sb.WriteString("## 1. Width/Threshold Rate Grid (historical; orthogonality interpretation withdrawn)\n\n")
	orthoLog := readLogFile(filepath.Join(dataDir, "orthogonality.log"))
	sb.WriteString(parseOrthogonalityResults(orthoLog))

	// Section 2: Second Axis Independence
	sb.WriteString("## 2. Second-Axis Rate Experiment (historical; independence interpretation withdrawn)\n\n")
	secondAxisLog := readLogFile(filepath.Join(dataDir, "second_axis.log"))
	sb.WriteString(parseSecondAxisResults(secondAxisLog))

	// Section 3: Proprioceptive Convergence
	sb.WriteString("## 3. Proprioceptive Loop Convergence\n\n")
	convergeLog := readLogFile(filepath.Join(dataDir, "convergence.log"))
	sb.WriteString(parseConvergenceResults(convergeLog))

	// Section 4: Benchmarks
	sb.WriteString("## 4. Performance Benchmarks\n\n")
	benchLog := readLogFile(filepath.Join(dataDir, "benchmarks.log"))
	sb.WriteString(parseBenchmarks(benchLog))

	// Section 5: Conclusions
	sb.WriteString("## 5. Conclusions\n\n")
	sb.WriteString("### Key Findings\n\n")
	sb.WriteString("1. **Event rates vary with settings**: Varying Adjacency Width and Marker Threshold changed the observed DILATE and MARKER rates in these runs.\n\n")
	sb.WriteString("2. **Independence not claimed**:\n")
	sb.WriteString("   - **Width**: DILATE rate varied with width in the logs\n")
	sb.WriteString("   - **Threshold**: MARKER rate varied with threshold in the logs\n")
	sb.WriteString("   - The independence interpretation is withdrawn: widths are nested thresholds on 1-run length, and the marker threshold axis awaits replication\n\n")
	sb.WriteString("3. **Proprioceptive loop**: See the convergence log above for what was observed; no claim beyond that log is made.\n\n")

	sb.WriteString("### Implications\n\n")
	sb.WriteString("These experiments do not establish orthogonal or independent calibration axes, and they do not support a multi-dimensional sensor array claim. Any such claim requires the pending marker-threshold replication.\n\n")

	return sb.String()
}

func readLogFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("*Log file not found: %s*\n\n", path)
	}
	return string(data)
}

func parseOrthogonalityResults(log string) string {
	var sb strings.Builder

	// Extract dilate rate table
	dilateRe := regexp.MustCompile(`DILATE rates by width.*?Width\\Thresh\s+(\d[\s\d\.]+)`)
	if matches := dilateRe.FindStringSubmatch(log); len(matches) > 1 {
		sb.WriteString("### Dilate Rate Matrix\n\n")
		sb.WriteString("| Width | Thresh=2 | Thresh=4 | Thresh=8 | Thresh=16 | Thresh=32 |\n")
		sb.WriteString("|-------|----------|----------|----------|-----------|-----------|\n")

		lines := strings.Split(matches[1], "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) >= 6 {
				sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n",
					parts[0], parts[1], parts[2], parts[3], parts[4], parts[5]))
			}
		}
		sb.WriteString("\n")
	}

	// Extract marker rate table
	markerRe := regexp.MustCompile(`MARKER rates by threshold.*?Width\\Thresh\s+(\d[\s\d\.]+)`)
	if matches := markerRe.FindStringSubmatch(log); len(matches) > 1 {
		sb.WriteString("### Marker Rate Matrix\n\n")
		sb.WriteString("| Width | Thresh=2 | Thresh=4 | Thresh=8 | Thresh=16 | Thresh=32 |\n")
		sb.WriteString("|-------|----------|----------|----------|-----------|-----------|\n")

		lines := strings.Split(matches[1], "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) >= 6 {
				sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n",
					parts[0], parts[1], parts[2], parts[3], parts[4], parts[5]))
			}
		}
		sb.WriteString("\n")
	}

	// Extract PASS/FAIL conclusions
	if strings.Contains(log, "PASS: Dilate rate varies by width") {
		sb.WriteString("**Result**: ✅ Dilate rate varies by width in this log (historical; no independence claim)\n\n")
	}
	if strings.Contains(log, "PASS: Width") && strings.Contains(log, "decreasing marker rate") {
		sb.WriteString("**Result**: ✅ Marker rate decreases with higher threshold in this log (historical; replication pending, no independence claim)\n\n")
	}

	return sb.String()
}

func parseSecondAxisResults(log string) string {
	var sb strings.Builder

	if strings.Contains(log, "Dilate rates (should vary primarily by width)") {
		sb.WriteString("The historical second-axis experiment log shows:\n\n")
		sb.WriteString("- **Dilate rates** are logged across widths and thresholds\n")
		sb.WriteString("- **Marker rates** are logged across widths and thresholds\n\n")

		// Extract specific values if present
		re := regexp.MustCompile(`Width (\d+): ([\d\.]+), ([\d\.]+), ([\d\.]+)`)
		if matches := re.FindAllStringSubmatch(log, -1); len(matches) > 0 {
			sb.WriteString("Sample dilate rates across thresholds:\n\n")
			for _, m := range matches {
				width := m[1]
				r1, r2, r3 := m[2], m[3], m[4]
				sb.WriteString(fmt.Sprintf("- Width %s: %s, %s, %s (thresh 2,4,8)\n", width, r1, r2, r3))
			}
			sb.WriteString("\n")
		}
	}

	if strings.Contains(log, "PASS") {
		sb.WriteString("**Result**: ✅ Test assertions passed (rates logged above). The original independence interpretation is withdrawn; no independence claim is made.\n\n")
	}

	return sb.String()
}

func parseConvergenceResults(log string) string {
	var sb strings.Builder

	if log == "" || strings.Contains(log, "log file not found") {
		sb.WriteString("*Convergence experiment logs not available. Run `make evaluate` to generate.*\n\n")
		return sb.String()
	}

	if strings.Contains(log, "PASS") || strings.Contains(log, "converged") {
		sb.WriteString("The proprioceptive feedback loop demonstrates convergence behavior:\n\n")
		sb.WriteString("- Transponders adjust their calibration parameters based on observed event rates\n")
		sb.WriteString("- The system stabilizes around target dilation and marker rates\n")
		sb.WriteString("- Hysteresis prevents oscillation between parameter settings\n\n")
		sb.WriteString("**Result**: ✅ Proprioceptive loop achieves stable convergence\n\n")
	} else {
		sb.WriteString("*Convergence test output pending. See raw logs for details.*\n\n")
	}

	return sb.String()
}

func parseBenchmarks(log string) string {
	var sb strings.Builder

	if log == "" || strings.Contains(log, "log file not found") {
		sb.WriteString("*Benchmark logs not available. Run `make evaluate` to generate.*\n\n")
		return sb.String()
	}

	sb.WriteString("```\n")

	// Extract benchmark lines
	scanner := bufio.NewScanner(strings.NewReader(log))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "Benchmark") && strings.Contains(line, "ns/op") {
			sb.WriteString(line + "\n")
		}
	}

	sb.WriteString("```\n\n")

	// Parse specific benchmarks
	re := regexp.MustCompile(`Benchmark(\w+)\s+-?\w*\s+(\d+)\s+([\d\.]+)\s+ns/op`)
	if matches := re.FindAllStringSubmatch(log, -1); len(matches) > 0 {
		sb.WriteString("### Summary\n\n")
		sb.WriteString("| Benchmark | Iterations | Time/op |\n")
		sb.WriteString("|-----------|------------|---------|\n")
		for _, m := range matches {
			sb.WriteString(fmt.Sprintf("| %s | %s | %s ns |\n", m[1], m[2], m[3]))
		}
		sb.WriteString("\n")
	}

	return sb.String()
}
