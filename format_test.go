package main

import (
	"strings"
	"testing"
	"time"
)

func TestFormatCount(t *testing.T) {
	cases := map[int64]string{
		0:     "0",
		7:     "7",
		254:   "254",
		1000:  "1,000",
		2046:  "2,046",
		25034: "25,034",
		65534: "65,534",
	}
	for in, want := range cases {
		if got := formatCount(in); got != want {
			t.Errorf("formatCount(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{
		0:                      "0 s",
		900 * time.Millisecond: "1 s",
		45 * time.Second:       "45 s",
		90 * time.Second:       "1m 30s",
		3700 * time.Second:     "1h 1m",
	}
	for in, want := range cases {
		if got := formatDuration(in); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestScanLine(t *testing.T) {
	s := scanSnapshot{
		Total: 65534, Dispatched: 26000, Completed: 25034,
		Responded: 1200, NoResponse: 23834, Elapsed: 42 * time.Second,
	}
	line := s.Line(false)
	for _, want := range []string{"25,034 / 65,534", "38%", "1,200 responding", "23,834 no response", "42 s"} {
		if !strings.Contains(line, want) {
			t.Errorf("scan line %q missing %q", line, want)
		}
	}
	if strings.Contains(line, "Scan complete") {
		t.Errorf("unfinished scan reported complete: %q", line)
	}

	s.Finished = true
	if got := s.Line(false); !strings.Contains(got, "Scan complete") {
		t.Errorf("finished line = %q", got)
	}
	if got := s.Line(true); !strings.Contains(got, "stopped") {
		t.Errorf("cancelled line = %q", got)
	}

	s.Failed = 17
	if got := s.Line(false); !strings.Contains(got, "17 local errors") {
		t.Errorf("error line = %q", got)
	}
}
