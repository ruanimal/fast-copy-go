package main

import (
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"fastcopy-go/internal/copyengine"
	"github.com/egoist/mygo/ui"
)

// themedView shows the app view directly in one of the app's palettes, as the
// window would.
func themedView(a *app, dark bool) func() {
	return func() {
		if dark {
			ui.Current().SetTheme(darkPalette())
		} else {
			ui.Current().SetTheme(lightPalette())
		}
		a.view()
	}
}

func chooseOption(t *testing.T, tt *ui.Tester, trigger, option string) {
	t.Helper()
	if err := tt.Click(trigger); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(option); err != nil {
		t.Fatal(err)
	}
}

func TestViewReadsFollowSignals(t *testing.T) {
	a := &app{}
	a.applyPreferences(defaultPreferences())
	tt := ui.NewTester(themedView(a, false), 760, 752)
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked reads: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("writes while building: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("static effects: %v", got)
	}
}

func TestViewControlsAndClear(t *testing.T) {
	a := &app{}
	a.sources.Set("/tmp/example")
	a.mode.Set("覆盖")
	a.verify.Set(true)
	a.status.Set("选择来源与目标后开始复制")
	tt := ui.NewTester(themedView(a, false), 760, 680)
	for _, label := range []string{"添加文件", "添加文件夹", "清空", "浏览…", "高级设置…", "开始复制", "取消", "复制进度"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing control %q", label)
		}
		if r.Y < 0 || r.Y+r.H > 680 {
			t.Errorf("control %q outside view: %+v", label, r)
		}
	}
	if err := tt.Click("清空"); err != nil {
		t.Fatal(err)
	}
	if a.sources.Get() != "" {
		t.Fatal("clear did not clear sources")
	}
}

func TestTaskSettingSelectsDoNotOverlap(t *testing.T) {
	for _, language := range []string{"", "en"} {
		for _, width := range []float32{680, 760} {
			a := &app{}
			a.language.Set(language)
			a.applyPreferences(defaultPreferences())
			tt := ui.NewTester(themedView(a, false), width, minimumWindowHeight-48)
			previousRight := float32(-1)
			for _, name := range []string{"操作类型", "已存在文件的处理方式", "读写策略选择"} {
				info, ok := tt.AccessNamed(a.tr(name))
				if !ok {
					t.Fatalf("%s/%v: missing %q", language, width, name)
				}
				if info.Bounds.W <= 0 || info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > width ||
					(previousRight >= 0 && info.Bounds.X < previousRight) {
					t.Fatalf("%s/%v: %q overlaps or leaves the viewport: %+v (previous right %v)", language, width, name, info.Bounds, previousRight)
				}
				previousRight = info.Bounds.X + info.Bounds.W
			}
		}
	}
}

func TestSourceHintAndClearPlacement(t *testing.T) {
	a := &app{}
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	info, ok := tt.AccessNamed("来源路径")
	if !ok || !strings.Contains(info.Placeholder, "每行一个路径") {
		t.Fatalf("source placeholder does not include line guidance: %+v (found %v)", info, ok)
	}
	clear, ok := tt.Find("清空")
	if !ok || clear.Y+clear.H > info.Bounds.Y || clear.X < info.Bounds.X+info.Bounds.W/2 {
		t.Fatalf("clear button not above the right side of the source field: %+v; source %+v", clear, info.Bounds)
	}
	a.running.Set(true)
	a.cancel, a.gate = func() {}, &copyengine.Gate{}
	tt.Frame()
	for _, name := range []string{"清空", "添加文件", "添加文件夹", "浏览…"} {
		if info, ok := tt.AccessNamed(name); !ok || !info.Disabled {
			t.Fatalf("%q is not disabled during a task: %+v (found %v)", name, info, ok)
		}
	}
}

func TestPathActionsShareHeadingRows(t *testing.T) {
	for _, language := range []string{"", "en"} {
		t.Run(language, func(t *testing.T) {
			a := &app{}
			a.language.Set(language)
			tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
			for _, row := range []struct {
				heading, field string
				actions        []string
			}{
				{"来源", "来源路径", []string{"清空", "添加文件", "添加文件夹"}},
				{"目标文件夹", "目标文件夹路径", []string{"浏览…"}},
			} {
				heading, headingOK := tt.Find(a.tr(row.heading))
				field, fieldOK := tt.Find(a.tr(row.field))
				if !headingOK || !fieldOK {
					t.Fatalf("missing heading or field for %q", row.heading)
				}
				previousRight := heading.X + heading.W
				for _, name := range row.actions {
					action, ok := tt.Find(a.tr(name))
					if !ok || action.X < previousRight || action.X+action.W > field.X+field.W+1 || action.Y+action.H > field.Y || math.Abs(float64(action.Y+action.H/2-heading.Y-heading.H/2)) > 1 {
						t.Fatalf("%q not on the right side of %q: heading=%+v action=%+v field=%+v (found %v)", name, row.heading, heading, action, field, ok)
					}
					previousRight = action.X + action.W
				}
			}
		})
	}
}

