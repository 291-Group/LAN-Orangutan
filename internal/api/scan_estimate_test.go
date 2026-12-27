package api

import (
	"testing"
	"time"
)

func TestScanEstimateStopsOnceOverrun(t *testing.T) {
	job := func(running time.Duration) *scanJob {
		return &scanJob{
			status:           "running",
			networks:         []string{"192.168.1.0/24", "192.168.2.0/24"},
			networkIndex:     2,
			estimatedSeconds: 100,
			startedAt:        time.Now().Add(-running),
			networkStartedAt: time.Now().Add(-running),
		}
	}

	p := job(50 * time.Second).snapshot()
	if p.Percent < 74 || p.Percent > 76 || p.Remaining == nil || *p.Remaining < 49 || *p.Remaining > 51 {
		t.Errorf("halfway: percent %v, remaining %v, want about 75%% and 50s", p.Percent, p.Remaining)
	}
	if p := job(150 * time.Second).snapshot(); p.Percent != percentUnknown || p.Remaining != nil {
		t.Errorf("past the estimate: percent %v, remaining %v, want both unknown", p.Percent, p.Remaining)
	}
}
