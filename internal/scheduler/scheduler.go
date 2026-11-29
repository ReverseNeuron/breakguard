package scheduler

import (
	"context"
	"errors"
	"sync"
)

type Job struct {
	Project int
	Side    string
	Attempt int
}

type Outcome[T any] struct {
	Job   Job
	Value T
	Err   error
	Done  bool
}

// Run executes at most workers jobs concurrently and returns outcomes in input order.
// Undispatched jobs retain Done=false after cancellation.
func Run[T any](ctx context.Context, jobs []Job, workers int, execute func(context.Context, Job) (T, error)) ([]Outcome[T], error) {
	if workers < 1 || workers > 64 {
		return nil, errors.New("worker count must be between 1 and 64")
	}
	outcomes := make([]Outcome[T], len(jobs))
	for i, job := range jobs {
		outcomes[i].Job = job
	}
	indices := make(chan int)
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := range indices {
				if ctx.Err() != nil {
					continue
				}
				value, err := execute(ctx, jobs[index])
				outcomes[index].Value = value
				outcomes[index].Err = err
				outcomes[index].Done = true
			}
		}()
	}
dispatch:
	for index := range jobs {
		select {
		case <-ctx.Done():
			break dispatch
		case indices <- index:
		}
	}
	close(indices)
	group.Wait()
	return outcomes, nil
}