func TestRunningTaskKeepsCancelAccessible(t *testing.T) {
	for _, dark := range []bool{false, true} {
		canceled := false
		a := &app{}
		a.mode.Set("覆盖")
		a.running.Set(true)
		a.cancel = func() { canceled = true }
		a.status.Set("任务进行中…")
		a.progress.Set(copyengine.Progress{Phase: "copying", TotalFiles: 20, CopiedFiles: 5, TotalBytes: 200, CopiedBytes: 50, Path: "/some/path/file", PendingFiles: 2})
		tt := ui.NewTester(themedView(a, dark), 680, minimumWindowHeight-48)
		if _, ok := tt.Find("校验队列 2 项"); !ok {
			t.Fatal("queue status not visible")
		}
		r, ok := tt.Find("取消")
		if !ok || r.Y < 0 || r.Y+r.H > minimumWindowHeight-48 {
			t.Fatalf("dark=%v cancel outside viewport: %+v", dark, r)
		}
		if err := tt.Click("取消"); err != nil {
			t.Fatal(err)
		}
		if !canceled {
			t.Fatal("cancel did not invoke cancellation")
		}
	}
}

func TestQueueAndStrategyShareOneLine(t *testing.T) {
	a := &app{}
	a.running.Set(true)
	a.cancel = func() {}
	a.progress.Set(copyengine.Progress{PendingFiles: 1, Strategy: copyengine.DiskDifferent, IOBackend: "buffered", IOBackendReason: "来源文件系统未报告直接 I/O 对齐信息（STATX_DIOALIGN）"})
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	strategyLabel := "并行读写 · " + ioBackendLabel("buffered")
	queue, queueOK := tt.Find("校验队列 1 项")
	strategy, strategyOK := tt.Find(strategyLabel)
	// The row centers text vertically; different glyphs can have different heights.
	centerDelta := math.Abs(float64((queue.Y + queue.H/2) - (strategy.Y + strategy.H/2)))
	if !queueOK || !strategyOK || centerDelta > 1 || strategy.X <= queue.X+queue.W {
		t.Fatalf("queue and strategy are not on the same line: queue=%+v (%v), strategy=%+v (%v)", queue, queueOK, strategy, strategyOK)
	}
	if info, ok := tt.AccessNamed(strategyLabel); !ok || !strings.Contains(info.Description, "取决于两端文件系统和挂载选项") || !strings.Contains(info.Description, "来源文件系统未报告") {
		t.Fatalf("buffered I/O explanation is missing: %+v (found %v)", info, ok)
	}
	b := &app{}
	b.running.Set(true)
	b.cancel = func() {}
	b.progress.Set(copyengine.Progress{Phase: "copying", Strategy: copyengine.DiskDifferent, IOBackend: "buffered"})
	tt2 := ui.NewTester(themedView(b, false), 680, minimumWindowHeight-48)
	if _, ok := tt2.Find(strategyLabel); !ok {
		t.Fatal("strategy missing without a pending queue")
	}
	c := &app{}
	c.running.Set(true)
	c.cancel = func() {}
	c.progress.Set(copyengine.Progress{PendingFiles: 1})
	tt3 := ui.NewTester(themedView(c, false), 680, minimumWindowHeight-48)
	if _, ok := tt3.Find("校验队列 1 项"); !ok {
		t.Fatal("queue missing without a strategy")
	}
}

func TestIOSettings(t *testing.T) {
	a := &app{}
	a.chunkMB.Set("4")
	a.batchMB.Set("64")
	a.toleranceMS.Set("500")
	chunk, batch, tolerance, err := a.ioSettings()
	if err != nil || chunk != 4<<20 || batch != 64<<20 || tolerance != 500*time.Millisecond {
		t.Fatalf("settings: %d %d %v %v", chunk, batch, tolerance, err)
	}
	a.batchMB.Set("1")
	if _, _, _, err = a.ioSettings(); err == nil {
		t.Fatal("accepted batch smaller than I/O chunk")
	}
	a.batchMB.Set("64")
	a.toleranceMS.Set("-1")
	if _, _, _, err = a.ioSettings(); err == nil {
		t.Fatal("accepted negative tolerance")
	}
}

