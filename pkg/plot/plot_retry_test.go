package plot_test

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mr-xiaotian/CelestialGrow/pkg/plot"
)

// 重试后成功。
func TestPlot_RetrySuccess(t *testing.T) {
	var attempts atomic.Int32
	cultivator := func(seed int) (int, error) {
		n := attempts.Add(1)
		if n <= 2 {
			return 0, errors.New("transient error")
		}
		return seed * 10, nil
	}

	plot := plot.NewSinglePlot("test_retry_success", cultivator,
		plot.WithTenders(1),
		plot.WithMaxRetries(3),
	)
	plot.Run([]int{1}, "INFO")
	records := mustHarvest(t, plot)

	if len(records) != 1 {
		t.Fatalf("expected 1 status, got %d", len(records))
	}
	if records[0].Status != "ripen" || records[0].FruitJSON != "10" {
		t.Fatalf("expected ripen/result 10, got %#v", records[0])
	}
	if attempts.Load() != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts.Load())
	}
}

// 重试耗尽仍失败。
func TestPlot_RetryExhausted(t *testing.T) {
	var attempts atomic.Int32
	var delayCalls atomic.Int32
	cultivator := func(seed int) (int, error) {
		attempts.Add(1)
		return 0, errors.New("permanent error")
	}

	plot := plot.NewSinglePlot("test_retry_exhausted", cultivator,
		plot.WithTenders(1),
		plot.WithMaxRetries(2),
		plot.WithRetryDelay(func(witherTimes int) time.Duration {
			delayCalls.Add(1)
			return 0
		}),
	)
	plot.Run([]int{1}, "INFO")
	records := mustHarvest(t, plot)

	if len(records) != 1 {
		t.Fatalf("expected 1 status, got %d", len(records))
	}
	if records[0].Status != "wither" || records[0].WitherMessage != "permanent error" {
		t.Fatalf("expected wither/permanent error, got %#v", records[0])
	}
	if attempts.Load() != 3 {
		t.Errorf("expected 3 attempts (1 + 2 retries), got %d", attempts.Load())
	}
	if delayCalls.Load() != 2 {
		t.Errorf("expected 2 retry delays (none after exhausted failure), got %d", delayCalls.Load())
	}
}

// retryIf 过滤不可重试错误。
func TestPlot_RetryIf(t *testing.T) {
	var attempts atomic.Int32
	permanent := errors.New("permanent")
	cultivator := func(seed int) (int, error) {
		attempts.Add(1)
		return 0, permanent
	}

	plot := plot.NewSinglePlot("test_retry_if", cultivator,
		plot.WithTenders(1),
		plot.WithMaxRetries(3),
		plot.WithRetryIf(func(err error) bool {
			return !errors.Is(err, permanent)
		}),
	)
	plot.Run([]int{1}, "INFO")
	records := mustHarvest(t, plot)

	if len(records) != 1 {
		t.Fatalf("expected 1 status, got %d", len(records))
	}
	if records[0].Status != "wither" || records[0].WitherMessage != "permanent" {
		t.Fatalf("expected wither/permanent, got %#v", records[0])
	}
	if attempts.Load() != 1 {
		t.Errorf("expected 1 attempt (no retry for permanent error), got %d", attempts.Load())
	}
}

// retryDelay 验证间隔被调用。
func TestPlot_RetryDelay(t *testing.T) {
	var attempts atomic.Int32
	cultivator := func(seed int) (int, error) {
		n := attempts.Add(1)
		if n <= 1 {
			return 0, errors.New("transient")
		}
		return seed, nil
	}

	start := time.Now()
	plot := plot.NewSinglePlot("test_retry_delay", cultivator,
		plot.WithTenders(1),
		plot.WithMaxRetries(2),
		plot.WithRetryDelay(func(witherTimes int) time.Duration {
			return 100 * time.Millisecond
		}),
	)
	plot.Run([]int{1}, "INFO")
	elapsed := time.Since(start)
	records := mustHarvest(t, plot)

	if len(records) != 1 {
		t.Fatalf("expected 1 status, got %d", len(records))
	}
	if records[0].Status != "ripen" || records[0].FruitJSON != "1" {
		t.Fatalf("expected ripen/result 1, got %#v", records[0])
	}
	if elapsed < 100*time.Millisecond {
		t.Errorf("expected at least 100ms delay, got %v", elapsed)
	}
}
