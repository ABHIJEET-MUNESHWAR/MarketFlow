// Package pipeline provides generic, reusable concurrency primitives for
// batch-processing settlement work. ParallelMap is a bounded worker pool that
// preserves input order, applies back-pressure, and fails undispatched items
// with the context error on cancellation.
package pipeline

import (
	"context"
	"errors"
)

// ErrNotDispatched marks a result slot whose work item was never started (for
// example because the context was cancelled before it could be dispatched).
var ErrNotDispatched = errors.New("pipeline: work item not dispatched")

// Result is the outcome of processing one input item.
type Result[Out any] struct {
	Value Out
	Err   error
}

// ParallelMap applies fn to every item using at most `workers` concurrent
// goroutines, returning results in the same order as the input. It bounds
// concurrency (back-pressure via an unbuffered dispatch channel), and if ctx is
// or becomes cancelled, items that were never dispatched carry the context
// error instead of a silent zero value.
func ParallelMap[In any, Out any](ctx context.Context, items []In, workers int, fn func(context.Context, In) (Out, error)) []Result[Out] {
	n := len(items)
	results := make([]Result[Out], n)
	for i := range results {
		results[i].Err = ErrNotDispatched
	}
	if n == 0 {
		return results
	}
	if workers < 1 {
		workers = 1
	}
	if workers > n {
		workers = n
	}

	jobs := make(chan int)
	done := make(chan struct{})
	for w := 0; w < workers; w++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for idx := range jobs {
				v, err := fn(ctx, items[idx])
				results[idx] = Result[Out]{Value: v, Err: err}
			}
		}()
	}

dispatch:
	for i := 0; i < n; i++ {
		select {
		case <-ctx.Done():
			// Stop dispatching; undispatched slots keep ErrNotDispatched and are
			// rewritten to the context error below.
			break dispatch
		case jobs <- i:
		}
	}
	close(jobs)
	for w := 0; w < workers; w++ {
		<-done
	}

	if cerr := ctx.Err(); cerr != nil {
		for i := range results {
			if errors.Is(results[i].Err, ErrNotDispatched) {
				results[i] = Result[Out]{Err: cerr}
			}
		}
	}
	return results
}

// Summary counts successes and failures across a result set.
type Summary struct {
	Total   int
	Success int
	Failure int
}

// Summarize tallies a result slice.
func Summarize[Out any](results []Result[Out]) Summary {
	s := Summary{Total: len(results)}
	for _, r := range results {
		if r.Err == nil {
			s.Success++
		} else {
			s.Failure++
		}
	}
	return s
}
