package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"fastcopy-go/internal/copyengine"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/icon.png
var appIcon []byte

const minimumWindowHeight = 740

// app holds the window's state. Settings and task progress live in signals so
// the retained interface follows them; plain fields hold handles and data only
// the UI thread touches.
type app struct {
	win       *mygo.Window
	maximized ui.Signal[bool]

	sources, destination, mode, diskMode, hashMode, operation, status ui.Signal[string]
	chunkMB, batchMB, toleranceMS, includeFilter, excludeFilter       ui.Signal[string]
	errorReport, language, themeMode                                  ui.Signal[string]
	preferencesWarning, historyWarning                                ui.Signal[string]

	verify, verifySourceAgain, preserveXattrs, preserveACL, preserveHardlinks, preallocate, targetDirect ui.Signal[bool]
	nonStop, advanced, paused, canceling, running, targetDropPending, speedValid                         ui.Signal[bool]

	progress           ui.Signal[copyengine.Progress]
	liveSpeed          ui.Signal[int64]
	destinationHistory ui.Signal[[]string]

	gate                  *copyengine.Gate
	cancel                context.CancelFunc
	speedMeter            *speedMeter
	historyStore          *destinationHistoryStore
	preferencesStore      *preferencesStore
	lastPreferences       preferences
	preferencesSaveFailed bool
	closing               bool
	validDestination      string
	targetDropID          uint64
	checkDroppedDirectory func(string, func(error))
}

func (a *app) pick(directory, destination bool) {
	if destination {
		a.cancelTargetDrop()
	}
	title := a.tr("选择路径")
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Directory: directory, Multiple: !destination, Title: title})
		mygo.RunOnMain(func() {
			if err != nil {
				a.status.Set(err.Error())
			} else if len(paths) > 0 && !a.running.Get() {
				if destination {
					if strings.Contains(paths[0], "\n") {
						a.status.Set("无法添加包含换行符的路径")
					} else {
						a.destination.Set(paths[0])
					}
				} else {
					a.appendSources(paths)
				}
			}
		})
	}()
}

