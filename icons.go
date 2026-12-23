package main

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// Small stroke icons in the style of the app's 24-unit icon grid. Each parses
// once, on first use.

func strokeIcon(data string) func() *ui.SVG {
	var once sync.Once
	var svg *ui.SVG
	return func() *ui.SVG {
		once.Do(func() { svg = ui.MustParseSVG([]byte(data)) })
		return svg
	}
}

func strokeSVG(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`
}

var (
	iconCopy = strokeIcon(strokeSVG(
		`<rect width="14" height="14" x="8" y="8" rx="2" ry="2" />` +
			`<path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />`))
	iconFiles = strokeIcon(strokeSVG(
		`<path d="M15 2h-4a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V8" />` +
			`<path d="M16.706 2.706A2.4 2.4 0 0 0 15 2v5a1 1 0 0 0 1 1h5a2.4 2.4 0 0 0-.706-1.706z" />` +
			`<path d="M5 7a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h8a2 2 0 0 0 1.732-1" />`))
	iconFolderOpen = strokeIcon(strokeSVG(
		`<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2" />`))
	iconMinus       = strokeIcon(strokeSVG(`<path d="M5 12h14" />`))
	iconSquare      = strokeIcon(strokeSVG(`<rect width="18" height="18" x="3" y="3" rx="2" />`))
	iconX           = strokeIcon(strokeSVG(`<path d="M18 6 6 18" /><path d="m6 6 12 12" />`))
	iconChevronDown = strokeIcon(strokeSVG(`<path d="m6 9 6 6 6-6" />`))
)
