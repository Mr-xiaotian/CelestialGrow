package display

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mr-xiaotian/CelestialGrow/pkg/metronome"
	"github.com/Mr-xiaotian/CelestialGrow/pkg/scarecrow"
)

var (
	_ scarecrow.Watcher   = (*Progress)(nil)
	_ metronome.Ticker    = (*Progress)(nil)
	_ scarecrow.Lifecycle = (*Progress)(nil)
)

// tick 触发一次渲染并检查返回值。
func tick(t *testing.T, p *Progress) {
	t.Helper()
	if err := p.OnTick(metronome.TickEvent{Seq: 1}); err != nil {
		t.Fatalf("OnTick() = %v", err)
	}
}

func TestProgressRendersOnTick(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo", WithProgressBarWidth(10))
	p.tty = true

	_ = p.OnEvent(scarecrow.FarmStartEvent{StartTime: time.Now().Add(-5 * time.Second)})
	for _, event := range []scarecrow.Event{
		scarecrow.SeedInputEvent{},
		scarecrow.SeedInputEvent{},
		scarecrow.SeedRipenEvent{},
	} {
		if err := p.OnEvent(event); err != nil {
			t.Fatalf("OnEvent(%T) = %v", event, err)
		}
	}
	tick(t, p)

	text := out.String()
	for _, want := range []string{
		"50%", "[#####-----]", "1/2,",
		"<5s", "0.2it/s",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output does not contain %q:\n%s", want, text)
		}
	}
}

func TestProgressRendersEveryTick(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")
	p.tty = true

	tick(t, p)
	tick(t, p)

	if got := strings.Count(out.String(), "\r"); got != 2 {
		t.Fatalf("frame count = %d, want 2:\n%s", got, out.String())
	}
}

func TestProgressNonTTYOnlyPrintsFinalLine(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")

	_ = p.OnEvent(scarecrow.FarmStartEvent{StartTime: time.Now()})
	_ = p.OnEvent(scarecrow.SeedInputEvent{})
	_ = p.OnEvent(scarecrow.SeedRipenEvent{})
	tick(t, p)
	_ = p.Stop()

	text := out.String()
	if strings.Contains(text, "\r") {
		t.Fatalf("non-terminal output contains carriage return: %q", text)
	}
	if got := strings.Count(text, "\n"); got != 1 {
		t.Fatalf("line count = %d, want 1:\n%s", got, text)
	}
	want := "finish total=1 ok=1 fail=0 skip=0"
	if !strings.Contains(text, want) {
		t.Fatalf("output does not contain %q:\n%s", want, text)
	}
}

func TestProgressStopOverwritesFrame(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")
	p.tty = true

	_ = p.OnEvent(scarecrow.SeedInputEvent{})
	tick(t, p)
	_ = p.Stop()

	text := out.String()
	if !strings.HasSuffix(text, "\n") {
		t.Fatalf("output does not end with newline: %q", text)
	}
	if !strings.Contains(text, "finish total=1") {
		t.Fatalf("output does not contain final line:\n%s", text)
	}
	if got := strings.Count(text, "\r"); got != 2 {
		t.Fatalf("carriage return count = %d, want 2:\n%s", got, text)
	}
}

func TestProgressStopIsIdempotent(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")

	_ = p.Stop()
	_ = p.Stop()

	if got := strings.Count(out.String(), "\n"); got != 1 {
		t.Fatalf("line count = %d, want 1:\n%s", got, out.String())
	}
}

func TestProgressIgnoresNonProgressEvents(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")

	for _, event := range []scarecrow.Event{
		scarecrow.SeedReplantEvent{},
		scarecrow.SealInputEvent{},
		scarecrow.SealMergeEvent{},
		scarecrow.FarmEndEvent{},
	} {
		if err := p.OnEvent(event); err != nil {
			t.Fatalf("OnEvent(%T) = %v", event, err)
		}
	}
	_ = p.Stop()

	want := "finish total=0 ok=0 fail=0 skip=0"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("output does not contain %q:\n%s", want, out.String())
	}
}

func TestProgressHandlesZeroTotal(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo", WithProgressBarWidth(4))
	p.tty = true

	tick(t, p)

	text := out.String()
	if !strings.Contains(text, "0%") || !strings.Contains(text, "[----]") {
		t.Fatalf("output does not contain empty bar:\n%s", text)
	}
	if !strings.Contains(text, "0/0") {
		t.Fatalf("output does not contain zero counts:\n%s", text)
	}
	if strings.Contains(text, "NaN") || strings.Contains(text, "+Inf") {
		t.Fatalf("output contains non-finite value:\n%s", text)
	}
}

