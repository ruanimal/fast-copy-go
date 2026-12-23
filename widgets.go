package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// trV returns a binding that says key in the current language.
func (a *app) trV(key string) func() string {
	return func() string { return a.tr(key) }
}

type buttonVariant int

const (
	buttonSecondary buttonVariant = iota
	buttonPrimary
	buttonOutline
	buttonGhost
	buttonLink
)

// button makes a native button in one of the app's accents.
func button[V ui.StringValue](label V, variant buttonVariant, onClick func()) ui.Element {
	switch variant {
	case buttonPrimary:
		return ui.PrimaryButton(label).OnClick(onClick)
	case buttonLink:
		return ui.Link(label, "").OnClick(onClick).Style(s.FontSize(12))
	case buttonOutline:
		return ui.Button(label).OnClick(onClick).Style(
			s.Background(s.Transparent),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		)
	case buttonGhost:
		return ui.Button(label).OnClick(onClick).Style(
			s.Padding(0, 8),
			s.Background(s.Transparent),
			s.BorderWidth(1),
			s.BorderColor(s.Transparent),
		)
	default:
		return ui.Button(label).OnClick(onClick)
	}
}

// iconButton makes an icon-only button with an accessible label and tooltip.
func iconButton[V ui.StringValue](icon func() *ui.SVG, label V, compact bool, onClick func()) ui.Element {
	size, glyph := float32(32), float32(18)
	if compact {
		size, glyph = 20, 13
	}
	b := ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(
		s.Width(size), s.Height(size), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	b.Children(func() {
		ui.Icon(icon()).Style(s.Width(glyph), s.Height(glyph))
	})
	return b
}

// checkbox makes a check box with a label that follows the language in place.
// It looks like MyGo's native check box, which takes its label once.
func checkbox[L ui.StringValue, D ui.BoolValue](checked *ui.Signal[bool], label L, disabled D) ui.Element {
	row := ui.CheckboxBase(checked).Label(label).Disabled(disabled).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Cursor(s.CursorDefault), s.NoShrink(true),
	)
	row.Group().FocusRing(false)
	row.Children(func() {
		box := ui.Box().Style(
			s.Width(16), s.Height(16), s.Radius(4),
			s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
			s.Background(s.Palette.Background), s.NoShrink(true),
			s.GroupHover(s.BorderColor(s.Palette.Accent)),
		).Style(s.Dynamic(func() s.Attr {
			if checked.Get() {
				return s.Of(
					s.Background(s.Palette.Accent), s.BorderColor(s.Transparent),
					s.GroupHover(s.BorderColor(s.Transparent)),
				)
			}
			return s.Attr{}
		}))
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if checked.Peek() {
				var path ui.Path
				path.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.52).
					LineTo(r.X+r.W*0.42, r.Y+r.H*0.71).
					LineTo(r.X+r.W*0.78, r.Y+r.H*0.31)
				p.StrokePath(&path, 2, p.Theme().AccentText)
			}
			if row.FocusVisible() {
				p.FocusRing(r, 4)
			}
		})
		ui.Effect(func() {
			_ = checked.Get()
			_ = row.FocusVisible()
			box.Repaint()
		})
		ui.Text(label)
	})
	return row
}
