package config

import (
	"testing"
	"time"
)

func TestDownloadWindow(t *testing.T) {
	var w downloadWindow
	start := time.Unix(1000, 0)
	w.record(start, 100)
	w.record(start.Add(time.Second), 200)
	w.record(start.Add(5*time.Second), 600)
	if len(w.samples) != 1 || w.samples[0].Rate != 100 || w.samples[0].Seconds != 5 {
		t.Fatalf("unexpected average: %+v", w.samples)
	}
	for i := 1; i <= 80; i++ {
		w.record(start.Add(time.Duration(5+4*i)*time.Second), 600)
	}
	if len(w.samples) != 75 || w.samples[0].Rate != 0 {
		t.Fatalf("unexpected idle history: %+v", w.samples)
	}
	w.record(w.at.Add(time.Second), 20)
	if len(w.samples) != 0 {
		t.Fatal("history survived a counter reset")
	}
	w.record(w.at.Add(5*time.Second), 50)
	w.record(w.at.Add(61*time.Second), 300)
	if len(w.samples) != 0 {
		t.Fatal("stale data joined across a gap")
	}
}
