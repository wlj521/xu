package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const statusToastID = "xu.app.status"

// syncStatusToast keeps the one current status in one toast. Updating the same
// ID replaces an earlier progress message, so a completed action cannot leave
// "正在删除…" stacked above "已删除".
func (a *App) syncStatusToast(c *ui.Context) {
	if a.status == a.lastStatusShown {
		return
	}
	previous := a.lastStatusShown
	a.lastStatusShown = a.status
	if a.status == "" {
		if previous != "" {
			c.CloseToast(statusToastID)
		}
		return
	}

	timeout := 4 * time.Second
	if statusIsOngoing(a.status) {
		// Give progress longer than a result, but never let a stale progress
		// message become permanent if its completion callback is lost.
		timeout = 8 * time.Second
	}
	c.AddToast(ui.Toast{
		ID:      statusToastID,
		Title:   a.status,
		Type:    statusToastType(a.status),
		Timeout: timeout,
	})
}

func statusIsOngoing(status string) bool {
	return strings.HasPrefix(status, "正在") ||
		strings.Contains(status, "请稍候") ||
		strings.HasSuffix(status, "…")
}

func statusToastType(status string) string {
	switch {
	case strings.Contains(status, "失败"),
		strings.Contains(status, "错误"),
		strings.Contains(status, "异常"),
		strings.Contains(status, "无法"):
		return "error"
	case strings.HasPrefix(status, "已"),
		strings.Contains(status, "完成"):
		return "success"
	default:
		return "info"
	}
}

// toastViewport keeps transient feedback in the bottom-right corner, away
// from menus and the file list, and gives it the app's panel styling instead
// of the framework's centered inverse toast.
func (a *App) toastViewport(c *ui.Context) {
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(12, 16, 16, 16).AlignItems(ui.End).Gap(8)
		for _, item := range toasts {
			tone := colCyan
			switch item.Type {
			case "error":
				tone = colRed
			case "success":
				tone = colGreen
			case "warning":
				tone = colAmber
			}

			toast := ui.ToastBase(c, item)
			toast.Root.Row().AlignItems(ui.Center).Gap(10).MaxWidth(420).
				Padding(10, 12).Radius(8).Background(colPanel2).Border(1, colLine).
				Shadow(0, 8, 22, 0, ui.RGBA(0, 0, 0, 0.22)).Children(func() {
				ui.Box(c).Width(4).Height(18).Radius(2).Background(tone)
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, item.Title).FontSize(10.5).FontWeight(600).
						TextColor(colText).LineHeight(1.35)
					if item.Description != "" {
						ui.Text(c, item.Description).FontSize(9.5).TextColor(colMuted).
							LineHeight(1.4)
					}
				})
				if item.Action != "" {
					action := toast.ActionButton().Padding(5, 8).Radius(5).
						Background(colPanel).TextColor(colCyan)
					action.Children(func() {
						ui.Text(c, item.Action).FontSize(9.5).FontWeight(650)
					})
				}
			})
		}
	})
}
