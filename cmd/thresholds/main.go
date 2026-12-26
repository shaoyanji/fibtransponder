// Command thresholds compares marker rates on the published corpora or raw files.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/shaoyanji/fibtransponder/internal/transponder"
)

func main() {
	padded := flag.Bool("padded", false, "use the zero-padded fixtures")
	extended := flag.Bool("extended", false, "also test linear intervals of 4 through 8 and 16 zeros")
	replicate := flag.Bool("replicate", false, "run the pre-registered threshold replication on two or more files; passing this flag attests that the files are independent, unpadded streams")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: thresholds [-extended] [-padded | file1 file2 ...] | thresholds -replicate file1 file2 ...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if err := run(os.Stdout, flag.Args(), *padded, *extended, *replicate); err != nil {
		fmt.Fprintln(os.Stderr, "thresholds:", err)
		os.Exit(1)
	}
}

func run(w io.Writer, paths []string, padded, extended, replicate bool) error {
	if replicate {
		return runReplication(w, paths, padded, extended)
	}
	classes := transponder.CorpusClasses()
	switch {
	case padded && len(paths) > 0:
		return fmt.Errorf("choose either -padded or input files")
	case padded:
		classes = transponder.PaddedCorpusClasses()
	case len(paths) == 1:
		return fmt.Errorf("supply at least two files to compare")
	case len(paths) > 1:
		classes = make([]transponder.CorpusClass, len(paths))
		for i, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			classes[i] = transponder.CorpusClass{Label: path, Data: data}
		}
	}

	report, err := transponder.RunThresholdExperiment(classes, extended)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

// runReplication treats -replicate as the caller's attestation that the files
// are independent, unpadded streams. Label and source are both the file path.
func runReplication(w io.Writer, paths []string, padded, extended bool) error {
	switch {
	case padded:
		return fmt.Errorf("-replicate cannot be combined with -padded")
	case extended:
		return fmt.Errorf("-replicate cannot be combined with -extended; replication uses its own pre-registered plan")
	case len(paths) < 2:
		return fmt.Errorf("-replicate requires at least two input files")
	}
	classes := make([]transponder.ReplicationClass, len(paths))
	for i, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		classes[i] = transponder.ReplicationClass{Label: path, Source: path, Unpadded: true, Data: data}
	}
	report, err := transponder.RunThresholdReplication(classes)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
