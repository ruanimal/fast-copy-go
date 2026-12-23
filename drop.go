package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

const checkingTargetStatus = "正在检查目标文件夹…"

// appendSources preserves each path exactly, with one source per line.
func (a *app) appendSources(paths []string) {
	if a.running.Get() || len(paths) == 0 {
		return
	}
	for _, path := range paths {
		if path == "" || strings.Contains(path, "\n") {
			a.status.Set("无法添加空路径或包含换行符的路径")
			return
		}
	}
	current := a.sources.Get()
	if current != "" && !strings.HasSuffix(current, "\n") {
		current += "\n"
	}
	current += strings.Join(paths, "\n")
	a.sources.Set(current)
}

func (a *app) cancelTargetDrop() {
	a.targetDropID++
	if a.targetDropPending.Get() && a.status.Peek() == checkingTargetStatus {
		a.status.Set("")
	}
	a.targetDropPending.Set(false)
}

func checkDirectory(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("请选择文件夹")
	}
	return nil
}

// startTargetDrop validates off the UI thread, so a disconnected volume cannot
// freeze the window. A newer choice or task invalidates the previous result.
func (a *app) startTargetDrop(paths []string) {
	if a.running.Get() || len(paths) == 0 {
		return
	}
	a.cancelTargetDrop()
	if len(paths) != 1 {
		a.status.Set("失败：请选择一个目标文件夹")
		return
	}
	path := paths[0]
	if path == "" || strings.Contains(path, "\n") {
		a.status.Set("失败：目标路径为空或包含换行符")
		return
	}
	a.targetDropPending.Set(true)
	a.status.Set(checkingTargetStatus)
	id := a.targetDropID
	finish := func(err error) {
		if id != a.targetDropID || !a.targetDropPending.Get() || a.running.Get() {
			return
		}
		a.targetDropPending.Set(false)
		if err != nil {
			a.status.Set(fmt.Sprintf("失败：无法使用目标文件夹：%v", err))
			return
		}
		a.destination.Set(path)
		a.status.Set("目标文件夹已设置")
	}
	if a.checkDroppedDirectory != nil {
		a.checkDroppedDirectory(path, finish)
		return
	}
	go func() {
		err := checkDirectory(path)
		mygo.RunOnMain(func() { finish(err) })
	}()
}
