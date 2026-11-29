package scheduler

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunBoundsConcurrencyAndKeepsOrder(t *testing.T) {
	jobs := make([]Job, 12)
	for i := range jobs {
		jobs[i] = Job{Project: i / 2, Side: []string{"baseline", "candidate"}[i%2]}
	}
	var active, peak atomic.Int32
	outcomes, err := Run(context.Background(), jobs, 2, func(_ context.Context, job Job) (int, error) {
		current := active.Add(1)
		for old := peak.Load(); current > old && !peak.CompareAndSwap(old, current); old = peak.Load() {
		}
		time.Sleep(5 * time.Millisecond)
		active.Add(-1)
		if job.Project == 2 {
			return job.Project, errors.New("fixture failure")
		}
		return job.Project, nil
	})
	if err != nil || peak.Load() > 2 || peak.Load() < 2 {
		t.Fatalf("err=%v peak=%d", err, peak.Load())
	}
	for i, outcome := range outcomes {
		if !outcome.Done || outcome.Job != jobs[i] || outcome.Value != jobs[i].Project {
			t.Fatalf("outcome %d: %+v", i, outcome)
		}
		if (outcome.Err != nil) != (jobs[i].Project == 2) {
			t.Fatalf("outcome %d error=%v", i, outcome.Err)
		}
	}
}

func TestRunCancellationRetainsCompletedResults(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	jobs := []Job{{Project: 0}, {Project: 1}, {Project: 2}}
	outcomes, err := Run(ctx, jobs, 1, func(_ context.Context, job Job) (int, error) {
		if job.Project == 0 {
			cancel()
		}
		return job.Project, nil
	})
	if err != nil || !outcomes[0].Done || outcomes[1].Done || outcomes[2].Done {
		t.Fatalf("err=%v outcomes=%+v", err, outcomes)
	}
}
