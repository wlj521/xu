package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const statusToastID = "xu.app.status"

func (a *App) syncStatusToast(c *ui.Context) {
	if a.status != a.lastStatusShown {
		previous := a.lastStatusShown
		a.lastStatusShown = a.status
		switch {
		case a.status == "":
			if previous != "" {
				c.CloseToast(statusToastID)
			}
		default:
			c.AddToast(ui.Toast{
				ID:      statusToastID,
				Title:   a.status,
				Type:    statusToastType(a.status),
				Timeout: 2 * time.Second,
			})
		}
	}
	a.syncErrorToast(c, "xu.app.fileerr", &a.lastFileErrShown, a.fileErr)
	remoteErr := ""
	if ts := a.activeTerminal(); ts != nil {
		if b := a.browsers[ts.ID]; b != nil {
			remoteErr = b.remoteErr
		}
	}
	a.syncErrorToast(c, "xu.app.remoteerr", &a.lastRemoteErrShown, remoteErr)
}

// syncErrorToast mirrors a persistent inline error field into the same
// top-center toast channel as status, so prompts have exactly one home.
// The field itself is untouched: callers and tests keep reading it.
func (a *App) syncErrorToast(c *ui.Context, id string, last *string, msg string) {
	if msg == *last {
		return
	}
	previous := *last
	*last = msg
	switch {
	case msg == "":
		if previous != "" {
			c.CloseToast(id)
		}
	case msg == a.status || msg == a.lastStatusShown:
		// The status toast already shows this exact text.
	default:
		c.AddToast(ui.Toast{ID: id, Title: msg, Type: "error", Timeout: 2 * time.Second})
	}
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

func (a *App) toastViewport(c *ui.Context) {
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		// Top-right, below the title bar (32) and tab strip (36); drop
		// below either 30px banner under the tab strip so the toast never
		// covers a banner button.
		top := float32(78)
		if a.syncInputEnabled {
			top += 30
		}
		if ts := a.activeTerminal(); ts != nil {
			if _, ok := a.latestActiveMonitorAlertForTerm(ts.ID); ok {
				top += 30
			}
		}
		viewport.Padding(top, 16, 12, 16).Justify(ui.Start).AlignItems(ui.End).Gap(8)
		for _, item := range toasts {
			tone := colCyan
			ico := iconActivity
			switch item.Type {
			case "error":
				tone = colRed
				ico = iconAlert
			case "success":
				tone = colGreen
				ico = iconCheck
			case "warning":
				tone = colAmber
				ico = iconAlert
			}

			toast := ui.ToastBase(c, item)
			toast.Root.Row().PassThrough().AlignItems(ui.Center).Gap(8).MaxWidth(440).
				Padding(7, 12).Radius(10).Background(colPanel2).Border(1, colLine2).
				Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.35)).Children(func() {
				ui.Box(c).Size(20, 20).Radius(6).Background(tone.Alpha(0.14)).
					Border(1, tone.Alpha(0.3)).Center().Children(func() {
					iconEl(c, ico, 11.5, tone)
				})
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, item.Title).FontSize(11).FontWeight(600).
						TextColor(colText).LineHeight(1.35)
					if item.Description != "" {
						ui.Text(c, item.Description).FontSize(9.5).TextColor(colMuted).
							LineHeight(1.4)
					}
				})
				if item.Action != "" {
					action := toast.ActionButton().Padding(5, 9).Radius(6).
						Background(colPanel).Border(1, colLine).TextColor(colCyan)
					action.Children(func() {
						ui.Text(c, item.Action).FontSize(9.5).FontWeight(650)
					})
				}
			})
		}
	})
}
