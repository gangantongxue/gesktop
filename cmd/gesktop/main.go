package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"

	"gesktop/internal/desktop"
	"gesktop/internal/taskbar"
	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
)

const guardFlag = "--taskbar-guard"

func main() {
	if len(os.Args) > 1 && os.Args[1] == guardFlag {
		if err := taskbar.RunGuard(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	runApp()
}

func runApp() {
	var (
		controller *taskbar.Controller
		quitting   atomic.Bool
	)

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting.Store(true) })
	mygo.App.OnQuitCanceled(func() { quitting.Store(false) })
	mygo.App.OnQuit(func() {
		if controller == nil {
			return
		}
		if err := controller.Restore(); err != nil {
			slog.Error("restore taskbar on quit", "err", err)
		}
	})

	mygo.App.WhenReady(func() {
		dataDir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			slog.Error("resolve user data directory", "err", err)
			mygo.App.Quit()
			return
		}

		stateFile := filepath.Join(dataDir, "taskbar-guard.json")
		guard, err := taskbar.StartController(stateFile, func(err error) {
			slog.Error("taskbar guard lost", "err", err)
			if !quitting.Load() {
				mygo.App.Quit()
			}
		})
		if err != nil {
			slog.Error("start taskbar guard", "err", err)
			mygo.App.Quit()
			return
		}
		controller = guard

		if err := mygo.GlobalShortcut.Register("Ctrl+Alt+Shift+Q", func() { mygo.App.Quit() }); err != nil {
			slog.Warn("register quit shortcut", "err", err)
		}

		desktop.NewWindow(desktopui.Root)
	})

	if err := mygo.App.Run(); err != nil {
		slog.Error("run gesktop", "err", err)
	}
	if controller != nil {
		if err := controller.Restore(); err != nil {
			slog.Error("restore taskbar after run", "err", err)
		}
	}
}
