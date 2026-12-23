package main

import (
	"errors"
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// clipboardFiles reads local files offered by the clipboard for a file paste.
// handled reports whether the paste was consumed as files; otherwise the editor
// keeps its usual text editing.
func clipboardFiles(clip ui.Clipboard, text string) (paths []string, handled bool, err error) {
	data := clip.Data(transfer.FileList, transfer.URIList)
	// Plain text comes back for any requested format, so require a file format.
	hasFiles := false
	for _, format := range data.Formats() {
		if format == transfer.FileList || format == transfer.URIList {
			hasFiles = true
			break
		}
	}
	if !hasFiles || len(data.Items()) == 0 {
		return nil, false, nil
	}
	paths, err = data.Files()
	if err != nil {
		return nil, true, errors.New("无法读取剪贴板中的文件")
	}
	// FileList and URIList can contain unsupported remote URLs alongside local
	// ones. Never silently accept only part of a copied selection.
	raw, rawErr := data.Read(transfer.FileList)
	if rawErr != nil {
		raw, rawErr = data.Read(transfer.URIList)
	}
	count := 0
	if rawErr == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				count++
			}
		}
	}
	if len(paths) == 0 && text != "" {
		// A browser URL or other plain text should still paste normally.
		return nil, false, nil
	}
	if rawErr != nil || len(paths) == 0 || len(paths) != count {
		return nil, true, errors.New("剪贴板包含无法识别的本地文件路径")
	}
	return paths, true, nil
}
