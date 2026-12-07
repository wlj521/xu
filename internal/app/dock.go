package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

type dockTab int

const (
	dockFiles dockTab = iota
	dockTransfers
	dockTunnels
	dockCommands
)

func (a *App) dockShell(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Height(tabStripHeight).Shrink(0).Background(colPanelTop).
		BorderWidth(1, 0, 0, 0).BorderColor(colLine2).Children(func() {
		a.dockHead(c, t)
	})
}

// dockShellExpanded is the dock inside the draggable split above it: it fills
// the room the split gives it instead of a fixed height.
func (a *App) dockShellExpanded(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillHeight().Background(colPanelTop).
		BorderWidth(1, 0, 0, 0).BorderColor(colLine2).Children(func() {
		a.dockHead(c, t)
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			a.dockPanel(c, t)
		})
	})
}

func (a *App) dockHead(c *ui.Context, t *ui.Theme) {
	ts := a.activeTerminal()
	tunnelCount := 0
	if ts != nil {
		tunnelCount = len(a.forwards[ts.ID])
	}

	ui.Row(c).Height(tabStripHeight).Shrink(0).Padding(0, 9).Gap(4).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		tabs := []struct {
			tab   dockTab
			label string
			icon  *ui.SVG
			count int
		}{
			{dockFiles, "文件", iconFolder, -1},
			{dockTunnels, "隧道", iconLink, tunnelCount},
			{dockCommands, "命令", iconCommand, -1},
		}
		for _, item := range tabs {
			item := item
			active := dockTab(a.bottomFileTab) == item.tab
			b := ui.ButtonBase(c.Key(fmt.Sprintf("dock-tab-%d", item.tab))).
				Height(tabPillHeight).Padding(0, 11).Radius(tabPillRadius).Gap(6).AlignItems(ui.Center)
			b = styleTabPill(b, active)
			b.Children(func() {
				iconEl(c, item.icon, 13, condColor(active, colCyan, colMuted))
				ui.Text(c, item.label).FontSize(10.8).FontWeight(condWeight(active, 600, 500)).
					TextColor(condColor(active, colText, colText2)).NoWrap()
				if item.count > 0 {
					countBG := colAccentSoft
					if active {
						countBG = colCyan.Alpha(0.16)
					}
					ui.Box(c).Height(14).Padding(0, 4).Radius(7).
						Background(countBG).Center().Children(func() {
						ui.Text(c, fmt.Sprintf("%d", item.count)).FontSize(8).
							Font("Cascadia Code").TextColor(colCyan).NoWrap()
					})
				}
			})
			if b.Clicked() {
				a.setDockTab(item.tab)
			}
		}

		ui.Text(c, "").Grow(1)

		if ts != nil {
			statusDot(c, condColor(!ts.exited, colGreen, colRed), 5)
			label := ts.Title
			if p := a.profileForTerm(ts); p != nil && p.Name != "" {
				label = p.Name
			}
			if ts.local {
				label = "本地终端"
			}
			ui.Text(c, shortLabel(label, 20)).FontSize(8.5).Font("Cascadia Code").
				TextColor(colMuted).NoWrap()
			if b := a.browsers[ts.ID]; b != nil {
				path := b.remoteDir
				if ts.local {
					path = b.localDir
				}
				if path != "" {
					ui.Text(c, shortLabel(path, 24)).FontSize(8.5).Font("Cascadia Code").
						TextColor(colMuted2).NoWrap()
				}
			}
		}

		chevron := iconChevron
		tip := "收起底部面板（Ctrl J）"
		if !a.bottomFiles {
			chevron = iconChevronUp
			tip = "展开底部面板（Ctrl J）"
		}
		collapse := ui.ButtonBase(c.Key("dock-toggle")).Size(22, 22).Radius(5).Center().
			Tooltip(tip).Label(tip)
		if collapse.Hovered() {
			collapse.Background(colPanel2)
		}
		collapse.Children(func() {
			iconEl(c, chevron, 11.5, colMuted)
		})
		if collapse.Clicked() {
			a.toggleDock()
		}
	})
}

func (a *App) dockPanel(c *ui.Context, t *ui.Theme) {
	switch dockTab(a.bottomFileTab) {
	case dockTunnels:
		a.dockTunnelsPanel(c, t)
	case dockCommands:
		a.dockCommandsPanel(c, t)
	default:
		a.dockFilesPanel(c, t)
	}
}

