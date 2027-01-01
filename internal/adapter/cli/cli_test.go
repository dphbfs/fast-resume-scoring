package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dphbfs/fast-resume-scoring/internal/domain"
	"github.com/dphbfs/fast-resume-scoring/internal/platform/metrics"
)

type fakeExtractor struct {
	got domain.JobDescription
}

func (f *fakeExtractor) Extract(_ context.Context, jd domain.JobDescription) (domain.Result, domain.Trace, error) {
	f.got = jd
	return domain.Result{
			SchemaVersion: domain.SchemaVersion,
			Requirements:  []domain.Requirement{{ID: "req_1", Value: "Go", Refs: []domain.Ref{"s1"}, Importance: 0.9}},
		}, domain.Trace{Chunks: []domain.TraceChunk{{Ref: "s1", Text: "Go", Selected: "Go"}}},
		nil
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunWritesResult(t *testing.T) {
	fx := &fakeExtractor{}
	app := New(fx, metrics.NewRecorder(), slog.New(slog.DiscardHandler), testRun)
	path := writeFile(t, "jd.md", "\n# Senior Go Engineer\n\nYou know Go.\n")

	var stdout, stderr bytes.Buffer
	if code := app.Run(context.Background(), []string{"-q", path}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit = %d, stderr: %s", code, stderr.String())
	}
	if fx.got.Title != "Senior Go Engineer" {
		t.Errorf("title = %q, want %q", fx.got.Title, "Senior Go Engineer")
	}
	var res domain.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if len(res.Requirements) != 1 || res.Requirements[0].Value != "Go" {
		t.Errorf("result = %+v", res)
	}
}

func TestExtractStdin(t *testing.T) {
	const job = "\n# Senior Go Engineer\n\nYou know Go.\n"
	for _, tt := range []struct {
		name    string
		text    string
		wantErr string
	}{
		{"posting", job, ""},
		{"at limit", strings.Repeat("a", MaxInputBytes), ""},
		{"too large", strings.Repeat("a", MaxInputBytes+1), "48 KiB input limit"},
		{"blank", "  \n", "empty"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in, err := os.Open(writeFile(t, "stdin", tt.text))
			if err != nil {
				t.Fatal(err)
			}
			previous := os.Stdin
			os.Stdin = in
			t.Cleanup(func() {
				os.Stdin = previous
				_ = in.Close()
			})

			fx := &fakeExtractor{}
			app := New(fx, metrics.NewRecorder(), slog.New(slog.DiscardHandler), testRun)
			var stdout, stderr bytes.Buffer
			code := app.Run(t.Context(), []string{"-q", "-"}, &stdout, &stderr)
			if tt.wantErr != "" {
				if code != ExitUsage || !strings.Contains(stderr.String(), tt.wantErr) || fx.got.Text != "" {
					t.Fatalf("exit %d, stderr %q, want usage error containing %q before extraction", code, stderr.String(), tt.wantErr)
				}
				return
			}
			if code != ExitOK || fx.got != ParseJobDescription(tt.text) {
				t.Fatalf("exit %d, stderr %q, want the same Job Description as file input", code, stderr.String())
			}
		})
	}
}

func TestRunWritesDebugTrace(t *testing.T) {
	app := New(&fakeExtractor{}, metrics.NewRecorder(), slog.New(slog.DiscardHandler), testRun)
	path := writeFile(t, "jd.txt", "Go engineer\nGo.\n")
	tracePath := filepath.Join(t.TempDir(), "trace.json")

	var stdout, stderr bytes.Buffer
	if code := app.Run(context.Background(), []string{"-q", "-debug", tracePath, path}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit = %d, stderr: %s", code, stderr.String())
	}
	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	var tr domain.Trace
	if err := json.Unmarshal(raw, &tr); err != nil || len(tr.Chunks) != 1 || tr.Chunks[0].Selected != "Go" {
		t.Errorf("trace = %s (err %v)", raw, err)
	}
}

func TestRunUsageErrors(t *testing.T) {
	app := New(&fakeExtractor{}, metrics.NewRecorder(), slog.New(slog.DiscardHandler), testRun)
	tests := []struct {
		name string
		args []string
	}{
		{"no file", nil},
		{"wrong extension", []string{writeFile(t, "jd.pdf", "x")}},
		{"empty file", []string{writeFile(t, "jd.txt", "  \n")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := app.Run(context.Background(), tt.args, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("exit = %d, want %d", code, ExitUsage)
			}
		})
	}
}

func TestWantsHelp(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		args []string
		want bool
	}{
		{[]string{"-h"}, true},
		{[]string{"-jd", "job.txt", "--help"}, true},
		{[]string{"-help"}, true},
		{[]string{"job.txt"}, false},
		{[]string{"--", "-h"}, false},
		{nil, false},
	} {
		if got := WantsHelp(tt.args); got != tt.want {
			t.Errorf("WantsHelp(%q) = %v, want %v", tt.args, got, tt.want)
		}
	}
}
