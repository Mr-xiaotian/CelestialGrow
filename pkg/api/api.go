package api

import (
	"time"

	"github.com/Mr-xiaotian/CelestialGrow/pkg/display"
	"github.com/Mr-xiaotian/CelestialGrow/pkg/farm"
	"github.com/Mr-xiaotian/CelestialGrow/pkg/plot"
	"github.com/Mr-xiaotian/CelestialGrow/pkg/reporter"
)

// Farm 是对外暴露的农场类型。
type Farm = farm.Farm

// SinglePlot 是对外暴露的单进单出节点类型。
type SinglePlot[S any, F any] = plot.SinglePlot[S, F]

// SplitPlot 是对外暴露的拆分节点类型。
type SplitPlot[S any, F any] = plot.SplitPlot[S, F]

// RoutePlot 是对外暴露的路由节点类型。
type RoutePlot[S any, Y any] = plot.RoutePlot[S, Y]

// PlotNode 是 Farm 连接 plot 时使用的统一接口。
type PlotNode = plot.PlotNode

// Option 是 Plot 节点的可选配置。
type Option = plot.Option

// PrintWatcher 是对外暴露的标准输出进度观察者类型。
type PrintWatcher = display.PrintWatcher

// Progress 是对外暴露的单行进度展示类型。
type Progress = display.Progress

// Report 是对外暴露的远程上报配置类型。
type Report = reporter.Config

// NewFarm 创建一个 Farm。
func NewFarm(name string) *Farm {
	return farm.NewFarm(name)
}

// NewSinglePlot 创建一个 SinglePlot。
func NewSinglePlot[S any, F any](name string, cultivator func(S) (F, error), opts ...Option) *SinglePlot[S, F] {
	return plot.NewSinglePlot(name, cultivator, opts...)
}

// NewSplitPlot 创建一个 SplitPlot。
func NewSplitPlot[S any, F any](name string, splitter func(S) ([]F, error), opts ...Option) *SplitPlot[S, F] {
	return plot.NewSplitPlot(name, splitter, opts...)
}

// NewRoutePlot 创建一个 RoutePlot。
func NewRoutePlot[S any, Y any](name string, cultivator func(S) (map[string]Y, error), opts ...Option) *RoutePlot[S, Y] {
	return plot.NewRoutePlot(name, cultivator, opts...)
}

// NewPrintWatcher 创建一个把事件进度打印到标准输出的观察者，name 用作输出前缀。
func NewPrintWatcher(name string) *PrintWatcher {
	return display.NewPrintWatcher(name)
}

// NewProgress 创建一个单行进度展示器，需通过 AttachTo 注册到 Farm 或 Plot。
func NewProgress(name string, opts ...display.ProgressOption) *Progress {
	return display.NewProgress(name, opts...)
}

var (
	WithTenders    = plot.WithTenders
	WithChanSize   = plot.WithChanSize
	WithMaxRetries = plot.WithMaxRetries
	WithRetryDelay = func(fn func(witherTimes int) time.Duration) Option {
		return plot.WithRetryDelay(fn)
	}
	WithRetryIf = plot.WithRetryIf

	// WithProgressBarWidth 设置进度条格数。
	WithProgressBarWidth = display.WithProgressBarWidth
)

// WithPruneIf 设置修剪谓词：返回 true 的种子不经过培育直接终结为 prune。
// 泛型参数 S 由调用方的谓词参数推断。
func WithPruneIf[S any](fn func(S) bool) Option {
	return plot.WithPruneIf(fn)
}
