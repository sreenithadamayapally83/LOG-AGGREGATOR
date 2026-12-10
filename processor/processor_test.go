package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProcessLogFile(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "sample.log")

	content := "" +
		"TXNID:1001 | STATUS:SUCCESS | LATENCY:20ms\n" +
		"TXNID:1002 | STATUS:FAILURE | LATENCY:150ms\n" +
		"TS:2026-12-10T10:00:00Z | TXNID:1003 | STATUS:REJECTED | LATENCY:190ms\n" +
		"TXNID:1004 | STATUS:SUCCESS | LATENCY:50ms\n"

	if err := os.WriteFile(logPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write fixture: %v", err)
	}

	metrics, _, err := processLogFile(logPath, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metrics.TotalLogs != 4 {
		t.Errorf("expected 4 total logs, got %d", metrics.TotalLogs)
	}
	if metrics.FailureCount != 2 {
		t.Errorf("expected 2 failures (FAILURE + REJECTED), got %d", metrics.FailureCount)
	}
	if metrics.P50Latency != 150 {
		t.Errorf("expected p50 latency 150ms, got %.0fms", metrics.P50Latency)
	}
}