package display

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mr-xiaotian/CelestialGrow/pkg/metronome"
	"github.com/Mr-xiaotian/CelestialGrow/pkg/scarecrow"
)

const (
	// DefaultProgressBarWidth 是进度条的默认格数。
	DefaultProgressBarWidth = 20

	// progressNameLimit 是输出前缀的最大字符数，超出部分会被截断。
	progressNameLimit = 24
)

// ProgressOption 配置 Progress。
type ProgressOption func(*Progress)

// WithProgressBarWidth 设置进度条格数；非正值保持默认。
func WithProgressBarWidth(width int) ProgressOption {
	return func(p *Progress) {
		if width > 0 {
			p.barWidth = width
		}
	}
}

// RegistrationTarget 描述可同时接收 watcher 与 ticker 的注册目标。
//
// Farm 与 Plot 均满足该接口，因此 Progress 可以用一次 AttachTo 完成双注册。
type RegistrationTarget interface {
	AddWatcher(scarecrow.Watcher) error
	AddTicker(metronome.Ticker) error
}

// Progress 把汇总进度以单行形式展示到输出。
//
// 它同时实现 Watcher、Ticker 与 Lifecycle：Watcher 侧只做计数，Ticker 侧按
// 节拍渲染一帧，Lifecycle 侧记录起点并输出终态行。因此需要同时注册到 Hub 的
// watcher 与 ticker 通道，可调用 AttachTo 一步完成。
//
// 刷新率等于节拍时钟周期（默认 1s）。挂在 Farm 上统计整张图，挂在单个 Plot
// 上只统计该节点。输出不是终端时不做覆盖重绘，只在结束时输出一行终态。
type Progress struct {
	mu       sync.Mutex
	name     string
	out      io.Writer
	barWidth int
	tty      bool

	total     int // 已输入种子数
	succeeded int // 成熟数
	failed    int // 枯萎数
	skipped   int // 剪枝数

	start    time.Time // 起始时刻
	lastLen  int       // 已绘制帧的最大字符数
	drawn    bool      // 是否已画出至少一帧
	finished bool      // 是否已输出终态行
}

// NewProgress 创建一个单行进度展示器，name 用作输出前缀。
func NewProgress(name string, opts ...ProgressOption) *Progress {
	return newProgress(os.Stdout, name, opts...)
}

// newProgress 使用指定输出创建展示器，便于测试捕获输出与模拟终端。
func newProgress(out io.Writer, name string, opts ...ProgressOption) *Progress {
	p := &Progress{
		name:     truncName(name, progressNameLimit),
		out:      out,
		barWidth: DefaultProgressBarWidth,
		tty:      isTerminal(out),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// AttachTo 把进度同时注册为观察者与 ticker。
//
// 只注册为观察者会得到计数但没有画面，只注册为 ticker 会始终显示零值，
// 因此推荐用本方法完成双注册。观察者注册失败时不会继续注册 ticker。
func (p *Progress) AttachTo(target RegistrationTarget) error {
	if target == nil {
		return fmt.Errorf("display: registration target is nil")
	}
	if err := target.AddWatcher(p); err != nil {
		return err
	}
	return target.AddTicker(p)
}

// Start 记录进度统计的起始时刻。起始时刻已存在时保持不变。
func (p *Progress) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.start.IsZero() {
		p.start = time.Now()
	}
	return nil
}

// Stop 输出终态行；已输出过终态时不再重复。
//
// 双注册时 watcher 与 ticker 两个 Hub 都会调用 Stop，因此必须幂等。
func (p *Progress) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.finishLocked()
	return nil
}

// OnEvent 根据事件类型更新计数，不做任何输出。
//
// 生命周期事件只用于确定起始时刻，不改变计数；成熟、枯萎、剪枝各计一类。
// 重试与终止信号不影响输入与结果计数。
func (p *Progress) OnEvent(event scarecrow.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	switch ev := event.(type) {
	case scarecrow.FarmStartEvent:
		p.markStartLocked(ev.StartTime)

	case scarecrow.PlotStartEvent:
		p.markStartLocked(ev.StartTime)

	case scarecrow.SeedInputEvent:
		p.total++

	case scarecrow.SeedRipenEvent:
		p.succeeded++

	case scarecrow.SeedWitherEvent:
		p.failed++

	case scarecrow.SeedPruneEvent:
		p.skipped++
	}

	return nil
}

