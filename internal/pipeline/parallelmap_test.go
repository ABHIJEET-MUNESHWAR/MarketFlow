package pipeline

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestParallelMapOrderedResults(t *testing.T) {
	items := make([]int, 100)
	for i := range items {
		items[i] = i
	}
	results := ParallelMap(context.Background(), items, 8, func(_ context.Context, x int) (int, error) {
		return x * x, nil
	})
	if len(results) != len(items) {
		t.Fatalf("len = %d", len(results))
	}
	for i, r := range results {
		if r.Err != nil || r.Value != items[i]*items[i] {
			t.Fatalf("result[%d] = %+v", i, r)
		}
	}
}

func TestParallelMapPropagatesErrorsPerItem(t *testing.T) {
	sentinel := errors.New("boom")
	results := ParallelMap(context.Background(), []int{1, 2, 3}, 2, func(_ context.Context, x int) (int, error) {
		if x == 2 {
			return 0, sentinel
		}
		return x, nil
	})
	if !errors.Is(results[1].Err, sentinel) {
		t.Fatalf("item 2 should carry the error, got %v", results[1].Err)
	}
	if results[0].Err != nil || results[2].Err != nil {
		t.Fatal("other items should succeed")
	}
}

func TestParallelMapPreCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	results := ParallelMap(ctx, []int{1, 2, 3}, 2, func(_ context.Context, x int) (int, error) {
		return x, nil
	})
	for i, r := range results {
		if !errors.Is(r.Err, context.Canceled) {
			t.Fatalf("result[%d] should carry context.Canceled, got %v", i, r.Err)
		}
	}
}

func TestParallelMapEmpty(t *testing.T) {
	results := ParallelMap(context.Background(), []int{}, 4, func(_ context.Context, x int) (int, error) {
		return x, nil
	})
	if len(results) != 0 {
		t.Fatalf("want empty, got %d", len(results))
	}
}

func TestParallelMapConcurrencyBounded(t *testing.T) {
	var current atomic.Int64
	var exceeded atomic.Bool
	items := make([]int, 50)
	ParallelMap(context.Background(), items, 4, func(_ context.Context, _ int) (int, error) {
		if current.Add(1) > 4 {
			exceeded.Store(true)
		}
		time.Sleep(time.Millisecond)
		current.Add(-1)
		return 0, nil
	})
	if exceeded.Load() {
		t.Fatal("concurrency exceeded the worker bound of 4")
	}
}

func TestSummarize(t *testing.T) {
	results := ParallelMap(context.Background(), []int{1, 2, 3, 4}, 2, func(_ context.Context, x int) (int, error) {
		if x%2 == 0 {
			return 0, errors.New("even")
		}
		return x, nil
	})
	s := Summarize(results)
	if s.Total != 4 || s.Success != 2 || s.Failure != 2 {
		t.Fatalf("summary = %+v", s)
	}
}
