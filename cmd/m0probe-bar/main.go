package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type app struct {
	win  *mygo.Window
	fly  *mygo.Window
	note string
	logf *os.File
}

func (a *app) log(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	slog.Info(msg)
	if a.logf != nil {
		fmt.Fprintf(a.logf, "%s %s\n", time.Now().Format(time.RFC3339Nano), msg)
		_ = a.logf.Sync()
	}
}

func (a *app) barView(c *ui.Context) {
	t := c.Theme()
	c.Root().Background(t.Surface)
	ui.Row(c).Fill().Height(32).Padding(0, 8).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "M0-7 probe").Bold()
		b := ui.Button(c.Key("open"), "Open Flyout")
		if b.Clicked() {
			a.log("bar button clicked bounds=%+v", b.Bounds())
			a.toggleFlyout(b.Bounds())
		}
		b2 := ui.Button(c.Key("close"), "Close App")
		if b2.Clicked() {
			a.log("close button clicked")
			mygo.App.Quit()
		}
		ui.Text(c, "Click bar should NOT steal foreground focus from another app.").FontSize(12).TextColor(t.TextMuted)
	})
}

func (a *app) toggleFlyout(anchor ui.Rect) {
	if a.fly != nil {
		a.log("closing existing flyout")
		a.fly.Close()
		return
	}
	r := mygo.Rectangle{X: int(anchor.X), Y: int(anchor.Y), Width: int(anchor.W), Height: int(anchor.H)}
	a.log("creating flyout anchor=%+v", r)
	a.fly = mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:    a.win,
		Anchor:    r,
		Placement: mygo.PlacementBottomStart,
		Gap:       4,
		Width:     320,
		Height:    180,
		Focusable: true,
		Shadow:    true,
		Content:   ui.View(a.flyoutView),
	})
	a.fly.OnClosed(func() {
		a.log("flyout closed")
		a.fly = nil
		a.win.Invalidate()
	})
	a.win.Invalidate()
}

func (a *app) flyoutView(c *ui.Context) {
	t := c.Theme()
	c.Root().Background(ui.Transparent)
	ui.Column(c).Fill().Background(t.Surface).Padding(12).Gap(8).Children(func() {
		ui.Text(c, "Focusable Flyout").Bold()
		ui.Text(c, "Test: keyboard, Esc, click outside, IME/input.").FontSize(12).TextColor(t.TextMuted)
		ui.TextInput(c.Key("note"), &a.note).Placeholder("Type here (IME test)").AutoFocus()
		if c.Shortcut(0, ui.KeyEscape) {
			a.log("esc shortcut observed in flyout view")
		}
		if c.Shortcut(0, ui.KeyEnter) {
			a.log("enter shortcut observed, note=%q", a.note)
			if a.fly != nil {
				a.fly.Close()
			}
		}
		b := ui.Button(c.Key("log"), "Log Note")
		if b.Clicked() {
			a.log("flyout log button clicked note=%q", a.note)
		}
	})
}

func main() {
	logPath := filepath.Join(os.TempDir(), "gesktop-m0probe-bar.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		slog.Error("open log", "err", err)
	}
	a := &app{logf: f}
	if f != nil {
		defer f.Close()
	}
	a.log("=== m0probe-bar start pid=%d log=%s ===", os.Getpid(), logPath)
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Gesktop M0 Probe Bar",
			Frameless:       true,
			Width:           1200,
			Height:          32,
			X:               100,
			Y:               100,
			Panel:           true,
			DisableFocus:    true,
			SkipTaskbar:     true,
			AlwaysOnTop:     true,
			DisableResize:   true,
			DisableMove:     true,
			DisableMinimize: true,
			DisableMaximize: true,
			BackgroundColor: "#f5f5f5",
			Content:         ui.View(a.barView),
		})
		a.log("window created")
	})
	if err := mygo.App.Run(); err != nil {
		slog.Error("run", "err", err)
	}
	a.log("=== m0probe-bar exit ===")
}
