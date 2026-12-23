package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func setCopiedFiles(t *testing.T, tt *ui.Tester, paths ...string) {
	t.Helper()
	data, err := transfer.FileData(paths...)
	if err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(data)
}

func TestPasteFilesIntoSources(t *testing.T) {
	a := &app{}
	a.sources.Set("/existing")
	tt := ui.NewTester(themedView(a, false), 760, 752)
	if err := tt.Click("来源路径"); err != nil {
		t.Fatal(err)
	}
	setCopiedFiles(t, tt, "/first folder", "/第二个/file #1")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if want := "/existing\n/first folder\n/第二个/file #1"; a.sources.Get() != want {
		t.Fatalf("sources %q; want %q", a.sources.Get(), want)
	}
	// A second paste and subsequent redraw must not duplicate or erase paths.
	setCopiedFiles(t, tt, "/last")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if want := "/existing\n/first folder\n/第二个/file #1\n/last"; a.sources.Get() != want {
		t.Fatalf("sources %q; want %q", a.sources.Get(), want)
	}
}

func TestPasteFileTargetValidationAndStaleResult(t *testing.T) {
	var callbacks []func(error)
	a := &app{}
	a.destination.Set("/previous")
	a.checkDroppedDirectory = func(_ string, done func(error)) { callbacks = append(callbacks, done) }
	tt := ui.NewTester(themedView(a, false), 760, 752)
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	setCopiedFiles(t, tt, "/first folder")
	tt.Key(ui.Cmd, ui.KeyV)
	if !a.targetDropPending.Get() || a.destination.Get() != "/previous" || len(callbacks) != 1 {
		t.Fatalf("validation did not start: pending=%v destination=%q callbacks=%d", a.targetDropPending.Get(), a.destination.Get(), len(callbacks))
	}
	setCopiedFiles(t, tt, "/second")
	tt.Key(ui.Cmd, ui.KeyV)
	if len(callbacks) != 2 {
		t.Fatalf("second validation not started: %d", len(callbacks))
	}
	callbacks[0](nil)
	if a.destination.Get() != "/previous" || !a.targetDropPending.Get() {
		t.Fatal("stale paste changed target")
	}
	callbacks[1](nil)
	tt.Frame()
	if a.destination.Get() != "/second" || a.targetDropPending.Get() {
		t.Fatalf("paste target: %q", a.destination.Get())
	}
	setCopiedFiles(t, tt, "/a", "/b")
	tt.Key(ui.Cmd, ui.KeyV)
	if a.destination.Get() != "/second" || !strings.Contains(a.status.Get(), "一个目标文件夹") {
		t.Fatalf("multiple target paths: %q %q", a.destination.Get(), a.status.Get())
	}
	setCopiedFiles(t, tt, "/file")
	tt.Key(ui.Cmd, ui.KeyV)
	callbacks[2](errors.New("请选择文件夹"))
	if a.destination.Get() != "/second" || !strings.Contains(a.status.Get(), "请选择文件夹") {
		t.Fatalf("invalid target: %q %q", a.destination.Get(), a.status.Get())
	}
}

func TestPastePlainTextRetainsNormalEditing(t *testing.T) {
	a := &app{}
	a.sources.Set("/old")
	a.destination.Set("/previous")
	tt := ui.NewTester(themedView(a, false), 760, 752)
	if err := tt.Click("来源路径"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.SetClipboard("plain source")
	tt.Key(ui.Cmd, ui.KeyV)
	if a.sources.Get() != "plain source" {
		t.Fatalf("text source paste: %q", a.sources.Get())
	}
	if err := tt.Click("目标文件夹路径"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.SetClipboard("/manual")
	tt.Key(ui.Cmd, ui.KeyV)
	if a.destination.Get() != "/manual" {
		t.Fatalf("text target paste: %q", a.destination.Get())
	}
}

func TestPasteRejectsPartialAndInvalidPaths(t *testing.T) {
	a := &app{}
	a.sources.Set("/old")
	tt := ui.NewTester(themedView(a, false), 760, 752)
	if err := tt.Click("来源路径"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.URIList, []byte("file:///valid\r\nsmb://server/remote\r\n")))))
	tt.Key(ui.Cmd, ui.KeyV)
	if a.sources.Get() != "/old" || !strings.Contains(a.status.Get(), "无法识别") {
		t.Fatalf("partial paste: %q %q", a.sources.Get(), a.status.Get())
	}
	setCopiedFiles(t, tt, filepath.Join("/", "line\nbreak"))
	tt.Key(ui.Cmd, ui.KeyV)
	if a.sources.Get() != "/old" || !strings.Contains(a.status.Get(), "换行符") {
		t.Fatalf("newline paste: %q %q", a.sources.Get(), a.status.Get())
	}
}

func TestPasteFileIgnoredDuringTask(t *testing.T) {
	a := &app{}
	a.running.Set(true)
	a.sources.Set("/source")
	a.destination.Set("/target")
	a.cancel = func() {}
	tt := ui.NewTester(themedView(a, false), 760, 752)
	setCopiedFiles(t, tt, "/other")
	for _, label := range []string{"来源路径", "目标文件夹路径"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyV)
	}
	if a.sources.Get() != "/source" || a.destination.Get() != "/target" {
		t.Fatalf("running paste changed inputs: %q %q", a.sources.Get(), a.destination.Get())
	}
}