func (a *App) dockFilesPanel(c *ui.Context, t *ui.Theme) {
	ts := a.activeTerminal()
	if ts == nil {
		a.dockNotice(c, "未连接", "打开一个会话后可以浏览远端文件")
		return
	}
	var b *fileBrowser
	if ts.local {
		b = a.ensureLocalBrowser(ts)
	} else {
		var err error
		b, err = a.ensureFileBrowser(ts)
		if err != nil {
			a.dockNotice(c, "打开 SFTP 失败", err.Error())
			return
		}
	}

	ui.Column(c).Grow(1).FillHeight().Padding(0, 0, 6, 0).Gap(4).Children(func() {
		if a.fileErr != "" {
			ui.Text(c, shortLabel(a.fileErr, 120)).FontSize(9).TextColor(colRed).NoWrap()
		}
		if ts.local {
			a.localPane(c, b, t)
			return
		}
		// SSH sessions show the remote browser: a full-width breadcrumb
		// above the directory tree and file table.
		a.bottomFilesPane(c, t, b)
	})
}

func (a *App) dockNotice(c *ui.Context, title, sub string) {
	ui.Column(c).Grow(1).Fill().Center().Gap(6).Padding(20).Children(func() {
		iconEl(c, iconFolder, 24, colMuted2)
		ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(colMuted)
		ui.Text(c, sub).FontSize(9.5).TextColor(colMuted2).TextAlign(ui.Center)
	})
}

func (a *App) ensureDockBrowser() {
	ts := a.activeTerminal()
	if ts == nil {
		return
	}
	if ts.local {
		a.ensureLocalBrowser(ts)
		return
	}
	if _, err := a.ensureFileBrowser(ts); err != nil {
		a.fileErr = "打开 SFTP 失败: " + err.Error()
	}
}

func (a *App) setDockTab(tab dockTab) {
	if ts := a.activeTerminal(); ts != nil && ts.local {
		a.status = "本地终端不显示底部面板"
		return
	}
	if tab == dockTransfers {
		a.openTransferPopup()
		return
	}
	if a.bottomFileTab < 0 || a.bottomFileTab > int(dockCommands) {
		a.bottomFileTab = int(dockFiles)
	}
	a.bottomFileTab = int(tab)
	a.bottomFiles = true
	a.formOpen = false
	a.pickerOpen = false
	a.settingsOpen = false
	a.fileErr = ""

	switch tab {
	case dockFiles:
		a.ensureDockBrowser()
	case dockTunnels:
		a.reloadDockForwards()
	case dockCommands:
		a.prepareBatchChoices()
	}
}

func (a *App) toggleDock() {
	ts := a.activeTerminal()
	if ts == nil {
		a.status = "请先打开一个终端"
		return
	}
	if ts.local {
		a.status = "本地终端不显示底部面板"
		return
	}
	if a.bottomFiles {
		a.bottomFiles = false
		return
	}
	a.bottomFiles = true
	if dockTab(a.bottomFileTab) == dockFiles {
		a.ensureDockBrowser()
	}
}

// transferPopover is the title bar's transfer queue: a floating panel that
// opens while uploads run, keeps each server's jobs together, and closes
// itself when the last automatic job finishes.
func (a *App) transferPopover(c *ui.Context, t *ui.Theme) {
	anchor := c.Resolve(a.transferAnchor)
	if !anchor.Valid() {
		a.transferOpen = false
		a.transferAuto = false
		return
	}

	active, queued, _, _ := a.transferQueueStats()
	waiting := a.transferWaitingCount()
	pop := ui.PopoverBase(c, anchor, &a.transferOpen, func(panel ui.Element) {
		panel.Width(480).MaxHeight(580).Padding(0).Background(colPanel).
			Border(1, colLine2).Radius(12).
			Shadow(0, 20, 50, 0, ui.Hex("#000000").Alpha(0.42)).
			AttachTo(anchor, ui.AnchorBottomRight, ui.AnchorTopRight).
			MarginY(6)

		ui.Column(c).FillWidth().Children(func() {
			ui.Row(c).Height(44).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
				iconEl(c, iconUpload, 14, colCyan)
				ui.Text(c, "传输队列").FontSize(11.5).FontWeight(650).TextColor(colText).NoWrap()
				summary := fmt.Sprintf("%d 个任务", len(a.transferTasks))
				if active > 0 || queued > 0 {
					summary = fmt.Sprintf("%d 运行 · %d 等待", active, queued)
				}
				ui.Text(c, summary).FontSize(8.5).Font("Cascadia Code").TextColor(colMuted2).NoWrap()
				if waiting > 0 {
					miniTag(c, fmt.Sprintf("%d 待继续", waiting), colAmber)
				}
				ui.Text(c, "").Grow(1)

				close := ui.ButtonBase(c.Key("transfer-popup-close")).Size(22, 22).Radius(6).
					Center().Tooltip("关闭传输面板").Label("关闭传输面板")
				if close.Hovered() {
					close.Background(t.SurfaceHover)
				}
				close.Children(func() { iconEl(c, iconClose, 12, colMuted) })
				if close.Clicked() {
					a.transferOpen = false
					a.transferAuto = false
				}
			})

			ui.Scroll(c).MaxHeight(500).Padding(10, 18, 10, 10).Children(func() {
				a.transferPanelContent(c, t)
			})
		})
	})
	if pop.Dismissed() {
		a.transferAuto = false
	}
}

