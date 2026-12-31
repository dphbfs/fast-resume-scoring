package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/dphbfs/fast-resume-scoring/internal/adapter/pdftext"
	"github.com/dphbfs/fast-resume-scoring/internal/domain"
	"github.com/dphbfs/fast-resume-scoring/internal/platform/config"
	"github.com/dphbfs/fast-resume-scoring/internal/platform/metrics"
	"github.com/dphbfs/fast-resume-scoring/internal/port"
)

// CheckApp runs the check command: the Resume Checker on an extract result
// and a Resume file.
type CheckApp struct {
	checker  port.ResumeChecker
	recorder *metrics.Recorder
	log      *slog.Logger
	run      config.Run
}

// NewCheckApp builds a CheckApp.
func NewCheckApp(checker port.ResumeChecker, recorder *metrics.Recorder, log *slog.Logger, run config.Run) *CheckApp {
	return &CheckApp{checker: checker, recorder: recorder, log: log, run: run}
}

// Run executes the command with args (without the program name) and returns
// the process exit code.
func (a *CheckApp) Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	reqPath := fs.String("requirements", "", "extract result JSON (schema v1) with the Requirements to check")
	resumePath := fs.String("resume", "", "Resume: .md or .txt in the markdown convention, or .pdf")
	out := fs.String("o", "", "write the coverage JSON to this file instead of stdout")
	quiet := fs.Bool("q", false, "don't print the run summary to stderr")
	debug := fs.String("debug", "", "write the check trace (retrieval options, strength probabilities, accepted and rejected pairs) to this JSON file")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: check -requirements result.json -resume resume.md|resume.pdf [-o coverage.json] [-debug trace.json] [-q]")
		fmt.Fprintln(stderr, "       check -version")
		fmt.Fprintln(stderr, "Sends the resume text and the Requirements to the Jev provider at TYPESAFE_BASE_URL.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if *reqPath == "" || *resumePath == "" || fs.NArg() != 0 {
		fs.Usage()
		return ExitUsage
	}

	reqs, err := readResult(*reqPath)
	if err != nil {
		fmt.Fprintln(stderr, "check:", err)
		return ExitUsage
	}
	resume, err := ReadResume(ctx, *resumePath)
	if err != nil {
		fmt.Fprintln(stderr, "check:", err)
		return ExitUsage
	}

	ctx, cancel := context.WithTimeout(ctx, a.run.Deadline)
	defer cancel()
	result, trace, err := a.checker.Check(ctx, reqs, resume)
	err = deadlineError(err, a.run)
	if !*quiet {
		defer printSummary(a.recorder, a.log, stderr)
	}
	if *debug != "" {
		if werr := writeJSON(trace, *debug, nil); werr != nil {
			fmt.Fprintln(stderr, "check: debug:", werr)
			return ExitError
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "check:", err)
		return ExitError
	}
	if err := writeJSON(result, *out, stdout); err != nil {
		fmt.Fprintln(stderr, "check:", err)
		return ExitError
	}
	return ExitOK
}

// readResult loads an extract result (schema v1).
func readResult(path string) (domain.Result, error) {
	raw, err := readLimited(path, maxResultBytes)
	if err != nil {
		return domain.Result{}, err
	}
	res, err := ParseResult(raw)
	if err != nil {
		return domain.Result{}, fmt.Errorf("%s: %w", path, err)
	}
	return res, nil
}

// ParseResult decodes and validates an extract result (schema v1).
func ParseResult(raw []byte) (domain.Result, error) {
	var res domain.Result
	if err := json.Unmarshal(raw, &res); err != nil {
		return domain.Result{}, err
	}
	return PrepareResult(res)
}

// PrepareResult validates an extract result (schema v1) and fills each
// Context Sentence's Ref from its map key.
func PrepareResult(res domain.Result) (domain.Result, error) {
	if res.SchemaVersion != domain.SchemaVersion {
		return domain.Result{}, fmt.Errorf("schema_version %q, want %q", res.SchemaVersion, domain.SchemaVersion)
	}
	if err := res.Validate(); err != nil {
		return domain.Result{}, fmt.Errorf("invalid result: %w", err)
	}
	for ref, s := range res.Context {
		s.Ref = ref
		res.Context[ref] = s
	}
	return res, nil
}

// ReadResume loads a .md, .txt, or .pdf Resume. A PDF's text is extracted
// in a child process (see pdftext) and goes through the same pipeline.
func ReadResume(ctx context.Context, path string) (domain.Resume, error) {
	var text string
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md":
		raw, err := readInput(path)
		if err != nil {
			return domain.Resume{}, err
		}
		text = string(raw)
	case ".pdf":
		raw, err := readLimited(path, pdftext.MaxBytes)
		if err != nil {
			return domain.Resume{}, err
		}
		text, err = pdftext.Extract(ctx, raw, MaxInputBytes)
		if errors.Is(err, pdftext.ErrTooLarge) {
			return domain.Resume{}, fmt.Errorf("%s: text larger than the %d KiB input limit", path, MaxInputBytes>>10)
		}
		if err != nil {
			return domain.Resume{}, fmt.Errorf("%s: %w", path, err)
		}
	default:
		return domain.Resume{}, fmt.Errorf("%s: expected a .md, .txt, or .pdf file", path)
	}
	if strings.TrimSpace(text) == "" {
		return domain.Resume{}, fmt.Errorf("%s: file is empty", path)
	}
	return domain.Resume{Text: text}, nil
}