func (a *app) start() {
	if a.targetDropPending.Get() {
		a.status.Set(checkingTargetStatus)
		return
	}
	var paths []string
	for _, line := range strings.Split(a.sources.Get(), "\n") {
		if line != "" {
			paths = append(paths, line)
		}
	}
	mode := copyengine.SizeDate
	switch a.mode.Get() {
	case "覆盖":
		mode = copyengine.Overwrite
	case "跳过已有文件":
		mode = copyengine.Skip
	case "仅覆盖较旧文件":
		mode = copyengine.Update
	}
	diskMode := copyengine.DiskAuto
	switch a.diskMode.Get() {
	case "同一硬盘":
		diskMode = copyengine.DiskSame
	case "不同设备 / SSD":
		diskMode = copyengine.DiskDifferent
	}
	hashMode := map[string]copyengine.HashMode{"xxHash3": copyengine.HashXXH3, "SHA-256": copyengine.HashSHA256, "SHA-512": copyengine.HashSHA512, "SHA3-256": copyengine.HashSHA3_256, "SHA3-512": copyengine.HashSHA3_512, "SHA-1": copyengine.HashSHA1, "MD5": copyengine.HashMD5}[a.hashMode.Get()]
	operation := copyengine.Copy
	if a.operation.Get() == "仅校验" {
		operation = copyengine.VerifyOnly
	}
	chunk, batch, tolerance, err := a.ioSettings()
	if err != nil {
		a.status.Set("失败：" + err.Error())
		return
	}
	opt := copyengine.Options{Sources: paths, Destination: a.destination.Get(), Mode: mode, Verify: a.verify.Get(), DiskMode: diskMode, HashMode: hashMode, VerifySourceAgain: a.verifySourceAgain.Get(), PreserveXattrs: a.preserveXattrs.Get(), PreserveACL: a.preserveACL.Get(), PreserveHardlinks: a.preserveHardlinks.Get(), Preallocate: a.preallocate.Get(), TargetDirect: a.targetDirect.Get(), Operation: operation, NonStop: a.nonStop.Get(), BufferSize: chunk, BatchSize: batch, TimestampTolerance: tolerance, IncludePatterns: strings.Split(a.includeFilter.Get(), ";"), ExcludePatterns: strings.Split(a.excludeFilter.Get(), ";")}
	a.gate = &copyengine.Gate{}
	a.paused.Set(false)
	a.canceling.Set(false)
	opt.Gate = a.gate
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.running.Set(true)
	a.status.Set("任务进行中…")
	a.progress.Set(copyengine.Progress{})
	a.liveSpeed.Set(0)
	a.speedValid.Set(false)
	a.errorReport.Set("")
	store := a.historyStore
	historySnapshot := append([]string(nil), a.destinationHistory.Get()...)
	gate := a.gate
	meter := &speedMeter{}
	meter.reset(time.Now())
	a.speedMeter = meter
	speedDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-speedDone:
				return
			case <-ticker.C:
				speed, generation := meter.sample(time.Now())
				mygo.RunOnMain(func() {
					if a.running.Get() && !a.paused.Get() && a.gate == gate && meter.generation.Load() == generation {
						a.liveSpeed.Set(speed)
						a.speedValid.Set(true)
					}
				})
			}
		}
	}()
	go func() {
		last := time.Time{}
		recorded := false
		result, err := copyengine.Run(ctx, opt, func(p copyengine.Progress) {
			meter.processed.Store(p.CopiedBytes)
			if !recorded && p.Destination != "" {
				recorded = true
				history := recentDestination(historySnapshot, p.Destination)
				warning := ""
				if store == nil {
					warning = "历史记录仅在本次运行可用"
				} else if saved, e := store.remember(p.Destination); e != nil {
					warning = "无法保存历史记录：" + e.Error()
				} else {
					history = saved
				}
				mygo.RunOnMain(func() { a.destinationHistory.Set(history); a.historyWarning.Set(warning) })
			}
			if p.Phase != "done" && time.Since(last) < 100*time.Millisecond {
				return
			}
			last = time.Now()
			mygo.RunOnMain(func() { a.progress.Set(p) })
		})
		close(speedDone)
		mygo.RunOnMain(func() {
			a.progress.Set(result.Progress)
			a.running.Set(false)
			a.speedMeter = nil
			a.cancel = nil
			a.gate = nil
			a.paused.Set(false)
			a.canceling.Set(false)
			if a.closing {
				a.win.Close()
				return
			}
			switch {
			case errors.Is(err, context.Canceled):
				a.status.Set("已取消；已完成的文件保留")
			case err != nil:
				a.errorReport.Set(err.Error())
				if result.Progress.ErrorCount > 0 {
					a.status.Set(fmt.Sprintf("任务完成，但有 %d 项错误", result.Progress.ErrorCount))
				} else {
					a.status.Set("失败：" + err.Error())
				}
			default:
				if opt.Operation == copyengine.VerifyOnly {
					a.status.Set("校验完成")
				} else {
					a.status.Set("复制完成")
				}
			}
		})
	}()
}

func (a *app) ioSettings() (int, int, time.Duration, error) {
	return parseIOSettings(a.chunkMB.Get(), a.batchMB.Get(), a.toleranceMS.Get())
}

func parseIOSettings(chunkMB, batchMB, toleranceMS string) (int, int, time.Duration, error) {
	parse := func(value string, fallback, min, max int) (int, error) {
		if strings.TrimSpace(value) == "" {
			return fallback, nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < min || n > max {
			return 0, fmt.Errorf("请输入 %d 到 %d 之间的整数", min, max)
		}
		return n, nil
	}
	chunk, err := parse(chunkMB, 2, 1, 16)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("单次 I/O 大小：%w", err)
	}
	batch, err := parse(batchMB, 32, 1, 256)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("同盘缓冲：%w", err)
	}
	if batch < chunk {
		return 0, 0, 0, errors.New("同盘缓冲不能小于单次 I/O 大小")
	}
	ms, err := parse(toleranceMS, 0, 0, 86400000)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("时间容差：%w", err)
	}
	return chunk * 1024 * 1024, batch * 1024 * 1024, time.Duration(ms) * time.Millisecond, nil
}

func bytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// completionStatistics uses committed logical bytes and the whole task duration,
// including scanning, verification, and pauses.
func completionStatistics(p copyengine.Progress) string {
	return (&app{}).completionStatistics(p)
}