type transferGroup struct {
	server string
	tasks  []*transferTask
}

func (a *App) transferGroups() []transferGroup {
	groups := make([]transferGroup, 0, len(a.transferTasks))
	index := make(map[string]int, len(a.transferTasks))
	for _, task := range a.transferTasks {
		server := strings.TrimSpace(task.server)
		if server == "" {
			server = "未知服务器"
		}
		i, ok := index[server]
		if !ok {
			i = len(groups)
			index[server] = i
			groups = append(groups, transferGroup{server: server})
		}
		groups[i].tasks = append(groups[i].tasks, task)
	}
	return groups
}

func transferGroupStats(tasks []*transferTask) (active, queued, waiting int, done, total int64) {
	for _, task := range tasks {
		switch task.status {
		case transferRunning:
			active++
			done += task.done
			total += task.total
		case transferQueued:
			queued++
		case transferPaused, transferFailed:
			waiting++
		}
	}
	return
}

func (a *App) transferGroupHeader(c *ui.Context, group transferGroup) {
	active, queued, waiting, done, total := transferGroupStats(group.tasks)
	pct := 0
	if total > 0 {
		pct = int(done * 100 / total)
	}
	ui.Row(c).FillWidth().Padding(0, 2).Gap(6).AlignItems(ui.Center).Children(func() {
		iconEl(c, iconServer, 11, colViolet)
		ui.Text(c, shortLabel(group.server, 52)).FontSize(8.8).FontWeight(600).
			TextColor(colText2).NoWrap()
		ui.Text(c, "").Grow(1)
		label := fmt.Sprintf("%d 个任务", len(group.tasks))
		color := colMuted2
		switch {
		case active > 0:
			label = fmt.Sprintf("%d 个进行中 · %d%%", active, pct)
			color = colCyan
		case queued > 0:
			label = fmt.Sprintf("%d 个等待", queued)
			color = colMuted
		case waiting > 0:
			label = fmt.Sprintf("%d 个待继续", waiting)
			color = colAmber
		}
		ui.Text(c, label).FontSize(8.2).Font("Cascadia Code").TextColor(color).NoWrap()
	})
}

