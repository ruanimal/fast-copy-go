package main

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const windowTitle = "Fast Copy"

// On Linux frameless windows use GTK client-side decorations. Themes such as
// Breeze round only the top corners of a CSD window, so round all four corners
// to match and keep them square while maximized, tiled, or full screen.
const linuxWindowCSS = `
window.csd { border-radius: 8px; }
window.csd.maximized, window.csd.fullscreen, window.csd.tiled { border-radius: 0; }
`

type windowActions struct {
	minimize, toggleMaximize, close func()
	isMaximized                     func() bool
}

func newMainWindow(a *app) *mygo.Window {
	opts := mygo.WindowOptions{
		Title: windowTitle, Width: 760, Height: 800, MinWidth: 680, MinHeight: minimumWindowHeight,
	}
	switch runtime.GOOS {
	case "linux":
		// Frameless avoids a second server-side title bar on Wayland.
		opts.Frameless = true
	case "darwin":
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TrafficLightPosition = &mygo.Point{X: 16, Y: 16}
	default:
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.HideWindowButtons = true
	}
	opts.Content = ui.View(func() {
		var actions *windowActions
		if runtime.GOOS != "darwin" {
			actions = &windowActions{
				minimize:       func() { a.win.Minimize() },
				toggleMaximize: func() { a.win.ToggleMaximize() },
				close:          func() { a.win.Close() },
				isMaximized:    func() bool { return a.maximized.Get() },
			}
		}
		a.windowView(actions)
	})
	return mygo.NewWindow(opts)
}

// windowView draws the app's header; a nil actions value leaves window controls
// to macOS.
func (a *app) windowView(actions *windowActions) {
	c := ui.Current()
	// The theme follows the app's preference and the desktop's appearance,
	// contrast and text size.
	ui.Effect(func() {
		prefs := c.Preferences()
		light := appTheme(lightPalette(), prefs)
		dark := appTheme(darkPalette(), prefs)
		switch a.themeMode.Get() {
		case "light":
			c.SetTheme(light)
		case "dark":
			c.SetTheme(dark)
		default:
			c.SetThemes(light, dark)
		}
	})
	headerHeight := func() s.Length {
		return s.Px(max(48, c.Theme().Rem(3), c.TitleBar().Get().Height))
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(s.Palette.Background), s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(headerHeight), s.NoShrink(true),
			s.Padding(4, 12), s.Gap(4), s.Align(s.Center),
		).DragWindow().Children(func() {
			ui.Row().PassThrough(true).Style(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text(windowTitle).PassThrough(true).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			})
			if actions == nil {
				return
			}
			ui.Spacer()
			iconButton(iconMinus, a.trV("最小化"), false, actions.minimize)
			ui.Show(func() bool { return !actions.isMaximized() }, func() {
				iconButton(iconSquare, a.trV("最大化"), false, actions.toggleMaximize)
			}, func() {
				iconButton(iconCopy, a.trV("还原窗口"), false, actions.toggleMaximize)
			})
			iconButton(iconX, a.trV("关闭窗口"), false, actions.close)
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() { a.view() })
	})
}
