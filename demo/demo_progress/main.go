package main

import (
	"time"

	grow "github.com/Mr-xiaotian/CelestialGrow/pkg/api"
)

// double 模拟耗时任务：休眠后把种子翻倍。
func double(num int) (int, error) {
	time.Sleep(1 * time.Second)
	return num * 2, nil
}

// main 演示在单个 Plot 上挂载单行进度观察者，实时显示节点进度。
func main() {
	plot := grow.NewSinglePlot("double", double, grow.WithTenders(2))
	progress := grow.NewProgress("double")
	if err := progress.AttachTo(plot); err != nil {
		panic(err)
	}

	plot.Run([]int{1, 2, 3, 4, 5, 6, 7, 8}, "INFO")
}
