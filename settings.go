package main

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) advancedDialog() {
	ui.Dialog(&a.advanced, func(panel ui.Element) {
		// The dialog is made each time it opens; the operation cannot change
		// while it is modal, so reading it once per opening is enough.
		verifyOnly := a.operation.Peek() == "仅校验"
		panel.Label(a.trV("高级设置"))
		panel.Style(s.Width(600), s.MaxWidth(600), s.Height(460), s.Padding(22), s.Gap(12))
		ui.Text(a.trV("高级设置")).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(a.trV("语言")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.SelectNamed(&a.language, []string{"", "en"}, func(v string) string {
				if v == "en" {
					return "English"
				}
				return "简体中文"
			}).Label(a.trV("界面语言")).Style(s.Width(160), s.MinWidth(0))
			ui.Text(a.trV("主题")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.SelectNamed(&a.themeMode, []string{"", "light", "dark"}, func(v string) string {
				switch v {
				case "light":
					return a.tr("亮色")
				case "dark":
					return a.tr("暗色")
				default:
					return a.tr("自动")
				}
			}).Label(a.trV("界面主题")).Style(s.Width(130), s.MinWidth(0))
		})
		ui.Text(a.trV("文件属性与空间")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(18)).Children(func() {
			checkbox(&a.preserveXattrs, a.trV("扩展属性"), verifyOnly)
			checkbox(&a.preserveACL, a.trV("ACL"), verifyOnly)
			checkbox(&a.preserveHardlinks, a.trV("硬链接"), verifyOnly)
			checkbox(&a.preallocate, a.trV("预分配空间"), verifyOnly)
		})
		ui.Text(a.trV("校验")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			if verifyOnly {
				checked := ui.NewSignal(true)
				checkbox(checked, a.trV("校验文件"), true)
			} else {
				checkbox(&a.verify, a.trV("校验文件"), false)
			}
			ui.SelectNamed(&a.hashMode, []string{"xxHash3", "SHA-256", "SHA-512", "SHA3-256", "SHA3-512", "SHA-1", "MD5"}, a.tr).
				Label(a.trV("校验算法")).
				Style(s.Width(140), s.MinWidth(0)).
				Disabled(func() bool { return !a.verify.Get() && !verifyOnly })
			checkbox(&a.verifySourceAgain, a.trV("重读来源"), func() bool { return !a.verify.Get() || verifyOnly })
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ioField := func(caption, placeholder, label string, value *ui.Signal[string]) {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Text(a.trV(caption)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.TextInput(value).Placeholder(placeholder).Label(a.trV(label)).Style(s.Width(s.Fill))
				})
			}
			ioField("单次 I/O（MiB）", "2", "单次 I/O 大小", &a.chunkMB)
			ioField("同盘缓冲（MiB）", "32", "同盘缓冲大小", &a.batchMB)
			ioField("时间容差（毫秒）", "0", "时间容差", &a.toleranceMS)
		})
		checkbox(&a.targetDirect, a.trV("优先目标直接写入（Linux）"), verifyOnly || runtime.GOOS != "linux").
			Tooltip(a.trV("来源使用程序缓冲区读取，目标尝试直接写入；不支持时在写入前回退。稀疏文件保留原有处理方式。"))
		ui.Show(func() bool {
			_, _, _, err := a.ioSettings()
			return err != nil
		}, func() {
			ui.Text(func() string {
				if _, _, _, err := a.ioSettings(); err != nil {
					return a.localizeMessage(err.Error())
				}
				return ""
			}).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.Danger)).
				Tooltip(func() string {
					if _, _, _, err := a.ioSettings(); err != nil {
						return a.localizeMessage(err.Error())
					}
					return ""
				})
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0))
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			ui.Spacer()
			button(a.trV("关闭"), buttonSecondary, func() { a.advanced.Set(false) })
		})
	})
}
