package connect

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// TestExecHelperProcess is invoked as a child process by ExecRunner tests when
// CONNECT_EXEC_HELPER is set.
func TestExecHelperProcess(t *testing.T) {
	mode := os.Getenv("CONNECT_EXEC_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "output":
		_, _ = os.Stdout.WriteString("stdout line\n")
		_, _ = os.Stderr.WriteString("stderr line\n")
		os.Exit(0)
	case "fail":
		_, _ = os.Stderr.WriteString("boom\n")
		os.Exit(3)
	case "large":
		chunk := bytes.Repeat([]byte("x"), 4096)
		for i := 0; i < 300; i++ {
			_, _ = os.Stdout.Write(chunk)
		}
		os.Exit(0)
	case "sleep":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	default:
		os.Exit(2)
	}
}

func runExecHelper(t *testing.T, ctx context.Context, mode string) ([]byte, error) {
	t.Helper()
	t.Setenv("CONNECT_EXEC_HELPER", mode)
	return ExecRunner{}.Run(ctx, os.Args[0], "-test.run=^TestExecHelperProcess$", "--")
}

func TestExecRunnerCombinedOutput(t *testing.T) {
	out, err := runExecHelper(t, context.Background(), "output")
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "stdout line") || !strings.Contains(s, "stderr line") {
		t.Fatalf("expected combined stdout/stderr, got %q", s)
	}
}

func TestExecRunnerNonZeroExit(t *testing.T) {
	out, err := runExecHelper(t, context.Background(), "fail")
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
	if !strings.Contains(string(out), "boom") {
		t.Fatalf("expected output to include stderr, got %q", out)
	}
}

func TestExecRunnerCapsOutput(t *testing.T) {
	out, err := runExecHelper(t, context.Background(), "large")
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(out) != maxOutputBytes {
		t.Fatalf("len(out) = %d want %d", len(out), maxOutputBytes)
	}
	if out[0] != 'x' || out[len(out)-1] != 'x' {
		t.Fatal("unexpected capped output contents")
	}
}

func TestExecRunnerContextCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := runExecHelper(t, ctx, "sleep")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("cancellation took too long: %v", elapsed)
	}
}

func TestExecRunnerMissingBinary(t *testing.T) {
	out, err := (ExecRunner{}).Run(context.Background(), "phoneglide-definitely-missing-binary")
	if err == nil {
		t.Fatal("expected error for missing binary")
	}
	if len(out) != 0 {
		t.Fatalf("expected no output, got %q", out)
	}
}

func TestExecRunnerNilContext(t *testing.T) {
	t.Setenv("CONNECT_EXEC_HELPER", "output")
	out, err := (ExecRunner{}).Run(nil, os.Args[0], "-test.run=^TestExecHelperProcess$", "--")
	if err != nil {
		t.Fatalf("Run with nil context error: %v", err)
	}
	if !strings.Contains(string(out), "stdout line") {
		t.Fatalf("unexpected output %q", out)
	}
}