func (a *App) transferTaskRow(c *ui.Context, t *ui.Theme, task *transferTask) {
	pct := 0
	if task.total > 0 {
		pct = int(task.done * 100 / task.total)
	}
	status := transferStatusLabel(task.status)
	statusColor := colMuted
	switch task.status {
	case transferRunning:
		statusColor = colCyan
	case transferPaused:
		statusColor = colAmber
	case transferFailed:
		statusColor = colRed
	}

	ui.Box(c).FillWidth().Padding(9, 10).Radius(7).
		Background(colPanel2.Alpha(0.55)).Border(1, colLine).Children(func() {
		ui.Row(c).Gap(9).AlignItems(ui.Start).Children(func() {
			iconEl(c, transferIcon(task.kind, task.label), 13, statusColor)
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, shortLabel(task.label, 32)).FontSize(10).TextColor(colText).NoWrap()
					ui.Text(c, "").Grow(1)
					ui.Text(c, fmt.Sprintf("%s · %d%%", status, pct)).FontSize(9).
						Font("Cascadia Code").TextColor(statusColor)
				})
				if task.target != "" {
					ui.Text(c, transferTargetLabel(task.kind, shortLabel(task.target, 60))).FontSize(8.3).
						Font("Cascadia Code").TextColor(colMuted2).NoWrap()
				}
				if task.err != "" {
					errColor := colRed
					if task.status == transferPaused {
						errColor = colAmber
					}
					ui.Text(c, shortLabel(task.err, 90)).FontSize(8.2).TextColor(errColor).NoWrap()
				}
				ui.Progress(c, float64(pct)/100).FillWidth().Height(3)
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, transferSizeSpeed(task)).FontSize(8.2).
						Font("Cascadia Code").TextColor(colMuted2).NoWrap()
					ui.Text(c, "").Grow(1)
					switch task.status {
					case transferRunning:
						if ghostAction(c, t, fmt.Sprintf("transfer-pause-%d", task.id), "暂停", nil).Clicked() {
							a.cancelTransfer(task.id)
						}
					case transferQueued:
						if ghostAction(c, t, fmt.Sprintf("transfer-remove-%d", task.id), "移除", nil).Clicked() {
							a.removeTransfer(task.id)
						}
					case transferPaused, transferFailed:
						label := "继续"
						if task.status == transferFailed {
							label = "重试"
						}
						if ghostAction(c, t, fmt.Sprintf("transfer-resume-%d", task.id), label, iconRefresh).Clicked() {
							a.resumeTransfer(task.id)
						}
						if ghostAction(c, t, fmt.Sprintf("transfer-remove-%d", task.id), "移除", nil).Clicked() {
							a.removeTransfer(task.id)
						}
					}
				})
			})
		})
	})
}

func transferSizeSpeed(task *transferTask) string {
	if task == nil {
		return ""
	}
	size := ""
	switch {
	case task.total > 0:
		size = humanSize(task.done) + " / " + humanSize(task.total)
	case task.done > 0:
		size = humanSize(task.done)
	}
	speed := "—"
	if task.speed >= 1 {
		speed = humanSize(int64(task.speed)) + "/s"
	}
	if size == "" {
		return "速度 " + speed
	}
	return size + " · 速度 " + speed
}

func (a *App) transferPanelContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(9).Children(func() {
		if len(a.transferTasks) == 0 && len(a.transferLog) == 0 {
			ui.Column(c).FillWidth().Padding(20, 12).Center().Gap(6).Children(func() {
				iconEl(c, iconSync, 22, colMuted2)
				ui.Text(c, "暂无传输任务").FontSize(11).TextColor(colMuted)
				ui.Text(c, "在文件面板里上传、下载或发送到其他服务器，任务会进入队列").
					FontSize(9.5).TextColor(colMuted2)
			})
			return
		}

		if len(a.transferTasks) == 0 {
			ui.Text(c, "当前没有等待或运行中的任务").FontSize(9.5).TextColor(colMuted2)
		}
		for _, group := range a.transferGroups() {
			a.transferGroupHeader(c, group)
			for _, task := range group.tasks {
				a.transferTaskRow(c, t, task)
			}
		}

		if len(a.transferLog) == 0 {
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "历史记录").FontSize(10).FontWeight(600).TextColor(colMuted)
			ui.Text(c, "最近 7 天").FontSize(8.5).TextColor(colMuted2)
			ui.Text(c, "").Grow(1)
			if quietAction(c, t, "transfer-clear", "清空记录", nil, false).Clicked() {
				a.clearTransferHistory()
			}
		})
		for _, rec := range a.transferLog {
			rec := rec
			status := "完成"
			color := colGreen
			switch rec.Status {
			case transferPaused:
				status = "已暂停"
				color = colMuted
			case transferCanceled:
				status = "已取消"
				color = colMuted
			case transferFailed:
				status = "失败"
				color = colRed
			}
			ui.Row(c).MinHeight(32).Gap(9).AlignItems(ui.Center).Children(func() {
				iconEl(c, transferIcon(rec.Kind, rec.Label), 12, color)
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, shortLabel(rec.Label, 44)).FontSize(9.5).TextColor(colMuted).NoWrap()
					if rec.Server != "" {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							iconEl(c, iconServer, 9, colViolet)
							ui.Text(c, shortLabel(rec.Server, 72)).FontSize(8).TextColor(colMuted).NoWrap()
						})
					}
					if rec.Target != "" {
						ui.Text(c, transferTargetLabel(rec.Kind, shortLabel(rec.Target, 86))).FontSize(8.2).
							Font("Cascadia Code").TextColor(colMuted2).NoWrap()
					}
					if rec.Err != "" {
						ui.Text(c, shortLabel(rec.Err, 80)).FontSize(8.2).TextColor(colRed).NoWrap()
					}
				})
				if rec.Total > 0 {
					ui.Text(c, humanSize(rec.Done)+" / "+humanSize(rec.Total)).FontSize(8.5).
						Font("Cascadia Code").TextColor(colMuted2).NoWrap()
				}
				if !rec.CreatedAt.IsZero() {
					ui.Text(c, rec.CreatedAt.Format("01-02 15:04")).FontSize(8.2).
						Font("Cascadia Code").TextColor(colMuted2).NoWrap()
				}
				ui.Text(c, status).FontSize(8.5).TextColor(color).NoWrap()
			})
		}
	})
}

