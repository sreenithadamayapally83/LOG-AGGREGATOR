package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseRejectsBadLines(t *testing.T) {
	bad := []string{
		"",
		"hello",
		"STATUS: SUCCESS",
		"LATENCY: 5ms",
		"STATUS: SUCCESS LATENCY: abc",
		"STATUS: SUCCESS LATENCY: -3ms",
	}
	for _, line := range bad {
		if _, _, ok := parseLogLine(line); ok {
			t.Errorf("line %q should be rejected", line)
		}
	}
}

func TestEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.log")
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	m, _, err := processLogFile(path, 4)
	if err != nil || m.TotalLogs != 0 || m.P99Latency != 0 {
		t.Errorf("unexpected result: total=%d err=%v", m.TotalLogs, err)
	}
}