func (a *app) completionStatistics(p copyengine.Progress) string {
	if p.Operation != copyengine.Copy || p.Started.IsZero() || p.Finished.IsZero() {
		return ""
	}
	elapsed := p.Finished.Sub(p.Started)
	if elapsed <= 0 {
		return ""
	}
	speed := float64(p.CommittedBytes) / elapsed.Seconds()
	speedBytes := int64(math.MaxInt64)
	if speed < float64(math.MaxInt64) {
		speedBytes = int64(speed)
	}
	duration := fmt.Sprintf(a.tr("%.2f 秒"), elapsed.Seconds())
	if elapsed < time.Second {
		duration = fmt.Sprintf(a.tr("%.1f 毫秒"), float64(elapsed)/float64(time.Millisecond))
	} else if elapsed >= time.Minute {
		seconds := int64(elapsed.Round(time.Second) / time.Second)
		duration = fmt.Sprintf(a.tr("%d 分 %02d 秒"), seconds/60, seconds%60)
	}
	return fmt.Sprintf(a.tr("平均速度 %s/s · 总耗时 %s · 已复制 %s（逻辑大小）"), bytes(speedBytes), duration, bytes(p.CommittedBytes))
}

func (a *app) view() {
	a.watchState()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, 28, 6), s.Gap(6)).Children(func() {
				a.viewHeaderRow()
				a.viewPathsCard()
				a.viewTaskSettings()
			})
		})
		// Progress and cancellation stay visible beneath the task settings.
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 28, 20), s.Gap(10)).Children(func() {
			ui.Column().Label(a.trV("任务进度卡片")).Style(
				s.Width(s.Fill), s.NoShrink(true), s.Padding(12, 18), s.Gap(5),
				s.Radius(12), s.Background(s.Palette.Surface),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Dynamic(a.progressCardContent)
			})
			ui.Dynamic(func() {
				running := a.running.Get()
				paused := a.paused.Get()
				canceling := a.canceling.Get()
				a.footerRow(running, paused, canceling, a.operation.Get() == "仅校验")
			})
		})
	})
	a.advancedDialog()
}

func (a *app) viewHeaderRow() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Box().Style(
			s.Width(36), s.Height(36), s.Radius(12),
			s.Background(s.Palette.Accent.Alpha(.12)),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(iconCopy()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Text(a.trV("文件复制")).Style(s.FontSize(22), s.FontWeight(s.Bold))
			ui.Text(a.trV("选择来源和目标，开始一个复制任务")).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool { return a.preferencesWarning.Get() != "" }, func() {
			ui.Text(func() string { return a.localizeMessage(a.preferencesWarning.Get()) }).
				Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.Danger)).
				Tooltip(func() string { return a.localizeMessage(a.preferencesWarning.Get()) })
		})
		checkbox(&a.nonStop, a.trV("遇错继续"), func() bool { return a.running.Get() })
		button(a.trV("高级设置…"), buttonSecondary, func() { a.advanced.Set(true) }).
			Disabled(func() bool { return a.running.Get() })
	})
}

func (a *app) viewPathsCard() {
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Padding(12), s.Gap(6), s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconFiles()).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))
			ui.Text(a.trV("来源")).Style(s.FontWeight(s.Bold))
			ui.Spacer()
			button(a.trV("清空"), buttonGhost, func() { a.sources.Set("") }).
				Disabled(func() bool { return a.running.Get() })
			button(a.trV("添加文件"), buttonSecondary, func() { a.pick(false, false) }).
				Disabled(func() bool { return a.running.Get() })
			button(a.trV("添加文件夹"), buttonSecondary, func() { a.pick(true, false) }).
				Disabled(func() bool { return a.running.Get() })
		})
		// The field is made anew as a task starts or ends so that it takes no
		// drops while one runs.
		ui.Dynamic(func() {
			running := a.running.Get()
			sourceDrag := ui.NewSignal(false)
			source := ui.TextArea(&a.sources).
				Placeholder(a.trV("选择、拖入或粘贴文件、文件夹，也可以输入路径（每行一个路径）")).
				ReadOnly(running)
			source.Label(a.trV("来源路径"))
			if !running {
				source.OnPaste(func(text string) bool {
					paths, handled, err := clipboardFiles(ui.Current().Clipboard(), text)
					if !handled {
						return false
					}
					if err != nil {
						a.status.Set("失败：" + err.Error())
					} else {
						a.appendSources(paths)
					}
					return true
				})
				source.OnFileDrop(func(paths []string) { a.appendSources(paths) })
				source.OnFileDragOver(func(over bool) { sourceDrag.Set(over) })
				source.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(56), s.Dynamic(func() s.Attr {
					if sourceDrag.Get() {
						return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
					}
					return s.Attr{}
				}))
			} else {
				source.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(56))
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconFolderOpen()).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))
			ui.Text(a.trV("目标文件夹")).Style(s.FontWeight(s.Bold))
			ui.Show(func() bool { return a.historyWarning.Get() != "" }, func() {
				ui.Text(func() string { return a.localizeMessage(a.historyWarning.Get()) }).
					Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted)).
					Tooltip(func() string { return a.localizeMessage(a.historyWarning.Get()) })
			})
			ui.Spacer()
			button(a.trV("浏览…"), buttonSecondary, func() { a.pick(true, true) }).
				Disabled(func() bool { return a.running.Get() })
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			a.destinationInput()
		})
	})
}