func transferIcon(kind transferKind, label string) *ui.SVG {
	if kind == transferRemote {
		return iconSync
	}
	if kind == transferDownload {
		return iconDownload
	}
	if strings.Contains(label, "下载") {
		return iconDownload
	}
	return iconUpload
}

func (a *App) reloadDockForwards() {
	ts := a.activeTerminal()
	if ts == nil || ts.local {
		return
	}
	a.savedForwards = nil
	if a.store != nil && ts.profileID != 0 {
		if rules, err := a.store.Forwards(a.ctx, ts.profileID); err == nil {
			a.savedForwards = rules
		}
	}
}

func (a *App) dockTunnelsPanel(c *ui.Context, t *ui.Theme) {
	ts := a.activeTerminal()
	if ts == nil {
		a.dockNotice(c, "未连接", "打开 SSH 会话后可以创建端口转发")
		return
	}
	if ts.local {
		a.dockNotice(c, "本地终端不支持隧道", "打开一台 SSH 服务器后再配置转发")
		return
	}
	list := a.forwards[ts.ID]

	ui.Scroll(c).Grow(1).Padding(10).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "新建隧道").FontSize(10).FontWeight(600).TextColor(colMuted)
				ui.Tabs(c, &a.forwardKind, "本地", "远程", "SOCKS5")
				ui.Text(c, "").Grow(1)
				if primaryAction(c, "dock-forward-start", "启动隧道", iconLink).Clicked() {
					a.startForward(ts)
				}
			})

			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &a.forwardListen).Width(240).Height(28).Font("Cascadia Code").
					FontSize(9.5).Placeholder("监听地址 127.0.0.1:8080")
				if a.forwardKind != 2 {
					ui.TextInput(c, &a.forwardTarget).Width(250).Height(28).Font("Cascadia Code").
						FontSize(9.5).Placeholder("目标地址 10.0.0.5:3306")
				}
				ui.Checkbox(c, &a.forwardSave, "保存规则")
				ui.Checkbox(c, &a.forwardAuto, "自动启动")
			})

			if a.forwardErr != "" {
				ui.Text(c, shortLabel(a.forwardErr, 90)).FontSize(9).TextColor(colRed)
			}

			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "运行中的隧道").FontSize(10).FontWeight(600).TextColor(colMuted)
				ui.Text(c, "").Grow(1)
				miniTag(c, fmt.Sprintf("%d 条", len(list)), condColor(len(list) > 0, colGreen, colMuted))
			})
			if len(list) == 0 {
				ui.Text(c, "还没有运行中的隧道").FontSize(9.5).TextColor(colMuted2)
			}
			for i, e := range list {
				i, e := i, e
				ui.Row(c).Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
					miniTag(c, forwardKindName(e.kind), colCyan)
					ui.Text(c, shortLabel(forwardRowText(e), 46)).Grow(1).FontSize(9.5).
						Font("Cascadia Code").TextColor(colMuted).NoWrap()
					if ghostAction(c, t, fmt.Sprintf("dock-forward-stop-%d", i), "停止", nil).Clicked() {
						a.stopForward(ts.ID, i)
					}
				})
			}

			if len(a.savedForwards) > 0 {
				ui.Text(c, "已保存的规则").FontSize(10).FontWeight(600).TextColor(colMuted)
				for i, r := range a.savedForwards {
					i, r := i, r
					ui.Row(c).Height(28).Gap(8).AlignItems(ui.Center).Children(func() {
						miniTag(c, forwardKindName(r.Kind), colBlue)
						ui.Text(c, shortLabel(savedForwardText(r), 46)).Grow(1).FontSize(9.5).
							Font("Cascadia Code").TextColor(colMuted).NoWrap()
						if r.AutoStart {
							miniTag(c, "自动", colGreen)
						}
						if quietAction(c, t, fmt.Sprintf("dock-forward-run-%d", i), "启动", nil, false).Clicked() {
							a.startForwardSpec(ts, r.Kind, r.Listen, r.Target, false)
						}
						if quietAction(c, t, fmt.Sprintf("dock-forward-del-%d", i), "删除", nil, false).Clicked() {
							a.deleteSavedForward(r.ID, ts)
						}
					})
				}
			}
		})
	})
}

