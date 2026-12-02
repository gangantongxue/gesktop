// notifyprobe 是通知监听的命令行探针：拉取、监听、删除、清空、跳转与
// 系统弹窗压制，用于可行性实测与调试。
//
// 首次运行 -fetch/-watch/-remove/-clear 会弹出系统“允许读取通知”授权框。
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"gesktop/internal/notify"
	"gesktop/internal/system"

	"github.com/egoist/mygo/ui"
)

func main() {
	// 探针以 Debug 级别输出（含图标提取失败原因），便于定位。
	slog.SetLogLoggerLevel(slog.LevelDebug)

	fetch := flag.Bool("fetch", false, "打印当前全部通知后退出")
	watch := flag.Bool("watch", false, "持续监听通知变化并打印")
	remove := flag.Uint("remove", 0, "按 ID 删除单条通知")
	clearAll := flag.Bool("clear", false, "清空全部通知")
	launch := flag.String("launch", "", "按 AUMID 启动应用（跳转可行性验证）")
	dumpIcon := flag.Uint("dumpicon", 0, "把指定 ID 通知的应用图标写到 -out 并报告解码结果")
	out := flag.String("out", "icon-dump.png", "图标输出文件（配合 -dumpicon）")
	suppress := flag.Bool("suppress", false, "关闭系统 toast 弹窗（原值备份到 -bak）")
	restore := flag.Bool("restore", false, "按备份恢复系统 toast 弹窗")
	bak := flag.String("bak", "toast-suppress.bak", "ToastEnabled 原值备份文件")
	flag.Parse()

	switch {
	case *dumpIcon > 0:
		ensureStarted()
		waitReady()
		for _, it := range notify.Default.Snapshot() {
			if it.ID != uint32(*dumpIcon) {
				continue
			}
			if err := os.WriteFile(*out, it.IconPNG, 0o644); err != nil {
				must(err)
			}
			src, decErr := ui.DecodeImage(it.IconPNG)
			w, h := ui.ImageSize(src)
			fmt.Printf("id=%d app=%q icon=%dB wrote=%s decode=%v natural=%.0fx%.0f\n",
				it.ID, it.App, len(it.IconPNG), *out, decErr, w, h)
			return
		}
		must(fmt.Errorf("未找到通知 id=%d", *dumpIcon))
		return
	case *launch != "":
		must(system.LaunchApp(*launch))
		fmt.Println("已请求启动:", *launch)
		return
	case *suppress:
		changed, err := system.SuppressNotificationBanners(*bak)
		must(err)
		if changed {
			fmt.Println("已关闭新增来源的右下角横幅（通知服务已重启）")
		} else {
			fmt.Println("所有来源均已是横幅关闭状态")
		}
		return
	case *restore:
		must(system.RestoreNotificationBanners(*bak))
		fmt.Println("已按备份恢复横幅设置")
		return
	}

	if *remove > 0 || *clearAll {
		ensureStarted()
		waitReady()
		if *remove > 0 {
			notify.Default.Remove(uint32(*remove))
			fmt.Println("已请求删除 id =", *remove)
		}
		if *clearAll {
			notify.Default.Clear()
			fmt.Println("已请求清空")
		}
		// 等系统侧删除的异步调用落地后再展示结果。
		time.Sleep(time.Second)
		printItems(notify.Default.Snapshot())
		return
	}

	if *fetch || *watch {
		ensureStarted()
		waitReady()
		if *watch {
			// 轮询式监听每次刷新都会发布，只在快照真正变化时打印。
			var last string
			printIfChanged := func() {
				items := notify.Default.Snapshot()
				sig := snapshotSignature(items)
				if sig == last {
					return
				}
				last = sig
				printItems(items)
			}
			printIfChanged()
			notify.Default.Subscribe(printIfChanged)
			select {} // 持续监听，Ctrl+C 退出
		}
		printItems(notify.Default.Snapshot())
		return
	}
	flag.Usage()
}

func ensureStarted() { notify.Default.Start() }

// waitReady 等待授权与首次拉取完成（授权框需要人工点击，最长等 3 分钟）。
func waitReady() {
	deadline := time.Now().Add(3 * time.Minute)
	for notify.Default.Status() == notify.StatusUnknown && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
}

func printItems(items []notify.Item) {
	fmt.Printf("--- status=%d count=%d\n", notify.Default.Status(), len(items))
	for _, it := range items {
		fmt.Printf("id=%d app=%q appID=%q title=%q body=%q icon=%dB time=%s\n",
			it.ID, it.App, it.AppID, it.Title, it.Body, len(it.IconPNG),
			it.Time.Format("15:04:05"))
	}
}

// snapshotSignature 概括快照内容，用于只在变化时打印。
func snapshotSignature(items []notify.Item) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d", len(items))
	for _, it := range items {
		fmt.Fprintf(&b, "|%d:%s:%s:%s:%s:%d",
			it.ID, it.App, it.AppID, it.Title, it.Body, len(it.IconPNG))
	}
	return b.String()
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