func (a *app) viewTaskSettings() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Width(func() s.Length {
			if a.language.Get() == "en" {
				return s.Px(140)
			}
			return s.Px(110)
		}), s.Gap(5)).Children(func() {
			ui.Text(a.trV("操作")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.SelectNamed(&a.operation, []string{"复制", "仅校验"}, a.tr).
				Label(a.trV("操作类型")).
				Style(s.Width(s.Fill), s.MinWidth(0)).
				Disabled(func() bool { return a.running.Get() })
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Text(a.trV("已存在的文件")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.SelectNamed(&a.mode, []string{"大小或时间不同", "覆盖", "跳过已有文件", "仅覆盖较旧文件"}, a.tr).
				Label(a.trV("已存在文件的处理方式")).
				Style(s.Width(s.Fill), s.MinWidth(0)).
				Disabled(func() bool { return a.running.Get() || a.operation.Get() == "仅校验" })
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Text(a.trV("读写策略")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.SelectNamed(&a.diskMode, []string{"自动", "同一硬盘", "不同设备 / SSD"}, a.tr).
				Label(a.trV("读写策略选择")).
				Style(s.Width(s.Fill), s.MinWidth(0)).
				Disabled(func() bool { return a.running.Get() || a.operation.Get() == "仅校验" })
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(a.trV("包含")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).
			Tooltip(a.trV("多个过滤规则用分号分隔"))
		include := ui.TextInput(&a.includeFilter).
			Placeholder(a.trV("例如 *.txt;照片/")).
			ReadOnly(func() bool { return a.running.Get() })
		include.Label(a.trV("包含过滤"))
		include.Style(s.Grow(1), s.MinWidth(0))
		ui.Text(a.trV("排除")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).
			Tooltip(a.trV("多个过滤规则用分号分隔"))
		exclude := ui.TextInput(&a.excludeFilter).
			Placeholder(a.trV("例如 *.tmp;缓存/")).
			ReadOnly(func() bool { return a.running.Get() })
		exclude.Label(a.trV("排除过滤"))
		exclude.Style(s.Grow(1), s.MinWidth(0))
	})
}

// progressCardContent makes the card's content from the task state.
func (a *app) progressCardContent() {
	running := a.running.Get()
	paused := a.paused.Get()
	canceling := a.canceling.Get()
	p := a.progress.Get()
	status := a.status.Get()
	liveSpeed := a.liveSpeed.Get()
	speedValid := a.speedValid.Get()
	errorReport := a.errorReport.Get()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(a.tr("任务进度")).Style(s.FontWeight(s.Bold))
		ui.Spacer()
		if running && !paused && speedValid && p.TotalFiles > 0 {
			label := "处理速度 " + bytes(liveSpeed) + "/s"
			if liveSpeed == 0 {
				label = "处理速度 暂无进度"
			}
			ui.Text(a.localizeMessage(label)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).
				Tooltip(a.tr("每半秒更新，按最近约 3 秒内已完成的逻辑处理量计算；暂无进度可能表示读写或同步尚未完成，不表示磁盘空闲。稀疏文件空洞和保留的硬链接也会计入，不代表物理磁盘吞吐量。"))
			ui.Box().Style(s.Width(12))
		}
		ui.Text(a.tr(a.phaseOf(p, running, paused, canceling, status))).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
	ui.ProgressBar(progressValue(p)).Label(a.tr("复制进度"))
	lines := 0
	if p.TotalFiles > 0 {
		stats := fmt.Sprintf(a.tr("%s / %s  ·  完成 %d / %d 个文件  ·  跳过 %d"), bytes(p.CopiedBytes+p.SkippedBytes), bytes(p.TotalBytes), p.CopiedFiles, p.TotalFiles, p.SkippedFiles)
		ui.Text(stats).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
		lines++
	}
	stats := ""
	if !running {
		stats = a.completionStatistics(p)
	}
	if stats != "" {
		ui.Text(stats).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).
			Tooltip(a.tr("按成功复制文件的逻辑大小计算；耗时包含扫描、校验和暂停时间。稀疏文件及硬链接的逻辑大小可能大于实际写入量。 ") + stats)
		lines++
	}
	hasDetails := p.PendingFiles > 0 || (p.Strategy != "" && running) || p.ErrorCount > 0 || errorReport != ""
	showStatus := status != "" && status != "任务进行中…" && !(running && (paused || canceling))
	inlineStatus := !running && showStatus && hasDetails
	if hasDetails {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			if p.PendingFiles > 0 {
				ui.Text(fmt.Sprintf(a.tr("校验队列 %d 项"), p.PendingFiles)).
					Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
			}
			if p.Strategy != "" && running {
				if p.PendingFiles > 0 {
					ui.Text("·").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}
				strategy := a.tr(map[copyengine.DiskMode]string{copyengine.DiskSame: "同盘批量", copyengine.DiskDifferent: "并行读写"}[p.Strategy])
				backend := a.tr(ioBackendLabel(p.IOBackend))
				detail := strategy + " · " + backend
				if strings.HasPrefix(p.IOBackend, "batch_") && p.BatchFiles > 1 {
					detail += fmt.Sprintf(a.tr(" · %d 个文件"), p.BatchFiles)
				}
				tip := detail + " · " + a.tr(ioBackendExplanation(p.IOBackend))
				if p.IOBackendReason != "" {
					label := " 回退原因："
					if p.IOBackend == "target_direct" || p.IOBackend == "batch_write_direct" {
						label = " 说明："
					}
					tip += a.tr(label) + a.localizeMessage(p.IOBackendReason)
				}
				ui.Text(detail).Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted)).
					Tooltip(tip)
			}
			if inlineStatus {
				color := s.Palette.TextMuted
				if strings.HasPrefix(status, "失败：") {
					color = s.Palette.Danger
				}
				ui.Text(a.localizeMessage(status)).
					Style(s.FontSize(12), s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.TextColor(color)).
					Tooltip(a.localizeMessage(status))
			}
			if p.ErrorCount > 0 {
				ui.Text(fmt.Sprintf(a.tr("错误 %d 项"), p.ErrorCount)).
					Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			}
			if errorReport != "" {
				ui.Link(a.tr("查看错误"), "").Style(s.FontSize(12)).OnClick(func() {
					detail := a.localizeMessage(a.errorReport.Peek())
					title, message := a.tr("任务错误"), a.tr("以下项目未能完成")
					go func() {
						_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageError, Title: title, Message: message, Detail: detail})
					}()
				})
			}
		})
		lines++
	}
	if showStatus && !inlineStatus {
		color := s.Palette.TextMuted
		if strings.HasPrefix(status, "失败：") {
			color = s.Palette.Danger
		}
		ui.Text(a.localizeMessage(status)).
			Style(s.FontSize(12), s.SingleLine(true), s.TextColor(color)).
			Tooltip(a.localizeMessage(status))
		lines++
	} else if p.Path != "" && running {
		ui.Text(p.Path).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(p.Path)
		lines++
	}
	// Empty lines keep the same text metrics without exposing placeholder
	// content to the user or assistive technologies.
	for ; lines < 3; lines++ {
		ui.Text("占位").Style(s.FontSize(12), s.SingleLine(true), s.Invisible(true))
	}
}