func TestPauseButton(t *testing.T) {
	a := &app{}
	a.mode.Set("覆盖")
	a.running.Set(true)
	a.gate = &copyengine.Gate{}
	a.cancel = func() {}
	tt := ui.NewTester(themedView(a, false), 760, 700)
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	if !a.paused.Get() {
		t.Fatal("pause did not update state")
	}
	if err := tt.Click("继续"); err != nil {
		t.Fatal(err)
	}
	if a.paused.Get() {
		t.Fatal("resume did not update state")
	}
}

func TestCompactLayoutAndAdvancedSettings(t *testing.T) {
	a := &app{}
	a.mode.Set("大小或时间不同")
	a.diskMode.Set("自动")
	a.hashMode.Set("xxHash3")
	a.operation.Set("复制")
	a.verify.Set(true)
	a.preallocate.Set(true)
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	for _, label := range []string{"取消", "开始复制", "复制进度"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 680 || r.Y < 0 || r.Y+r.H > minimumWindowHeight-48 {
			t.Fatalf("control %q outside compact viewport: %+v (found %v)", label, r, ok)
		}
	}
	tt = ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if err := tt.Click("高级设置…"); err != nil {
		t.Fatal(err)
	}
	if !a.advanced.Get() {
		t.Fatal("advanced settings did not open")
	}
	for _, label := range []string{"扩展属性", "ACL", "硬链接", "预分配空间", "校验文件", "校验算法", "重读来源", "单次 I/O 大小", "同盘缓冲大小", "时间容差", "优先目标直接写入（Linux）", "关闭"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 680 || r.Y < 0 || r.Y+r.H > minimumWindowHeight-48 {
			t.Fatalf("control %q outside compact dialog: %+v (found %v)", label, r, ok)
		}
	}
	for _, label := range []string{"应用设置", "取消设置", "文件属性", "过滤规则"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("unexpected control %q", label)
		}
	}
}

func TestCompletionStatisticsRemainVisible(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	p := copyengine.Progress{Operation: copyengine.Copy, Phase: "done", Started: start, Finished: start.Add(2 * time.Second), CommittedBytes: 1 << 20, TotalBytes: 2 << 20, CopiedBytes: 2 << 20, CopiedFiles: 1, SkippedFiles: 1, TotalFiles: 2}
	want := "平均速度 512.0 KiB/s · 总耗时 2.00 秒 · 已复制 1.0 MiB（逻辑大小）"
	if got := completionStatistics(p); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	a := &app{}
	a.operation.Set("仅校验")
	a.status.Set("复制完成")
	a.progress.Set(p)
	tt := ui.NewTester(themedView(a, false), 760, 680)
	if r, ok := tt.Find(want); !ok || r.Y < 0 || r.Y+r.H > 680 {
		t.Fatalf("completion speed statistics not visible: %+v", r)
	}
	if got := completionStatistics(p); got != want {
		t.Fatal("completed speed changed after rendering")
	}
	p.Operation = copyengine.VerifyOnly
	if got := completionStatistics(p); got != "" {
		t.Fatalf("verify task showed copy speed: %q", got)
	}
	p.Operation = copyengine.Copy
	p.CommittedBytes = 0
	if got := completionStatistics(p); !strings.Contains(got, "平均速度 0 B/s") {
		t.Fatalf("empty copy speed: %q", got)
	}
}

func TestProcessingSpeed(t *testing.T) {
	for _, tc := range []struct {
		previous, current int64
		elapsed           time.Duration
		want              int64
	}{
		{0, 512, 500 * time.Millisecond, 1024},
		{512, 512, 500 * time.Millisecond, 0},
		{512, 256, time.Second, 0},
		{0, 100, 0, 0},
	} {
		if got := processingSpeed(tc.previous, tc.current, tc.elapsed); got != tc.want {
			t.Errorf("processingSpeed(%d, %d, %v) = %d; want %d", tc.previous, tc.current, tc.elapsed, got, tc.want)
		}
	}
}

func TestLiveSpeedVisibleDuringTaskAndHiddenWhenPaused(t *testing.T) {
	meter := &speedMeter{}
	meter.reset(time.Now())
	a := &app{}
	a.mode.Set("覆盖")
	a.running.Set(true)
	a.cancel = func() {}
	a.gate = &copyengine.Gate{}
	a.speedMeter = meter
	a.speedValid.Set(true)
	a.liveSpeed.Set(1024)
	a.progress.Set(copyengine.Progress{Phase: "copying", TotalFiles: 1})
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	r, ok := tt.Find("处理速度 1.0 KiB/s")
	if !ok || r.X < 0 || r.X+r.W > 680 || r.Y < 0 || r.Y+r.H > minimumWindowHeight-48 {
		t.Fatalf("live speed not visible in compact viewport: %+v (found %v)", r, ok)
	}
	a.liveSpeed.Set(0)
	tt.Frame()
	if _, ok := tt.Find("处理速度 暂无进度"); !ok {
		t.Fatal("missing progress-waiting message when the sampling window has no completions")
	}
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("处理速度 暂无进度"); ok {
		t.Fatal("live speed remains visible while paused")
	}
	if err := tt.Click("继续"); err != nil {
		t.Fatal(err)
	}
	if a.speedValid.Get() {
		t.Fatal("resume retained stale speed")
	}
	if meter.generation.Load() != 3 {
		t.Fatal("pause and resume did not reset speed samples")
	}
}

