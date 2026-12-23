package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const clearHistoryChoice = "\x00clear-destination-history"

// destinationInput keeps text editing, file drops and history in one field.
// The field is made anew as a task starts or ends so that drops are not taken
// while a task runs.
func (a *app) destinationInput() {
	ui.Dynamic(func() {
		running := a.running.Get()
		box := ui.Box().Style(s.Grow(1), s.MinWidth(0))
		box.Children(func() {
			cb := ui.ComboboxBase(&a.destination)
			targetDrag := ui.NewSignal(false)
			field := cb.Input.
				Placeholder(a.trV("选择或拖入已有文件夹")).
				ReadOnly(running).
				AutoComplete(ui.AutoCompleteList)
			field.Style(
				s.Width(s.Fill), s.MinWidth(0),
				// Match MyGo's text input look; the extra right padding keeps
				// the text clear of the history button.
				s.Padding(6, 36, 6, 10), s.MinHeight(28),
				s.Radius(8), s.Overflow(s.Clip),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Hover(s.BorderColor(s.Palette.BorderStrong)),
				s.Focused(s.BorderColor(s.Palette.Accent)),
				s.Invalid(s.BorderColor(s.Palette.Danger)),
			)
			field.Label(a.trV("目标文件夹路径"))
			field.OnChange(func() {
				if a.targetDropPending.Get() {
					a.cancelTargetDrop()
				}
			})
			if !running {
				field.OnPaste(func(text string) bool {
					paths, handled, err := clipboardFiles(ui.Current().Clipboard(), text)
					if !handled {
						return false
					}
					if err != nil {
						a.status.Set("失败：" + err.Error())
					} else {
						a.startTargetDrop(paths)
					}
					return true
				})
				field.OnFileDrop(func(paths []string) { a.startTargetDrop(paths) })
				field.OnFileDragOver(func(over bool) { targetDrag.Set(over) })
				field.Style(s.Dynamic(func() s.Attr {
					if targetDrag.Get() {
						return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
					}
					return s.Attr{}
				}))
			}
			ui.Box().Style(
				s.Position(s.Absolute), s.Right(2), s.Top(0), s.Bottom(0), s.Width(32),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				arrow := iconButton(iconChevronDown, a.trV("目标文件夹历史"), true, func() {
					field.Focus()
					cb.SetOpen(!cb.Open())
				})
				arrow.KeepFocus().Disabled(func() bool { return a.running.Get() || len(a.destinationHistory.Get()) == 0 })
			})
			cb.Popup(func(panel ui.Element) {
				panel.Label(a.trV("最近使用的目标文件夹"))
				panel.Style(
					s.Padding(4), s.Gap(2),
					s.MaxWidth(func() s.Length {
						return s.Px(max(0, ui.Current().Size().Get().Width-40))
					}),
					s.Radius(8), s.Background(s.Palette.Surface),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: s.RGBA(0, 0, 0, .12)}),
				)
				itemStyle := s.Of(
					s.Width(s.Fill), s.MinWidth(0), s.Padding(6, 10), s.Radius(8),
					s.Checked(s.Background(s.Palette.Accent.Alpha(.12))),
				)
				options := func() []string {
					all := a.destinationHistory.Get()
					filter := cb.Filter()
					if filter == "" {
						if len(all) == 0 {
							return nil
						}
						out := make([]string, 0, len(all)+1)
						out = append(out, all...)
						// While typing, the first filtered item is automatically selected by
						// Enter. Keep the clear action out of that list to avoid data loss.
						return append(out, clearHistoryChoice)
					}
					lower := strings.ToLower(filter)
					var out []string
					for _, path := range all {
						if strings.Contains(strings.ToLower(path), lower) {
							out = append(out, path)
						}
					}
					return out
				}
				ui.For(options, func(v string) string { return v }, func(v string) {
					if v == clearHistoryChoice {
						item := cb.Item(v).Label(a.trV("清除历史记录")).Style(itemStyle)
						item.OnClick(func() {
							a.destination.Set(a.validDestination)
							a.clearDestinationHistory()
						})
						item.Children(func() {
							ui.Text(a.trV("清除历史记录")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					item := cb.Item(v).Label(v).Style(itemStyle)
					item.OnClick(func() {
						a.cancelTargetDrop()
						a.destination.Set(v)
					})
					item.Children(func() {
						ui.Text(v).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(v)
					})
				})
			})
		})
	})
}