func (a *app) footerRow(running, paused, canceling, verifyOnly bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(a.tr("不会删除来源文件")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Spacer()
		button(a.tr("取消"), buttonOutline, func() {
			a.canceling.Set(true)
			a.cancel()
			a.status.Set("正在取消…")
		}).Disabled(!running || canceling)
		if running {
			label := "暂停"
			if paused {
				label = "继续"
			}
			button(a.tr(label), buttonPrimary, func() {
				if a.speedMeter != nil {
					a.speedMeter.reset(time.Now())
				}
				if a.paused.Peek() {
					a.gate.Resume()
					a.paused.Set(false)
					a.speedValid.Set(false)
					a.status.Set("任务进行中…")
				} else {
					a.gate.Pause()
					a.paused.Set(true)
					a.status.Set("已暂停")
				}
			}).Disabled(canceling)
		} else {
			actionLabel := "开始复制"
			if verifyOnly {
				actionLabel = "开始校验"
			}
			button(a.tr(actionLabel), buttonPrimary, a.start).
				Disabled(func() bool { return a.targetDropPending.Get() })
		}
	})
}

func (a *app) phaseOf(p copyengine.Progress, running, paused, canceling bool, status string) string {
	phase := map[string]string{"scanning": "扫描中", "copying": "复制中", "verifying": "校验中", "done": "已完成", "error": "有错误"}[p.Phase]
	if !running && p.Phase != "done" && p.Phase != "error" {
		phase = "待开始"
	}
	if strings.HasPrefix(status, "失败：") {
		phase = "未完成"
	}
	if strings.HasPrefix(status, "已取消") {
		phase = "已取消"
	}
	if running && paused {
		phase = "已暂停"
	}
	if running && canceling {
		phase = "正在取消"
	}
	return phase
}

