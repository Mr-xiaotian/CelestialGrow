package plot

import (
	"runtime"
	"time"
)

// ==== Types ====

// Option 配置 Plot 节点的可选参数函数。
type Option func(*plotOptions)

// plotOptions 存储所有可选参数的内部结构体。
type plotOptions struct {
	numTenders int
	chanSize   int
	maxRetries int
	retryDelay func(failTimes int) time.Duration
	retryIf    func(error) bool
	pruneIf    func(any) bool
}

// ==== Defaults ====

// defaultOptions 返回默认配置。
func defaultOptions() plotOptions {
	return plotOptions{
		numTenders: runtime.NumCPU(),
		chanSize:   runtime.NumCPU(),
		maxRetries: 1,
		retryDelay: func(failTimes int) time.Duration { return 0 },
		retryIf:    func(error) bool { return true },
	}
}

// ==== Option Functions ====

// WithTenders 设置并发 tender（照料协程）数。默认为 runtime.NumCPU()。
func WithTenders(n int) Option {
	return func(o *plotOptions) {
		o.numTenders = n
	}
}

// WithChanSize 设置 seedChan/fruitChan 的缓冲区大小。默认为 runtime.NumCPU()。
func WithChanSize(n int) Option {
	return func(o *plotOptions) {
		o.chanSize = n
	}
}

// WithMaxRetries 设置最大重试次数（不含首次执行）。
// 例如 WithMaxRetries(2) 表示最多执行 3 次（1 次原始 + 2 次重试）。
// 默认为 1。
func WithMaxRetries(n int) Option {
	return func(o *plotOptions) {
		o.maxRetries = n
	}
}

// WithRetryDelay 设置重试间隔策略。failTimes 从 1 开始递增，表示第几次失败后的等待时长。
// 每次可重试的失败后都会调用，包括重试次数耗尽的那次失败。
func WithRetryDelay(fn func(failTimes int) time.Duration) Option {
	return func(o *plotOptions) {
		o.retryDelay = fn
	}
}

// WithRetryIf 设置错误过滤器，返回 true 的错误才会触发重试。默认全部重试。
func WithRetryIf(fn func(error) bool) Option {
	return func(o *plotOptions) {
		o.retryIf = fn
	}
}

// WithPruneIf 设置修剪谓词：返回 true 的种子不经过培育直接终结为 prune，
// 不触发重试，也不向下游产出。谓词在 cultivator 之前判断。默认不修剪。
// 泛型参数 S 由调用方的谓词参数推断，无需显式指定。
func WithPruneIf[S any](fn func(S) bool) Option {
	return func(o *plotOptions) {
		o.pruneIf = func(seed any) bool {
			typed, ok := seed.(S)
			return ok && fn(typed)
		}
	}
}