// OnTick 渲染一帧进度；已结束或输出不是终端时跳过。
func (p *Progress) OnTick(metronome.TickEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.finished || !p.tty {
		return nil
	}
	p.drawLocked(p.frameLocked())
	return nil
}

// markStartLocked 在起始时刻缺失时采用事件时间。调用方需自行持有锁。
func (p *Progress) markStartLocked(at time.Time) {
	if p.start.IsZero() {
		p.start = at
	}
}

// elapsedLocked 返回自起始时刻以来的耗时；尚未记录起点时返回 0。
func (p *Progress) elapsedLocked() time.Duration {
	if p.start.IsZero() {
		return 0
	}
	return time.Since(p.start)
}

// frameLocked 构造当前帧的文本。调用方需自行持有锁。
func (p *Progress) frameLocked() string {
	processed := p.succeeded + p.failed + p.skipped
	pending := max(p.total-processed, 0)

	percent := 0
	if p.total > 0 {
		percent = processed * 100 / p.total
	}

	eta, rate := "?", "?"
	elapsed := p.elapsedLocked()
	if elapsed >= time.Second && processed > 0 {
		perSecond := float64(processed) / elapsed.Seconds()
		eta = "0s"
		if pending > 0 {
			eta = fmt.Sprintf("%ds", ceilSeconds(float64(pending)/perSecond))
		}
		rate = fmt.Sprintf("%.1fit/s", perSecond)
	}

	return fmt.Sprintf(
		"[%s] %3d%% [%s] %d/%d, %.2fs<%s, %s",
		p.name, percent, progressBar(percent, p.barWidth),
		processed, p.total, elapsed.Seconds(), eta, rate,
	)
}

// finishLocked 输出终态行并标记结束；重复调用无副作用。调用方需自行持有锁。
func (p *Progress) finishLocked() {
	if p.finished {
		return
	}
	p.finished = true

	line := fmt.Sprintf(
		"[%s] finish total=%d ok=%d fail=%d skip=%d use %.2fs",
		p.name, p.total, p.succeeded, p.failed, p.skipped, p.elapsedLocked().Seconds(),
	)
	p.concludeLocked(line)
}

// drawLocked 用回车覆盖当前行，并按历史最大宽度补空格擦除残影。
// 调用方需自行持有锁。
func (p *Progress) drawLocked(line string) {
	width := utf8.RuneCountInString(line)
	if pad := p.lastLen - width; pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	p.drawn = true
	p.lastLen = max(p.lastLen, width)
	_, _ = fmt.Fprintf(p.out, "\r%s", line)
}

// concludeLocked 输出终态行：终端覆盖当前行后换行，非终端直接打印。
// 调用方需自行持有锁。
func (p *Progress) concludeLocked(line string) {
	switch {
	case !p.tty || !p.drawn:
		_, _ = fmt.Fprintln(p.out, line)
	default:
		if pad := p.lastLen - utf8.RuneCountInString(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		_, _ = fmt.Fprintf(p.out, "\r%s\n", line)
	}
	p.drawn = false
	p.lastLen = 0
}

// progressBar 按百分比生成定宽进度条。
func progressBar(percent int, width int) string {
	if width < 1 {
		return ""
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}

	filled := percent * width / 100
	return strings.Repeat("#", filled) + strings.Repeat("-", width-filled)
}

// ceilSeconds 将秒数向上取整。
func ceilSeconds(seconds float64) int {
	whole := int(seconds)
	if float64(whole) < seconds {
		return whole + 1
	}
	return whole
}

// isTerminal 判断输出是否为字符设备（终端）。非 *os.File 一律视为非终端。
func isTerminal(out io.Writer) bool {
	file, ok := out.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// truncName 截断超长名称，避免进度行过宽。
func truncName(name string, limit int) string {
	runes := []rune(name)
	if len(runes) <= limit {
		return name
	}
	return string(runes[:limit]) + "..."
}