func TestProgressStopWithoutFrame(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")
	p.tty = true

	_ = p.Stop()

	text := out.String()
	if strings.Contains(text, "\r") {
		t.Fatalf("output contains carriage return without a frame: %q", text)
	}
	if !strings.HasPrefix(text, "[demo] finish") {
		t.Fatalf("output does not start with final line: %q", text)
	}
}

func TestProgressPadsToPreviousWidth(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")
	p.tty = true
	p.lastLen = 8

	p.drawLocked("abc")

	if got := out.String(); got != "\rabc     " {
		t.Fatalf("output = %q, want %q", got, "\rabc     ")
	}
	if p.lastLen != 8 {
		t.Fatalf("lastLen = %d, want 8", p.lastLen)
	}
}

func TestProgressCountsConcurrentEvents(t *testing.T) {
	var out bytes.Buffer
	p := newProgress(&out, "demo")

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = p.OnEvent(scarecrow.SeedInputEvent{})
				_ = p.OnEvent(scarecrow.SeedRipenEvent{})
			}
		}()
	}
	wg.Wait()

	_ = p.Stop()

	want := "finish total=1000 ok=1000 fail=0 skip=0"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("output does not contain %q:\n%s", want, out.String())
	}
}

func TestProgressTruncatesLongName(t *testing.T) {
	p := newProgress(io.Discard, strings.Repeat("x", 40))

	if got := len([]rune(p.name)); got != progressNameLimit+3 {
		t.Fatalf("name length = %d, want %d", got, progressNameLimit+3)
	}
}

func TestNewProgressAppliesOptions(t *testing.T) {
	p := NewProgress("demo", WithProgressBarWidth(7))

	if p.barWidth != 7 {
		t.Fatalf("barWidth = %d, want 7", p.barWidth)
	}
}

func TestProgressBarWidths(t *testing.T) {
	cases := []struct {
		percent int
		width   int
		want    string
	}{
		{0, 4, "----"},
		{50, 4, "##--"},
		{99, 4, "###-"},
		{100, 4, "####"},
		{-10, 4, "----"},
		{120, 4, "####"},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%d%%", c.percent), func(t *testing.T) {
			if got := progressBar(c.percent, c.width); got != c.want {
				t.Fatalf("progressBar(%d, %d) = %q, want %q", c.percent, c.width, got, c.want)
			}
		})
	}
}

// fakeTarget 记录 Double 注册结果，用于测试 AttachTo。
type fakeTarget struct {
	watcher scarecrow.Watcher
	ticker  metronome.Ticker
	err     error
	errOn   string
}

// AddWatcher 记录观察者，或在指定阶段返回错误。
func (f *fakeTarget) AddWatcher(watcher scarecrow.Watcher) error {
	if f.errOn == "watcher" {
		return f.err
	}
	f.watcher = watcher
	return nil
}

// AddTicker 记录 ticker，或在指定阶段返回错误。
func (f *fakeTarget) AddTicker(ticker metronome.Ticker) error {
	if f.errOn == "ticker" {
		return f.err
	}
	f.ticker = ticker
	return nil
}

func TestProgressAttachTo(t *testing.T) {
	p := newProgress(io.Discard, "demo")
	target := &fakeTarget{}

	if err := p.AttachTo(target); err != nil {
		t.Fatalf("AttachTo() = %v", err)
	}
	if target.watcher != p {
		t.Fatal("watcher was not registered")
	}
	if target.ticker != p {
		t.Fatal("ticker was not registered")
	}
}

func TestProgressAttachToReportsError(t *testing.T) {
	p := newProgress(io.Discard, "demo")
	sentinel := errors.New("boom")
	target := &fakeTarget{err: sentinel, errOn: "watcher"}

	if err := p.AttachTo(target); !errors.Is(err, sentinel) {
		t.Fatalf("AttachTo() = %v, want %v", err, sentinel)
	}
	if target.ticker != nil {
		t.Fatal("ticker registered after watcher failure")
	}
}

func TestProgressAttachToRejectsNil(t *testing.T) {
	p := newProgress(io.Discard, "demo")

	if err := p.AttachTo(nil); err == nil {
		t.Fatal("AttachTo(nil) = nil, want error")
	}
}
