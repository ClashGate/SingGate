package config

import "time"

// DownloadSample is an interval average in bytes per second, ending at Unix
// millisecond At. Only successful core polls contribute to the chart.
type DownloadSample struct {
	At      int64   `json:"at"`
	Rate    float64 `json:"rate"`
	Seconds int     `json:"seconds"`
}

// The tracker owns this short history under its existing lock. It never
// becomes part of the persistent counters, backups or generated configs.
type downloadWindow struct {
	at      time.Time
	total   uint64
	samples []DownloadSample
}

func (w *downloadWindow) record(now time.Time, total uint64) {
	elapsed := now.Sub(w.at)
	switch {
	case w.at.IsZero(), total < w.total, elapsed > time.Minute:
		w.samples = nil
	case elapsed < 4*time.Second:
		// A burst of panel requests must not generate a burst of samples.
		return
	default:
		cutoff := now.Add(-5 * time.Minute).UnixMilli()
		for len(w.samples) > 0 && w.samples[0].At <= cutoff {
			w.samples = w.samples[1:]
		}
		w.samples = append(w.samples, DownloadSample{
			At: now.UnixMilli(), Rate: float64(total-w.total) / elapsed.Seconds(),
			Seconds: int(elapsed.Round(time.Second) / time.Second),
		})
	}
	w.at, w.total = now, total
}

func (t *TrafficTracker) DownloadHistory() []DownloadSample {
	t.mu.Lock()
	defer t.mu.Unlock()
	if time.Since(t.downloads.at) > time.Minute {
		return nil
	}
	return append([]DownloadSample(nil), t.downloads.samples...)
}