func (a *App) prepareBatchChoices() {
	// Rebuild against the current profiles each time the command panel opens,
	// keeping prior checkbox state: deleted connections must not remain in the
	// confirmation count, and new ones must show up.
	selected := make(map[int64]bool, len(a.batchChoices))
	for _, ch := range a.batchChoices {
		selected[ch.id] = ch.selected
	}
	a.batchChoices = make([]batchChoice, 0, len(a.profiles))
	for _, p := range a.profiles {
		sel, ok := selected[p.ID]
		if !ok {
			sel = true
		}
		a.batchChoices = append(a.batchChoices, batchChoice{id: p.ID, name: p.Name, selected: sel})
	}
	a.batchState.Selected = &a.batchSel
	if a.batchSel >= len(a.batchChoices) {
		a.batchSel = len(a.batchChoices) - 1
	}
	if a.batchSel < 0 && len(a.batchChoices) > 0 {
		a.batchSel = 0
	}
}

func (a *App) dockCommandsPanel(c *ui.Context, t *ui.Theme) {
	if len(a.profiles) == 0 {
		a.dockNotice(c, "还没有保存的连接", "先保存连接，再向多台服务器批量执行命令")
		return
	}
	a.prepareBatchChoices()

	ui.Column(c).Grow(1).Padding(8, 10).Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "批量命令").FontSize(10).FontWeight(600).TextColor(colMuted)
			target := quietAction(c, t, "dock-batch-target",
				fmt.Sprintf("目标 %d / %d", a.selectedBatchCount(), len(a.batchChoices)), iconServer, false)
			target.Menu(func(m *ui.Menu) {
				for i := range a.batchChoices {
					i := i
					ch := a.batchChoices[i]
					label := ch.name
					if ch.selected {
						label = "✓ " + label
					}
					if m.Item(label).Chosen() {
						a.batchChoices[i].selected = !a.batchChoices[i].selected
					}
				}
				m.Separator()
				if m.Item("全选").Chosen() {
					for i := range a.batchChoices {
						a.batchChoices[i].selected = true
					}
				}
				if m.Item("全不选").Chosen() {
					for i := range a.batchChoices {
						a.batchChoices[i].selected = false
					}
				}
			})
			ui.Text(c, "").Grow(1)
			if a.batchRunning {
				if dangerAction(c, "dock-batch-cancel", "取消", iconClose).Clicked() {
					a.cancelBatch()
				}
			} else if primaryAction(c, "dock-batch-run", "执行", iconCommand).Clicked() {
				a.runBatch()
			}
		})

		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &a.batchCmd).Grow(1).Height(30).Font("Cascadia Code").
				FontSize(10).Placeholder("输入要在所有目标会话中执行的命令，回车执行…")
			if input.Submitted() && !a.batchRunning {
				a.runBatch()
			}
			ui.Text(c, fmt.Sprintf("%d 台", a.selectedBatchCount())).FontSize(8.5).
				Font("Cascadia Code").TextColor(colMuted2).NoWrap()
		})

		if a.batchErr != "" {
			ui.Text(c, shortLabel(a.batchErr, 90)).FontSize(9).TextColor(colRed)
		}

		ui.Box(c).FillWidth().Grow(1).Padding(8, 9).Radius(6).Background(colTermBg).
			Border(1, colTermLine).Children(func() {
			ui.Scroll(c).Grow(1).Children(func() {
				out := a.batchOutput()
				if out == "" {
					ui.Text(c, "执行结果会显示在这里").FontSize(9.5).TextColor(colMuted2)
				} else {
					ui.Text(c, out).Font("Cascadia Code").FontSize(9.5).TextColor(colMuted).
						LineHeight(1.45)
				}
			})
		})
	})
}