func TestDestinationHistoryDropdown(t *testing.T) {
	a := &app{}
	a.destination.Set("/current")
	a.destinationHistory.Set([]string{"/third", "/second", "/first"})
	tt := ui.NewTester(themedView(a, false), 760, 700)
	field, ok := tt.AccessNamed("目标文件夹路径")
	if !ok || field.Bounds.H < 28 {
		t.Fatalf("destination field has no input look: %+v (found %v)", field.Bounds, ok)
	}
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	for _, path := range a.destinationHistory.Get() {
		if _, ok := tt.Find(path); !ok {
			t.Fatalf("history item %q missing", path)
		}
	}
	if err := tt.Click("/second"); err != nil {
		t.Fatal(err)
	}
	if a.destination.Get() != "/second" || strings.Join(a.destinationHistory.Get(), ",") != "/third,/second,/first" {
		t.Fatalf("choosing history changed state unexpectedly: destination=%q history=%v", a.destination.Get(), a.destinationHistory.Get())
	}
	if _, ok := tt.Find("最近使用的目标文件夹"); ok {
		t.Fatal("history remained open after selection")
	}
	if err := tt.Click("目标文件夹历史"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("/first"); !ok {
		t.Fatal("arrow did not open history")
	}
	if err := tt.Click("目标文件夹历史"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("最近使用的目标文件夹"); ok {
		t.Fatal("arrow did not close history")
	}
	if err := tt.Click("目标文件夹历史"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("/first"); err != nil {
		t.Fatal(err)
	}
	if a.destination.Get() != "/first" {
		t.Fatalf("arrow selection: %q", a.destination.Get())
	}
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("/custom")
	if a.destination.Get() != "/custom" {
		t.Fatalf("editing after a history selection: %q", a.destination.Get())
	}
}

func TestDestinationHistoryAllowsTypingAndKeyboardSelection(t *testing.T) {
	a := &app{}
	a.destinationHistory.Set([]string{"/home/photos", "/home/videos"})
	tt := ui.NewTester(themedView(a, false), 760, 700)
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	tt.Type("photos")
	if a.destination.Get() != "photos" {
		t.Fatalf("manual input: %q", a.destination.Get())
	}
	if _, ok := tt.Find("/home/photos"); !ok {
		t.Fatal("matching history not visible")
	}
	if _, ok := tt.Find("/home/videos"); ok {
		t.Fatal("nonmatching history still visible")
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if a.destination.Get() != "/home/photos" {
		t.Fatalf("keyboard selection: %q", a.destination.Get())
	}
}

func TestDestinationHistoryDisabledWhileRunning(t *testing.T) {
	a := &app{}
	a.running.Set(true)
	a.destinationHistory.Set([]string{"/target"})
	a.cancel = func() {}
	tt := ui.NewTester(themedView(a, false), 760, 700)
	_ = tt.Click("目标文件夹路径")
	_ = tt.Click("目标文件夹历史")
	if _, ok := tt.Find("/target"); ok {
		t.Fatal("history opened during task")
	}
	if info, ok := tt.AccessNamed("目标文件夹路径"); !ok || !info.ReadOnly {
		t.Fatalf("target not read-only: %+v", info)
	}
}

func TestDestinationHistoryEmptyAllowsTyping(t *testing.T) {
	a := &app{}
	tt := ui.NewTester(themedView(a, false), 760, 700)
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/new")
	if a.destination.Get() != "/new" {
		t.Fatalf("manual input: %q", a.destination.Get())
	}
	if _, ok := tt.Find("最近使用的目标文件夹"); ok {
		t.Fatal("empty history opened")
	}
}

func TestDestinationHistoryLongPathAndDismissal(t *testing.T) {
	path := "/" + strings.Repeat("long-directory/", 100)
	a := &app{}
	a.destinationHistory.Set([]string{path})
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	panel, ok := tt.Find("最近使用的目标文件夹")
	if !ok || panel.X < 0 || panel.X+panel.W > 680 {
		t.Fatalf("history popup outside window: %+v (found %v)", panel, ok)
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.Find("最近使用的目标文件夹"); ok {
		t.Fatal("Escape did not close history")
	}
}

func TestAdvancedSettingsTakeEffectImmediately(t *testing.T) {
	a := &app{}
	a.verify.Set(true)
	a.hashMode.Set("xxHash3")
	a.preallocate.Set(true)
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("高级设置…")
	click("扩展属性")
	click("校验文件")
	if !a.preserveXattrs.Get() || a.verify.Get() {
		t.Fatal("settings did not update immediately")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.advanced.Get() || !a.preserveXattrs.Get() || a.verify.Get() {
		t.Fatal("closing dialog discarded settings")
	}
	click("高级设置…")
	click("关闭")
	if a.advanced.Get() || !a.preserveXattrs.Get() || a.verify.Get() {
		t.Fatal("close changed settings")
	}
}

func TestTargetDirectSettingAvailability(t *testing.T) {
	a := &app{}
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if err := tt.Click("高级设置…"); err != nil {
		t.Fatal(err)
	}
	info, ok := tt.AccessNamed("优先目标直接写入（Linux）")
	if !ok || info.Disabled != (runtime.GOOS != "linux") {
		t.Fatalf("incorrect setting availability: %+v (found %v)", info, ok)
	}
	if runtime.GOOS == "linux" {
		if err := tt.Click("优先目标直接写入（Linux）"); err != nil || !a.targetDirect.Get() {
			t.Fatalf("setting did not take effect: %v, %v", err, a.targetDirect.Get())
		}
	}
}

func TestMainWindowFiltersAreEditableAndReadOnlyDuringTask(t *testing.T) {
	a := &app{}
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	if err := tt.Click("包含过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("*.txt;照片/")
	if err := tt.Click("排除过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("*.tmp")
	if a.includeFilter.Get() != "*.txt;照片/" || a.excludeFilter.Get() != "*.tmp" {
		t.Fatalf("filter values: %q, %q", a.includeFilter.Get(), a.excludeFilter.Get())
	}
	a.running.Set(true)
	a.cancel, a.gate = func() {}, &copyengine.Gate{}
	tt.Frame()
	for _, label := range []string{"包含过滤", "排除过滤"} {
		if info, ok := tt.AccessNamed(label); !ok || !info.ReadOnly {
			t.Fatalf("%s should be read-only while running: %+v (found %v)", label, info, ok)
		}
	}
}

func TestAdvancedSettingsShowInvalidValues(t *testing.T) {
	a := &app{}
	a.hashMode.Set("xxHash3")
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for _, label := range []string{"高级设置…", "单次 I/O 大小"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	tt.Type("99")
	if a.chunkMB.Get() != "99" {
		t.Fatalf("value not updated immediately: %q", a.chunkMB.Get())
	}
	_, _, _, err := a.ioSettings()
	if err == nil {
		t.Fatal("invalid settings accepted")
	}
	if _, ok := tt.Find(err.Error()); !ok {
		t.Fatalf("validation error not visible: %v", err)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if a.advanced.Get() || a.chunkMB.Get() != "99" {
		t.Fatal("closing changed invalid value")
	}
	a.start()
	if !strings.HasPrefix(a.status.Get(), "失败：") || a.running.Get() {
		t.Fatal("task started with invalid value")
	}
}

func TestAdvancedSettingsVerifyOnly(t *testing.T) {
	a := &app{}
	a.operation.Set("仅校验")
	a.hashMode.Set("xxHash3")
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if err := tt.Click("高级设置…"); err != nil {
		t.Fatal(err)
	}
	if info, ok := tt.AccessNamed("校验文件"); !ok || !info.Disabled || !info.Checked {
		t.Fatalf("verify-only checkbox: %+v (found %v)", info, ok)
	}
	if info, ok := tt.AccessNamed("校验算法"); !ok || info.Disabled {
		t.Fatalf("verify-only algorithm: %+v (found %v)", info, ok)
	}
	chooseOption(t, tt, "校验算法", "SHA-256")
	if a.hashMode.Get() != "SHA-256" || a.verify.Get() {
		t.Fatalf("verify-only selection changed copy preference: algorithm=%q verify=%v", a.hashMode.Get(), a.verify.Get())
	}
}

func TestAdvancedDialogFollowsCurrentOperation(t *testing.T) {
	a := &app{}
	a.operation.Set("复制")
	a.verify.Set(true)
	a.hashMode.Set("xxHash3")
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	chooseOption(t, tt, "操作类型", "仅校验")
	tt.Frame()
	if err := tt.Click("高级设置…"); err != nil {
		t.Fatal(err)
	}
	panel, ok := tt.AccessNamed("高级设置")
	if !ok || panel.Bounds.W != 600 {
		t.Fatalf("advanced dialog width = %+v (found %v)", panel.Bounds, ok)
	}
	if info, ok := tt.AccessNamed("校验文件"); !ok || !info.Disabled || !info.Checked {
		t.Fatalf("verify-only dialog state is stale: %+v (found %v)", info, ok)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	chooseOption(t, tt, "操作类型", "复制")
	tt.Frame()
	if err := tt.Click("高级设置…"); err != nil {
		t.Fatal(err)
	}
	if info, ok := tt.AccessNamed("校验文件"); !ok || info.Disabled || !info.Checked {
		t.Fatalf("copy dialog state is stale: %+v (found %v)", info, ok)
	}
}

func TestMainContentDoesNotOverlapProgress(t *testing.T) {
	a := &app{}
	a.running.Set(true)
	a.canceling.Set(true)
	a.cancel = func() {}
	a.gate = &copyengine.Gate{}
	a.historyWarning.Set("历史记录仅在本次运行可用")
	a.status.Set("正在取消…")
	a.progress.Set(copyengine.Progress{Phase: "copying", TotalFiles: 20, PendingFiles: 2, ErrorCount: 1, Path: "/some/path", Strategy: copyengine.DiskDifferent, IOBackend: "buffered"})
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	settings, ok := tt.Find("包含过滤")
	if !ok {
		t.Fatal("missing strategy control")
	}
	progress, ok := tt.Find("任务进度")
	if !ok || settings.Y+settings.H > progress.Y {
		t.Fatalf("main settings overlap progress: settings=%+v progress=%+v", settings, progress)
	}
}

func TestAdvancedSettingsUnavailableDuringTask(t *testing.T) {
	a := &app{}
	a.running.Set(true)
	a.cancel = func() {}
	a.gate = &copyengine.Gate{}
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	_ = tt.Click("高级设置…")
	if a.advanced.Get() {
		t.Fatal("settings opened while a task was running")
	}
}

func TestProgressCardFixedAcrossTaskStates(t *testing.T) {
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	base := copyengine.Progress{Operation: copyengine.Copy, Phase: "copying", Started: started, TotalFiles: 100, CopiedFiles: 10, TotalBytes: 10000, CopiedBytes: 1000, Path: "/some/long/current/path", PendingFiles: 2, ErrorCount: 1, Strategy: copyengine.DiskDifferent, IOBackend: "buffered"}
	completed := base
	completed.Phase = "done"
	completed.Finished = started.Add(10 * time.Second)
	completed.CommittedBytes = 1000
	verifying := base
	verifying.Phase = "verifying"
	setRunning := func(a *app) {
		a.running.Set(true)
		a.cancel = func() {}
		a.gate = &copyengine.Gate{}
	}
	cases := []struct {
		name    string
		config  func(a *app)
		visible []string
	}{
		{"idle", func(a *app) { a.status.Set("选择来源与目标后开始复制") }, []string{"选择来源与目标后开始复制"}},
		{"scanning", func(a *app) {
			setRunning(a)
			a.status.Set("任务进行中…")
			a.progress.Set(copyengine.Progress{Phase: "scanning"})
		}, nil},
		{"copying", func(a *app) { setRunning(a); a.status.Set("任务进行中…"); a.progress.Set(base) }, []string{"校验队列 2 项", "并行读写 · " + ioBackendLabel("buffered"), "错误 1 项", "/some/long/current/path"}},
		{"verifying", func(a *app) { setRunning(a); a.status.Set("任务进行中…"); a.progress.Set(verifying) }, []string{"校验队列 2 项", "/some/long/current/path"}},
		{"paused", func(a *app) { setRunning(a); a.paused.Set(true); a.status.Set("已暂停"); a.progress.Set(base) }, []string{"已暂停", "/some/long/current/path"}},
		{"completed", func(a *app) { a.status.Set("复制完成"); a.progress.Set(completed) }, []string{"复制完成", completionStatistics(completed)}},
		{"completed_with_errors", func(a *app) {
			a.status.Set("任务完成，但有 1 项错误")
			a.errorReport.Set("example")
			a.progress.Set(completed)
		}, []string{"任务完成，但有 1 项错误", "错误 1 项", "查看错误", completionStatistics(completed)}},
		{"failed", func(a *app) { a.status.Set("失败：example"); a.errorReport.Set("example"); a.progress.Set(base) }, []string{"失败：example", "错误 1 项", "查看错误"}},
		{"canceled", func(a *app) { a.status.Set("已取消；已完成的文件保留"); a.progress.Set(base) }, []string{"已取消；已完成的文件保留", "错误 1 项"}},
	}
	for _, viewport := range [][2]int{{680, minimumWindowHeight - 60}, {680, minimumWindowHeight - 48}, {760, 752}} {
		for _, dark := range []bool{false, true} {
			var reference ui.Rect
			for i := range cases {
				tc := &cases[i]
				t.Run(tc.name, func(t *testing.T) {
					a := &app{}
					tc.config(a)
					tt := ui.NewTester(themedView(a, dark), float32(viewport[0]), float32(viewport[1]))
					card, ok := tt.Find("任务进度卡片")
					if !ok || card.H <= 0 || card.X < 0 || card.Y < 0 || card.X+card.W > float32(viewport[0]) || card.Y+card.H > float32(viewport[1]) {
						t.Fatalf("card outside viewport: %+v (found %v)", card, ok)
					}
					if i == 0 {
						reference = card
						// Text metrics vary slightly by content and platform, even with
						// the same font size and the same number of progress lines.
					} else if math.Abs(float64(card.X-reference.X)) > 1 ||
						math.Abs(float64(card.Y-reference.Y)) > 1 ||
						math.Abs(float64(card.W-reference.W)) > 1 ||
						math.Abs(float64(card.H-reference.H)) > 1 {
						t.Fatalf("card moved or resized: %+v; idle %+v", card, reference)
					}
					filter, ok := tt.Find("包含过滤")
					if !ok || filter.Y+filter.H > card.Y {
						t.Fatalf("filter overlaps card: %+v, card=%+v", filter, card)
					}
					cancel, ok := tt.Find("取消")
					if !ok || cancel.Y < card.Y+card.H || cancel.Y+cancel.H > float32(viewport[1]) {
						t.Fatalf("cancel outside footer: %+v, card=%+v", cancel, card)
					}
					for _, label := range tc.visible {
						r, ok := tt.Find(label)
						if !ok || r.Y < card.Y || r.Y+r.H > card.Y+card.H {
							t.Errorf("%q outside progress card: %+v (found %v), card=%+v", label, r, ok, card)
						}
					}
				})
			}
		}
	}
}

func TestProgressCardUsesContentMetricsAndHidesPlaceholders(t *testing.T) {
	var smallHeight float32
	for _, fontSize := range []float32{14, 20} {
		var referenceHeight float32
		for _, withErrors := range []bool{false, true} {
			a := &app{}
			if withErrors {
				a.errorReport.Set("example")
				a.progress.Set(copyengine.Progress{ErrorCount: 1})
			}
			tt := ui.NewTester(func() {
				palette := lightPalette()
				palette.FontSize = fontSize
				ui.Current().SetTheme(palette)
				a.view()
			}, 800, 900)
			card, ok := tt.Find("任务进度卡片")
			if !ok {
				t.Fatal("progress card missing")
			}
			if !withErrors {
				referenceHeight = card.H
				if _, ok := tt.AccessNamed("占位"); ok {
					t.Fatal("placeholder exposed to accessibility")
				}
			} else if card.H != referenceHeight {
				t.Fatalf("font size %v: errors changed card height: %v to %v", fontSize, referenceHeight, card.H)
			}
		}
		if fontSize == 14 {
			smallHeight = referenceHeight
		} else if referenceHeight <= smallHeight {
			t.Fatalf("card did not adapt to larger text: %v then %v", smallHeight, referenceHeight)
		}
	}
}

func TestProgressCardHasNoExtraCopyingLine(t *testing.T) {
	a := &app{}
	a.running.Set(true)
	a.cancel = func() {}
	a.gate = &copyengine.Gate{}
	a.status.Set("任务进行中…")
	a.progress.Set(copyengine.Progress{Phase: "copying", TotalFiles: 12, CopiedFiles: 4, TotalBytes: 1000, CopiedBytes: 600, PendingFiles: 2, Strategy: copyengine.DiskDifferent, IOBackend: "buffered", Path: "/source/example.mp4"})
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	card, cardOK := tt.Find("任务进度卡片")
	path, pathOK := tt.Find("/source/example.mp4")
	if !cardOK || !pathOK || card.Y+card.H-(path.Y+path.H) > 18 {
		t.Fatalf("extra empty line after current path: card=%+v (%v), path=%+v (%v)", card, cardOK, path, pathOK)
	}
}

func TestCompletedErrorStatusSharesLineAndKeepsDetailsVisible(t *testing.T) {
	a := &app{}
	a.status.Set("失败：" + strings.Repeat("较长错误信息", 30))
	a.errorReport.Set("example")
	a.progress.Set(copyengine.Progress{ErrorCount: 1})
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	card, cardOK := tt.Find("任务进度卡片")
	status, statusOK := tt.Find(a.status.Get())
	details, detailsOK := tt.Find("查看错误")
	if !cardOK || !statusOK || !detailsOK || status.Y != details.Y || details.X+details.W > card.X+card.W {
		t.Fatalf("error details outside status line: card=%+v (%v), status=%+v (%v), details=%+v (%v)", card, cardOK, status, statusOK, details, detailsOK)
	}
}

func TestExtraWindowHeightExpandsSourceInput(t *testing.T) {
	var previousHeight float32
	for i, height := range []int{minimumWindowHeight - 60, minimumWindowHeight + 40, minimumWindowHeight + 140} {
		a := &app{}
		a.status.Set("选择来源与目标后开始复制")
		tt := ui.NewTester(themedView(a, false), 760, float32(height))
		source, sourceOK := tt.Find("来源路径")
		filter, filterOK := tt.Find("包含过滤")
		card, cardOK := tt.Find("任务进度卡片")
		if !sourceOK || !filterOK || !cardOK {
			t.Fatalf("missing layout elements: source=%v filter=%v card=%v", sourceOK, filterOK, cardOK)
		}
		if gap := card.Y - (filter.Y + filter.H); gap < 0 || gap > 20 {
			t.Fatalf("unexpected gap between filters and progress at height %d: %v", height, gap)
		}
		if i > 0 && source.H <= previousHeight {
			t.Fatalf("source input did not grow with window: previous=%v current=%v", previousHeight, source.H)
		}
		previousHeight = source.H
	}
}

func TestDestinationHistoryClearFromDropdown(t *testing.T) {
	store := &destinationHistoryStore{path: filepath.Join(t.TempDir(), "history.json")}
	for _, path := range []string{"/first", "/second"} {
		if _, err := store.remember(path); err != nil {
			t.Fatal(err)
		}
	}
	a := &app{}
	a.destination.Set("/current")
	a.destinationHistory.Set([]string{"/second", "/first"})
	a.historyStore = store
	tt := ui.NewTester(themedView(a, false), 760, 700)
	if err := tt.Click("目标文件夹历史"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("清除历史记录"); err != nil {
		t.Fatal(err)
	}
	if len(a.destinationHistory.Get()) != 0 || a.destination.Get() != "/current" || a.historyWarning.Get() != "" {
		t.Fatalf("clear: history=%v destination=%q warning=%q", a.destinationHistory.Get(), a.destination.Get(), a.historyWarning.Get())
	}
	if got, err := store.load(); err != nil || len(got) != 0 {
		t.Fatalf("persisted history: %v, %v", got, err)
	}
	if _, ok := tt.Find("最近使用的目标文件夹"); ok {
		t.Fatal("history popup remained open")
	}
}

func TestFilteringHistoryCannotSelectClearWithEnter(t *testing.T) {
	a := &app{}
	a.destinationHistory.Set([]string{"/first"})
	tt := ui.NewTester(themedView(a, false), 760, 700)
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	tt.Type("no match")
	if _, ok := tt.Find("清除历史记录"); ok {
		t.Fatal("clear action visible in filtered list")
	}
	tt.Key(0, ui.KeyEnter)
	if len(a.destinationHistory.Get()) != 1 || a.destination.Get() != "no match" {
		t.Fatalf("typing cleared history: %v, %q", a.destinationHistory.Get(), a.destination.Get())
	}
}

func TestDestinationHistoryClearWithKeyboard(t *testing.T) {
	a := &app{}
	a.destination.Set("/current")
	a.destinationHistory.Set([]string{"/first", "/second"})
	tt := ui.NewTester(themedView(a, false), 760, 700)
	if err := tt.Click("目标文件夹历史"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if len(a.destinationHistory.Get()) != 0 || a.destination.Get() != "/current" {
		t.Fatalf("keyboard clear: %v, %q", a.destinationHistory.Get(), a.destination.Get())
	}
}

func TestDestinationHistoryClearVisibleWithFullList(t *testing.T) {
	a := &app{}
	a.destinationHistory.Set([]string{"/one", "/two", "/three", "/four", "/five", "/six", "/seven"})
	tt := ui.NewTester(themedView(a, false), 680, minimumWindowHeight-48)
	if err := tt.Click("目标文件夹历史"); err != nil {
		t.Fatal(err)
	}
	item, ok := tt.Find("清除历史记录")
	if !ok || item.X < 0 || item.Y < 0 || item.X+item.W > 680 || item.Y+item.H > minimumWindowHeight-48 {
		t.Fatalf("clear action outside viewport: %+v (found %v)", item, ok)
	}
}