func progressValue(p copyengine.Progress) float64 {
	value := float64(0)
	if p.TotalBytes > 0 {
		value = float64(p.CopiedBytes+p.SkippedBytes) / float64(p.TotalBytes)
	}
	if p.Phase == "done" {
		value = 1
	}
	if p.Phase == "scanning" {
		value = -1
	}
	return value
}

// watchState keeps non-element state in step with the app's signals.
func (a *app) watchState() {
	ui.Watch(a.preferences, func(p, prev preferences) {
		if a.preferencesStore == nil || p == a.lastPreferences {
			return
		}
		a.lastPreferences = p
		a.savePreferencesValue(p)
	})
	ui.Watch(func() string { return a.destination.Get() }, func(v, prev string) {
		if v != clearHistoryChoice {
			a.validDestination = v
		}
	})
}

func main() {
	command, code := parseCommand(os.Args[1:], os.Stdout, os.Stderr)
	if code >= 0 {
		os.Exit(code)
	}
	if !command.gui {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		code := runCLI(ctx, command, os.Stdout, os.Stderr)
		stop()
		os.Exit(code)
	}
	if err := mygo.Theme.SetGTKCSS(linuxWindowCSS); err != nil {
		log.Printf("设置窗口样式失败: %v", err)
	}
	a := command.newApp()
	a.applyPreferences(defaultPreferences())
	preferencesStore, preferencesErr := defaultPreferencesStore()
	if preferencesErr == nil {
		a.preferencesStore = preferencesStore
		var saved preferences
		saved, preferencesErr = preferencesStore.load()
		if preferencesErr == nil {
			a.applyPreferences(saved)
		}
	}
	if preferencesErr != nil {
		a.preferencesWarning.Set("无法读取设置：" + preferencesErr.Error())
	}
	a.lastPreferences = a.preferences()
	store, err := defaultHistoryStore()
	if err != nil {
		a.historyWarning.Set("无法读取历史记录：" + err.Error())
	} else {
		a.historyStore = store
		history, err := store.load()
		if err != nil {
			a.historyWarning.Set("无法读取历史记录：" + err.Error())
		} else {
			a.destinationHistory.Set(history)
		}
	}
	mygo.App.WhenReady(func() {
		a.win = newMainWindow(a)
		if err := a.win.SetIcon(appIcon); err != nil {
			log.Printf("设置窗口图标失败: %v", err)
		}
		a.win.OnMaximize(func() { a.maximized.Set(true) })
		a.win.OnUnmaximize(func() { a.maximized.Set(false) })
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.running.Get() {
				e.PreventDefault()
				a.closing = true
				a.canceling.Set(true)
				a.status.Set("正在取消…")
				a.cancel()
			}
		})
		a.win.OnClosed(func() {
			a.flushPreferences()
			if a.cancel != nil {
				a.cancel()
			}
			mygo.App.Quit()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
