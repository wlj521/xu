package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"xu/internal/monitorx"
	"xu/internal/store"
)

func (a *App) shellInspector(c *ui.Context, t *ui.Theme) {
	// The same surface as the terminal pane, so the monitor reads as part of
	// the workspace; the outlined sections provide the structure.
	ui.Column(c).Width(monitorWidth(c)).FillHeight().Background(colTermBg).
		BorderWidth(0, 0, 0, 1).BorderColor(colLine).Children(func() {
		a.inspectorMonitorHead(c, t)
		a.inspectorContent(c, t)
	})
}

// toggleMonitor collapses or expands the left-hand server monitor.
func (a *App) toggleMonitor() {
	a.monitorCollapsed = !a.monitorCollapsed
	if a.monitorCollapsed {
		a.status = "服务器监控已收起"
	} else {
		a.status = "服务器监控已展开"
	}
	if !a.monitorCollapsed {
		if ts := a.activeTerminal(); ts != nil && !ts.local {
			a.startMonitorFor(ts, false)
		}
	}
}

func (a *App) inspectorMonitorHead(c *ui.Context, t *ui.Theme) {
	ts := a.activeTerminal()
	live := false
	sub := "未连接"
	host := ""
	if ts != nil {
		if ts.local {
			sub = "本机 · 本地终端"
		} else {
			sub = ts.profile.Host
			host = ts.profile.Host
			if ms := a.monitors[ts.ID]; ms != nil && len(ms.samples) > 0 {
				live = true
			}
		}
	} else if p, ok := a.activeConnectingProfile(); ok {
		// The session does not exist yet, but the target is already known.
		sub = p.Host
		host = p.Host
	}

	// The same surface and height as the tab strip next to it, so the top
	// chrome reads as one continuous band and both bottom hairlines meet.
	// The title is gone: the address already says which server this
	// monitor belongs to.
	ui.Row(c).Height(tabStripHeight).Shrink(0).Padding(0, 9).Gap(7).AlignItems(ui.Center).
		Background(colPanelTop).BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		if host != "" {
			// The server's address stays visible even when no metrics arrive
			// yet, and one click copies it.
			copyBtn := ui.ButtonBase(c.Key("inspector-copy-ip")).
				Height(23).Padding(0, 7).Radius(6).Gap(6).AlignItems(ui.Center)
			// A faint accent chip instead of a white pill: it sits on the
			// panel header without a contrasting plate behind it.
			copyBtn.Background(colCyan.Alpha(0.07)).Border(1, colCyan.Alpha(0.16))
			if copyBtn.Hovered() {
				copyBtn.Background(colCyan.Alpha(0.13))
				copyBtn.BorderColor(colCyan.Alpha(0.3))
			}
			copyBtn.Tooltip("复制 IP 地址").Label("复制 IP 地址 " + host)
			copyBtn.Children(func() {
				ui.Text(c, "IP").FontSize(8).FontWeight(650).LetterSpacing(0.4).
					TextColor(colCyan.Alpha(0.85)).NoWrap()
				ui.Text(c, shortLabel(host, 20)).FontSize(10).Font("Cascadia Code").
					TextColor(colText2).NoWrap()
				iconEl(c, iconCopy, 11, condColor(copyBtn.Hovered(), colCyan, colMuted2))
			})
			if copyBtn.Clicked() {
				c.WriteClipboard(host)
				a.status = "已复制 IP：" + host
			}
		} else {
			ui.Text(c, sub).FontSize(9.2).Font("Cascadia Code").
				TextColor(colMuted2).NoWrap()
		}

		if live {
			ui.Box(c).Height(16).Padding(0, 5).Radius(8).Background(colGreen.Alpha(0.11)).
				Center().Children(func() {
				ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
					statusDot(c, colGreen, 4)
					ui.Text(c, "LIVE").FontSize(7.5).Font("Cascadia Code").LetterSpacing(0.6).
						TextColor(colGreen)
				})
			})
		}

		ui.Text(c, "").Grow(1)
		overview := ui.ButtonBase(c.Key("inspector-overview")).Size(24, 24).Radius(6).Center().
			Tooltip("服务器总览与告警").Label("服务器总览")
		if overview.Hovered() {
			overview.Background(colPanel2)
		}
		overview.Children(func() {
			iconEl(c, iconActivity, 13, condColor(a.activeMonitorAlertServerCount() > 0, colAmber, colMuted))
		})
		if overview.Clicked() {
			a.openServerOverview()
		}
		collapse := ui.ButtonBase(c.Key("inspector-collapse")).Size(24, 24).Radius(6).Center().
			Tooltip("收起监控（Ctrl B）").Label("收起监控")
		if collapse.Hovered() {
			collapse.Background(colPanel2)
		}
		collapse.Children(func() {
			iconEl(c, iconChevronLeft, 13, colMuted)
		})
		if collapse.Clicked() {
			a.toggleMonitor()
		}
	})
}

func (a *App) inspectorRail(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Width(44).FillHeight().Background(colTermBg).
		BorderWidth(0, 0, 0, 1).BorderColor(colLine).Padding(8, 5).Gap(2).
		AlignItems(ui.Center).Children(func() {
		expand := ui.ButtonBase(c.Key("inspector-expand")).Size(28, 28).Radius(7).Center().
			Tooltip("展开监控（Ctrl B）").Label("展开监控")
		if expand.Hovered() {
			expand.Background(t.SurfaceHover)
		}
		expand.Children(func() {
			iconEl(c, iconChevronRight, 14, colMuted)
		})
		if expand.Clicked() {
			a.toggleMonitor()
		}
		ui.Box(c).Height(4).Shrink(0)
		for _, r := range "服务器监控" {
			ui.Text(c, string(r)).FontSize(9.5).FontWeight(600).TextColor(colMuted2).NoWrap()
		}
		ui.Text(c, "").Grow(1)
		iconEl(c, iconActivity, 14, colMuted2)
	})
}

func (a *App) inspectorContent(c *ui.Context, t *ui.Theme) {
	ts := a.activeTerminal()
	if ts == nil {
		title := "未连接"
		sub := "点顶部 + 新建标签页，从快速连接里选择服务器"
		if p, ok := a.activeRestoredProfile(); ok {
			title = "已恢复 " + profileDisplayName(p)
			sub = "标签已恢复但尚未连接；在终端页点击「连接」建立 SSH 会话"
		} else if p, ok := a.activeConnectingProfile(); ok {
			title = "正在连接 " + profileDisplayName(p)
			sub = "连接成功后在这里显示 CPU、内存、磁盘与网络"
		} else if a.quickTabActive() {
			title = "快速连接"
			sub = "点击连接卡片打开终端；连上后会在这里显示实时监控"
		}
		ui.Column(c).Grow(1).Fill().Center().Gap(8).Padding(20).Children(func() {
			iconEl(c, iconActivity, 24, colMuted2)
			ui.Text(c, title).FontSize(fsBody).FontWeight(600)
			ui.Text(c, sub).FontSize(10).TextColor(colMuted2).TextAlign(ui.Center)
		})
		return
	}
	if ts.local {
		ui.Column(c).Grow(1).Fill().Center().Gap(8).Padding(20).Children(func() {
			iconEl(c, iconTerm, 24, colMuted2)
			ui.Text(c, "本地终端").FontSize(11.5).FontWeight(600).TextColor(colText2)
			ui.Text(c, "本地会话没有可采集的远程指标。\n打开一个 SSH 连接即可查看 CPU、内存、磁盘与网络。").
				FontSize(9.5).TextColor(colMuted).TextAlign(ui.Center).LineHeight(1.7)
			if ghostAction(c, t, "inspector-manage", "连接管理", iconConnections).Clicked() {
				a.openConnectionManager()
			}
		})
		return
	}

	ms := a.monitors[ts.ID]
	if ms == nil || len(ms.samples) == 0 {
		if ms != nil && ms.err != "" {
			ui.Column(c).Grow(1).Fill().Center().Gap(8).Padding(20).Children(func() {
				iconEl(c, iconAlert, 24, colRed)
				ui.Text(c, "监控采集失败").FontSize(fsBody).FontWeight(600)
				ui.Text(c, shortLabel(ms.err, 120)).FontSize(10).TextColor(colMuted2).
					TextAlign(ui.Center).LineHeight(1.5)
				if ghostAction(c, t, "inspector-monitor-retry", "重试", iconRefresh).Clicked() {
					a.stopMonitor(ts.ID)
					a.startMonitorBackground(ts)
				}
			})
			return
		}
		inspectorNotice(c, t, "正在采集服务器指标…", "连接建立后每 2 秒刷新一次")
		return
	}
	latest := ms.samples[len(ms.samples)-1]
	profileName := ts.profile.Host
	if p := a.profileForTerm(ts); p != nil && p.Name != "" {
		profileName = p.Name
	}

	ui.Scroll(c).Grow(1).Padding(9).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
				// CPU takes the accent; memory keeps the violet of the monitor
				// page, so the two tiles read apart at a glance.
				a.inspectorStatCard(c, "CPU 使用率", latest.CPU, colCyan,
					fmt.Sprintf("%d 核", max(1, latest.CPUs)))
				a.inspectorStatCard(c, "内存", percent(latest.MemUsed, latest.MemTotal), colViolet,
					fmt.Sprintf("%s / %s", humanSize(int64(latest.MemUsed)), humanSize(int64(latest.MemTotal))))
			})

			if latest.SwapTotal > 0 {
				a.inspectorSwapCard(c, latest)
			}

			recent := recentSamples(ms.samples)

			inspectorCard(c, t, func() {
				iface := a.netIface[ts.ID]
				a.inspectorNetHead(c, t, ts, iface, latest)
				rx, tx := netRates(latest, iface)
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "↓ "+humanSize(int64(rx))+"/s").FontSize(10).FontWeight(600).
						Font("Cascadia Code").TextColor(colGreen).NoWrap()
					ui.Text(c, "↑ "+humanSize(int64(tx))+"/s").FontSize(10).FontWeight(600).
						Font("Cascadia Code").TextColor(colBlue).NoWrap()
					ui.Text(c, "").Grow(1)
				})
				a.inspectorNetFlow(c, t, recent, iface)
				ui.Row(c).Children(func() {
					ui.Text(c, "-60s").FontSize(8).Font("Cascadia Code").TextColor(colMuted2)
					ui.Text(c, "").Grow(1)
					ui.Text(c, "now").FontSize(8).Font("Cascadia Code").TextColor(colMuted2)
				})
			})

			inspectorCard(c, t, func() {
				peak := 0.0
				for _, s := range recent {
					peak = max(peak, s.LatencyMs)
				}
				meta := "SSH RTT · —"
				if latest.LatencyMs > 0 {
					meta = fmt.Sprintf("SSH RTT · %.0f ms", latest.LatencyMs)
					if peak > latest.LatencyMs+1 {
						meta += fmt.Sprintf(" · 峰值 %.0f ms", peak)
					}
				}
				inspectorCardHead(c, t, "延迟 · PING", meta, iconActivity)
				a.inspectorLatency(c, t, recent)
				ui.Row(c).Children(func() {
					ui.Text(c, "-60s").FontSize(8).Font("Cascadia Code").TextColor(colMuted2)
					ui.Text(c, "").Grow(1)
					ui.Text(c, "now").FontSize(8).Font("Cascadia Code").TextColor(colMuted2)
				})
			})

			a.inspectorDisks(c, t, latest, ts.ID)
			inspectorProcesses(c, t, latest)

			inspectorCard(c, t, func() {
				inspectorCardHead(c, t, "主机", shortLabel(profileName, 18), iconServer)
				inspectorKV(c, t, "系统", shortLabel(condValue(latest.OS, "Linux"), 24))
				inspectorKV(c, t, "内核", shortLabel(condValue(latest.Kernel, "—"), 24))
				inspectorKV(c, t, "运行", condValue(formatUptime(latest.UptimeSec), "—"))
				inspectorKV(c, t, "负载", fmt.Sprintf("%.2f / %.2f / %.2f", latest.Load1, latest.Load5, latest.Load15))
				ui.Row(c).Gap(5).AlignItems(ui.Center).Padding(2, 0, 0, 0).Children(func() {
					iconEl(c, iconShield, 10, colGreen)
					ui.Text(c, "SSH 加密连接 · 主机密钥已核对").FontSize(8.2).
						Font("Cascadia Code").TextColor(colMuted2)
				})
			})

		})
	})
}

// inspectorStatCard is one CPU/memory tile: the value on the label row and a
// horizontal bar underneath, which reads faster than a ring at this width.
func (a *App) inspectorStatCard(c *ui.Context, label string, pct float64, color ui.Color, sub string) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	ui.Column(c).Grow(1).Padding(9, 10).Border(1, colLine2).Radius(9).Gap(7).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(9.5).TextColor(colMuted).NoWrap()
			ui.Text(c, "").Grow(1)
			ui.Text(c, fmt.Sprintf("%.0f%%", pct)).FontSize(14).FontWeight(650).
				Font("Cascadia Code").TextColor(color).NoWrap()
		})
		barFill(c, pct/100, color.Mix(colTermBg, 0.35), 6)
		ui.Text(c, sub).FontSize(8.2).Font("Cascadia Code").TextColor(colMuted2).NoWrap()
	})
}

func (a *App) inspectorHead(c *ui.Context, t *ui.Theme) {
	ts := a.activeTerminal()

	name, sub := "未连接", "选择会话开始"
	dot := colMuted2
	avatarIcon := iconServer
	avatarColor := colMuted2
	var tags []inspectorTag
	exited := false

	if ts != nil {
		dot = colGreen
		exited = ts.exited
		if exited {
			dot = colRed
		}
		avatarColor = colCyan
		if ts.local {
			avatarIcon = iconTerm
			name = "本地终端"
			sub = ts.Title
			tags = append(tags,
				inspectorTag{"LOCAL", colGreen},
				inspectorTag{"PowerShell", colBlue},
				inspectorTag{"本机", colMuted},
			)
		} else {
			name = shortLabel(ts.Title, 22)
			if p := a.profileForTerm(ts); p != nil && p.Name != "" {
				name = shortLabel(p.Name, 22)
			}
			sub = ts.profile.Host
			tags = append(tags,
				inspectorTag{"SSH", colGreen},
				inspectorTag{fmt.Sprintf(":%d", ts.profile.Port), colMuted},
			)
			if ms := a.monitors[ts.ID]; ms != nil && len(ms.samples) > 0 {
				s := ms.samples[len(ms.samples)-1]
				if osName := osTag(s.OS); osName != "" {
					tags = append(tags, inspectorTag{osName, colBlue})
				}
				if s.Arch != "" {
					tags = append(tags, inspectorTag{shortLabel(s.Arch, 10), colMuted})
				}
			}
		}
	}
	if exited {
		tags = append([]inspectorTag{{"已断开", colRed}}, tags...)
	}

	ui.Column(c).Padding(16, 16, 12, 16).Gap(11).
		BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		ui.Row(c).Gap(11).AlignItems(ui.Center).Children(func() {
			avatar := ui.Box(c).Width(40).Height(40).Radius(11).
				Background(avatarColor.Alpha(0.09)).Border(1, avatarColor.Alpha(0.2)).Center()
			avatar.Children(func() { iconEl(c, avatarIcon, 18, avatarColor) })

			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					statusDot(c, dot, 6)
					ui.Text(c, name).FontSize(13.5).FontWeight(650).TextColor(colText).NoWrap()
				})
				ui.Text(c, shortLabel(sub, 30)).FontSize(10).Font("Cascadia Code").
					TextColor(colMuted).NoWrap()
			})

		})

		if len(tags) > 0 {
			ui.Row(c).Gap(6).Children(func() {
				for _, tag := range tags {
					miniTag(c, tag.text, tag.color)
				}
			})
		}
	})
}

type inspectorTag struct {
	text  string
	color ui.Color
}

func (a *App) inspectorTabs(c *ui.Context, t *ui.Theme) {
	labels := []string{"概览", "进程", "磁盘"}
	ui.Row(c).Height(42).Shrink(0).Padding(0, 10).Gap(3).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		for i, label := range labels {
			i, label := i, label
			active := a.inspectorTab == i
			btn := ui.ButtonBase(c.Key(fmt.Sprintf("ins-tab-%d", i))).Height(30).Grow(1).Radius(8).Center()
			if active {
				btn.Background(colPanel2).Border(1, colLine2)
			} else if btn.Hovered() {
				btn.Background(t.SurfaceHover)
			}
			btn.Children(func() {
				ui.Text(c, label).FontSize(11).FontWeight(condWeight(active, 600, 500)).
					TextColor(condColor(active, colText, colMuted)).NoWrap()
			})
			if btn.Clicked() {
				a.inspectorTab = i
			}
		}
	})
}

func (a *App) inspectorServer(c *ui.Context, t *ui.Theme) {
	ts := a.activeTerminal()
	if ts == nil {
		if p, ok := a.activeConnectingProfile(); ok {
			ui.Column(c).Grow(1).Fill().Center().Gap(9).Padding(24).Children(func() {
				ui.Box(c).Size(56, 56).Radius(16).
					Background(colCyan.Alpha(0.08)).Border(1, colCyan.Alpha(0.22)).Center().Children(func() {
					iconEl(c, iconServer, 24, colCyan)
				})
				ui.Text(c, "正在连接 "+shortLabel(profileDisplayName(p), 22)).FontSize(fsBody).FontWeight(600)
				ui.Text(c, fmt.Sprintf("%s@%s:%d", p.Username, p.Host, p.Port)).
					FontSize(9.8).Font("Cascadia Code").TextColor(colMuted)
				ui.Text(c, a.connectProgressText()).FontSize(9.5).TextColor(colMuted2)
			})
			return
		}
		ui.Column(c).Grow(1).Fill().Center().Gap(9).Padding(24).Children(func() {
			ui.Box(c).Size(56, 56).Radius(16).
				Background(colPanel2.Alpha(0.6)).Border(1, colLine).Center().Children(func() {
				iconEl(c, iconServer, 24, colMuted2)
			})
			ui.Text(c, "未连接").FontSize(fsBody).FontWeight(600)
			ui.Text(c, "点击顶部「新建连接」或使用标签栏「+」选择会话").FontSize(10.5).TextColor(colMuted)
			ui.Text(c, "点顶部 + 从快速连接打开已保存的服务器").FontSize(9.5).TextColor(colMuted2)
		})
		return
	}

	if ts.local {
		switch a.inspectorTab {
		case 1, 2:
			inspectorNotice(c, t, "本地终端没有远程进程和磁盘数据", "连接一台 SSH 服务器后自动采集")
		default:
			ui.Scroll(c).Grow(1).Padding(9).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					inspectorCard(c, t, func() {
						inspectorCardHead(c, t, "本地终端", "LOCAL")
						inspectorKV(c, t, "程序", ts.Title)
						inspectorKV(c, t, "类型", "本地 Shell")
						inspectorKV(c, t, "工作目录", shortLabel(terminalDir(ts), 26))
						inspectorKVMono(c, t, "编码", "UTF-8")
					})
					inspectorCard(c, t, func() {
						inspectorCardHead(c, t, "远程功能", "")
						inspectorKV(c, t, "SFTP 文件", "需要 SSH 连接")
						inspectorKV(c, t, "服务器监控", "需要 SSH 连接")
						inspectorKV(c, t, "端口转发", "需要 SSH 连接")
					})
					inspectorCard(c, t, func() {
						inspectorCardHead(c, t, "提示", "")
						ui.Text(c, "点击顶部的「新建连接」接入服务器，左侧栏会显示实时 CPU、内存、网络、进程和磁盘。").
							FontSize(10.5).TextColor(colMuted).LineHeight(1.55)
					})
					inspectorCard(c, t, func() {
						inspectorCardHead(c, t, "快捷键", "")
						inspectorKVMono(c, t, "新建连接", "Ctrl  N")
						inspectorKVMono(c, t, "文件管理", "Ctrl  Shift  O")
					})
				})
			})
		}
		return
	}

	ms := a.monitors[ts.ID]
	var latest monitorx.Sample
	hasSample := ms != nil && len(ms.samples) > 0
	if hasSample {
		latest = ms.samples[len(ms.samples)-1]
	}

	if !hasSample {
		if a.inspectorTab == 1 || a.inspectorTab == 2 {
			inspectorNotice(c, t, "正在采集服务器指标…", "连接建立后每 2 秒刷新一次")
			return
		}
	}

	ui.Scroll(c).Grow(1).Padding(9).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			switch a.inspectorTab {
			case 1:
				inspectorProcesses(c, t, latest)
			case 2:
				a.inspectorDisks(c, t, latest, ts.ID)
			default:
				inspectorCard(c, t, func() {
					meta := ""
					if latest.UptimeSec > 0 {
						meta = formatUptime(latest.UptimeSec) + " uptime"
					}
					inspectorCardHead(c, t, "系统信息", meta)
					osName := latest.OS
					if osName == "" {
						osName = "Linux"
					}
					kernel := latest.Kernel
					if kernel == "" {
						kernel = "—"
					}
					inspectorKV(c, t, "系统", shortLabel(osName, 24))
					inspectorKV(c, t, "负载", fmt.Sprintf("%.2f / %.2f / %.2f", latest.Load1, latest.Load5, latest.Load15))
					inspectorKV(c, t, "内核", shortLabel(kernel, 22))
					inspectorKV(c, t, "架构", condValue(latest.Arch, "—"))
					inspectorKV(c, t, "运行时间", condValue(formatUptime(latest.UptimeSec), "—"))
					inspectorKV(c, t, "核心", fmt.Sprintf("%d", latest.CPUs))
				})

				inspectorCard(c, t, func() {
					inspectorCardHeadLive(c, t, "资源")
					ui.Row(c).Gap(4).Children(func() {
						a.ringGauge(c, t, "CPU", latest.CPU, colCyan)
						a.ringGauge(c, t, "内存", percent(latest.MemUsed, latest.MemTotal), colViolet)
						a.ringGauge(c, t, "交换", percent(latest.SwapUsed, latest.SwapTotal), colAmber)
					})
					ui.Column(c).Gap(7).Padding(4, 0, 0, 0).Children(func() {
						usageRow(c, t, "内存", latest.MemUsed, latest.MemTotal, colViolet)
						usageRow(c, t, "交换", latest.SwapUsed, latest.SwapTotal, colAmber)
					})
				})

				inspectorCard(c, t, func() {
					inspectorCardHeadLive(c, t, "网络")
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "↓ "+humanSize(int64(latest.RxRate))+"/s").FontSize(10).Font("Cascadia Code").TextColor(colGreen)
						ui.Text(c, "↑ "+humanSize(int64(latest.TxRate))+"/s").FontSize(10).Font("Cascadia Code").TextColor(colCyan)
						ui.Text(c, "").Grow(1)
						ui.Text(c, "live").FontSize(9).TextColor(colMuted2)
					})
					if ms != nil {
						a.inspectorSpark(c, t, ms.samples)
					}
					ui.Row(c).Children(func() {
						ui.Text(c, "-60s").FontSize(9).TextColor(colMuted2)
						ui.Text(c, "").Grow(1)
						ui.Text(c, "now").FontSize(9).TextColor(colMuted2)
					})
				})

				a.inspectorDisks(c, t, latest, ts.ID)
			}
		})
	})
}

func (a *App) profileForTerm(ts *termSession) *store.Profile {
	if ts == nil || ts.profileID == 0 {
		return nil
	}
	for i := range a.profiles {
		if a.profiles[i].ID == ts.profileID {
			return &a.profiles[i]
		}
	}
	return nil
}

func terminalDir(ts *termSession) string {
	if ts == nil || ts.Term == nil {
		return "~"
	}
	if dir := ts.Term.Dir(); dir != "" {
		return dir
	}
	return "~"
}

func condValue(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func inspectorNotice(c *ui.Context, t *ui.Theme, title, sub string) {
	ui.Column(c).Grow(1).Fill().Center().Gap(7).Padding(24).Children(func() {
		iconEl(c, iconActivity, 24, colMuted2)
		ui.Text(c, title).FontSize(fsBody).TextColor(colMuted)
		ui.Text(c, sub).FontSize(10).TextColor(colMuted2)
	})
}

// inspectorCard is a flat section of the monitor: the panel's surface shows
// through, and a hairline outline keeps the sections apart without a plate.
func inspectorCard(c *ui.Context, t *ui.Theme, build func()) {
	ui.Column(c).Padding(8, 10).Border(1, colLine2).Radius(9).Gap(7).Children(build)
}

func inspectorCardHead(c *ui.Context, t *ui.Theme, title, meta string, icons ...*ui.SVG) {
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		if len(icons) > 0 && icons[0] != nil {
			iconEl(c, icons[0], 10, colMuted2)
		}
		ui.Text(c, title).FontSize(8.4).FontWeight(700).LetterSpacing(1.0).TextColor(colMuted)
		ui.Text(c, "").Grow(1)
		if meta != "" {
			ui.Text(c, meta).FontSize(8).Font("Cascadia Code").TextColor(colMuted2).NoWrap()
		}
	})
}

func inspectorCardHeadLive(c *ui.Context, t *ui.Theme, title string) {
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(8.4).FontWeight(700).LetterSpacing(1.0).TextColor(colMuted)
		ui.Text(c, "").Grow(1)
		statusDot(c, colGreen, 4)
		ui.Text(c, "LIVE").FontSize(8).Font("Cascadia Code").LetterSpacing(0.6).TextColor(colGreen)
	})
}

func inspectorKV(c *ui.Context, t *ui.Theme, key, value string) {
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, key).FontSize(10.5).TextColor(colMuted)
		ui.Text(c, "").Grow(1)
		ui.Text(c, value).FontSize(10.5).FontWeight(500).TextColor(colText2).NoWrap()
	})
}

func inspectorKVFont(c *ui.Context, t *ui.Theme, key, value string, mono bool) {
	size := float32(10.5)
	if mono {
		size = 9.8
	}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, key).FontSize(10.5).TextColor(colMuted)
		ui.Text(c, "").Grow(1)
		text := ui.Text(c, value).FontSize(size).FontWeight(500).TextColor(colText2).NoWrap()
		if mono {
			text.Font("Cascadia Code")
		}
	})
}

func inspectorKVMono(c *ui.Context, t *ui.Theme, key, value string) {
	inspectorKVFont(c, t, key, value, true)
}

func (a *App) ringGauge(c *ui.Context, t *ui.Theme, label string, pct float64, color ui.Color) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	slices := chart.Pie([]float64{pct, 100 - pct}, 0)

	ui.Column(c).Grow(1).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(60).Height(60).Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			outer := min(r.W, r.H)/2 - 1
			inner := outer - 5
			p.FillPath(chart.Sector(cx, cy, inner, outer, slices[1]), colTrack)
			p.FillPath(chart.Sector(cx, cy, inner, outer, slices[0]), color)
		}).Children(func() {
			ui.Column(c).Fill().Center().Gap(0).Children(func() {
				ui.Text(c, fmt.Sprintf("%.0f%%", pct)).FontSize(12.5).FontWeight(650).TextColor(colText)
				ui.Text(c, label).FontSize(8).TextColor(colMuted2)
			})
		})
	})
}

func usageRow(c *ui.Context, t *ui.Theme, label string, used, total uint64, color ui.Color) {
	pct := percent(used, total)
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%s  %s / %s", label, humanSize(int64(used)), humanSize(int64(total)))).
				FontSize(10).TextColor(colMuted).NoWrap()
			ui.Text(c, "").Grow(1)
			ui.Text(c, fmt.Sprintf("%.0f%%", pct)).FontSize(9.5).Font("Cascadia Code").TextColor(colMuted2)
		})
		barFill(c, pct/100, color, 4)
	})
}

func barFill(c *ui.Context, frac float64, color ui.Color, h float32) ui.Element {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return ui.Box(c).FillWidth().Height(h).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, colTrack, h/2)
		if frac > 0 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(frac), H: r.H}, color, h/2)
		}
	})
}

// recentSamples keeps the last minute, which is what the chart labels claim.
func recentSamples(samples []monitorx.Sample) []monitorx.Sample {
	if len(samples) < 2 {
		return samples
	}
	cut := samples[len(samples)-1].At.Add(-time.Minute)
	i := 0
	for i < len(samples)-1 && samples[i].At.Before(cut) {
		i++
	}
	return samples[i:]
}

// netRates is the rate of one interface, or the aggregate for "".
func netRates(s monitorx.Sample, iface string) (float64, float64) {
	if iface == "" {
		return s.RxRate, s.TxRate
	}
	for _, in := range s.Interfaces {
		if in.Name == iface {
			return in.RxRate, in.TxRate
		}
	}
	return 0, 0
}

// netSeries turns samples into one interface's rates (or the aggregate).
func netSeries(samples []monitorx.Sample, iface string) ([]float64, []float64) {
	rx := make([]float64, len(samples))
	tx := make([]float64, len(samples))
	for i, s := range samples {
		if iface == "" {
			rx[i], tx[i] = s.RxRate, s.TxRate
			continue
		}
		for _, in := range s.Interfaces {
			if in.Name == iface {
				rx[i], tx[i] = in.RxRate, in.TxRate
				break
			}
		}
	}
	return rx, tx
}

// inspectorNetHead is the network card's header with the interface picker:
// the aggregate by default, or one interface's counters.
func (a *App) inspectorNetHead(c *ui.Context, t *ui.Theme, ts *termSession, iface string, s monitorx.Sample) {
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		iconEl(c, iconActivity, 10, colMuted2)
		ui.Text(c, "网络 · NET").FontSize(8.4).FontWeight(700).LetterSpacing(1.0).
			TextColor(colMuted).NoWrap()
		ui.Text(c, "").Grow(1)

		name := iface
		if name == "" {
			name = "全部网卡"
		}
		sel := ui.ButtonBase(c.Key("net-iface")).Height(18).Padding(0, 5).Radius(4).
			Gap(3).AlignItems(ui.Center).Label("选择网卡").Tooltip("选择网卡")
		sel.Background(colPanel2.Alpha(0.6)).Border(1, colLine)
		if sel.Hovered() {
			sel.Background(colPanel2)
			sel.BorderColor(colLine2)
		}
		sel.Children(func() {
			ui.Text(c, shortLabel(name, 12)).FontSize(8.2).Font("Cascadia Code").
				TextColor(colMuted).NoWrap()
			iconEl(c, iconChevron, 9, colMuted2)
		})
		sel.Menu(func(m *ui.Menu) {
			if m.Item("全部网卡").Chosen() {
				a.netIface[ts.ID] = ""
			}
			for _, in := range s.Interfaces {
				in := in
				if m.Item(in.Name).Chosen() {
					a.netIface[ts.ID] = in.Name
				}
			}
		})

		ui.Text(c, "60s").FontSize(8).Font("Cascadia Code").TextColor(colMuted2).NoWrap()
	})
}

// inspectorNetFlow draws one minute of traffic mirrored around a centre
// line: download above it, upload below, as soft gradient hills. Direction
// reads from position, and quiet traffic still leaves a visible ribbon
// where paired bars collapsed into specks.
func (a *App) inspectorNetFlow(c *ui.Context, t *ui.Theme, samples []monitorx.Sample, iface string) {
	if len(samples) < 2 {
		// Hold the chart's height while the first samples arrive, so the card
		// does not grow under the pointer a second after it appears.
		ui.Box(c).Height(80).FillWidth().Center().Children(func() {
			ui.Text(c, "采集中…").FontSize(10).TextColor(colMuted2)
		})
		return
	}

	rxVals, txVals := netSeries(samples, iface)
	maxRate := 1.0
	for i := range rxVals {
		maxRate = max(maxRate, rxVals[i], txVals[i])
	}
	maxRate *= 1.15

	from, to := samples[0].At, samples[len(samples)-1].At
	if !to.After(from) {
		to = from.Add(time.Second)
	}
	x := chart.NewTime(from, to)
	xs := make([]float32, len(samples))
	rx := make([]float32, len(samples))
	tx := make([]float32, len(samples))
	for i, s := range samples {
		xs[i] = x.At(s.At)
		rx[i] = float32(rxVals[i] / maxRate)
		tx[i] = float32(txVals[i] / maxRate)
	}
	// The upload area fills between its curve and the centre line, which is
	// the top of the lower half: a flat 1 is that line's fraction.
	ceiling := make([]float32, len(xs))
	for i := range ceiling {
		ceiling[i] = 1
	}

	chart.Plot(c, chart.Axes{}, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			mid := r.Y + r.H/2
			up := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H / 2}
			down := ui.Rect{X: r.X, Y: mid, W: r.W, H: r.H / 2}

			p.FillPathGradient(chart.Area(up, xs, nil, rx, chart.CurveMonotone), ui.LinearGradient{
				From: colGreen.Alpha(0.3), To: colGreen.Alpha(0.02), Angle: 180,
			})
			p.FillPathGradient(chart.Area(down, xs, tx, ceiling, chart.CurveMonotone), ui.LinearGradient{
				From: colBlue.Alpha(0.02), To: colBlue.Alpha(0.3), Angle: 180,
			})
			p.StrokePath(chart.Line(up, xs, rx, chart.CurveMonotone), 1.5, colGreen)
			p.StrokePath(chart.Line(down, xs, tx, chart.CurveMonotone), 1.5, colBlue)
			p.Line(r.X, mid, r.X+r.W, mid, 1, colLine2)

			// The latest reading stays visible as a dot on each side.
			last := len(xs) - 1
			lx := r.X + xs[last]*r.W
			p.Fill(ui.Rect{X: lx - 2, Y: chart.Y(up, rx[last]) - 2, W: 4, H: 4}, colGreen, 2)
			p.Fill(ui.Rect{X: lx - 2, Y: chart.Y(down, tx[last]) - 2, W: 4, H: 4}, colBlue, 2)
		})
	}).Height(80).Gap(2)
}

// inspectorLatency draws the SSH round trip over the last minute.
func (a *App) inspectorLatency(c *ui.Context, t *ui.Theme, samples []monitorx.Sample) {
	first := 0.0
	maxMs := 0.0
	seen := 0
	for _, s := range samples {
		if s.LatencyMs <= 0 {
			continue
		}
		if first == 0 {
			first = s.LatencyMs
		}
		maxMs = max(maxMs, s.LatencyMs)
		seen++
	}
	if seen < 2 || len(samples) < 2 {
		// Keep the card the same height as with a chart, for the same reason
		// as the network card's placeholder.
		ui.Box(c).Height(32).FillWidth().Center().Children(func() {
			ui.Text(c, "采集中…").FontSize(10).TextColor(colMuted2)
		})
		return
	}

	last := first
	vals := make([]float64, len(samples))
	for i, s := range samples {
		if s.LatencyMs > 0 {
			last = s.LatencyMs
		}
		vals[i] = last
	}
	maxMs = max(maxMs*1.25, 10)
	y := chart.NewLinear(0, maxMs)

	chart.Plot(c, chart.Axes{}, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			for _, frac := range []float32{0.25, 0.5, 0.75} {
				yy := r.Y + r.H*frac
				p.Line(r.X, yy, r.X+r.W, yy, 1, colLine)
			}
			xs := make([]float32, len(samples))
			ys := make([]float32, len(samples))
			for i := range samples {
				xs[i] = float32(i) / float32(len(samples)-1)
				ys[i] = y.At(vals[i])
			}
			p.StrokePath(chart.Line(r, xs, ys, chart.CurveMonotone), 1.4, colCyan)
		})
	}).Height(32).Gap(2)
}

func (a *App) inspectorSpark(c *ui.Context, t *ui.Theme, samples []monitorx.Sample) {
	if len(samples) < 2 {
		ui.Text(c, "采集中…").FontSize(10).TextColor(colMuted2)
		return
	}

	maxRate := 1.0
	for _, s := range samples {
		maxRate = max(maxRate, s.RxRate, s.TxRate)
	}
	maxRate *= 1.15

	from, to := samples[0].At, samples[len(samples)-1].At
	if !to.After(from) {
		to = from.Add(time.Second)
	}
	x := chart.NewTime(from, to)
	y := chart.NewLinear(0, maxRate)

	chart.Plot(c, chart.Axes{}, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			for _, frac := range []float32{0.25, 0.5, 0.75} {
				yy := r.Y + r.H*frac
				p.Line(r.X, yy, r.X+r.W, yy, 1, colLine)
			}
			xs := make([]float32, len(samples))
			rx := make([]float32, len(samples))
			tx := make([]float32, len(samples))
			for i, s := range samples {
				xs[i] = x.At(s.At)
				rx[i] = y.At(s.RxRate)
				tx[i] = y.At(s.TxRate)
			}
			p.StrokePath(chart.Line(r, xs, rx, chart.CurveMonotone), 1.6, colGreen)
			p.StrokePath(chart.Line(r, xs, tx, chart.CurveMonotone), 1.4, colBlue)
		})
	}).Height(64).Gap(2)
}

// inspectorSwapCard shows swap use as the third resource row, separate from
// the CPU/memory tiles so it can be hidden when the server has no swap.
func (a *App) inspectorSwapCard(c *ui.Context, s monitorx.Sample) {
	pct := percent(s.SwapUsed, s.SwapTotal)
	ui.Column(c).FillWidth().Padding(7, 10).Border(1, colLine2).Radius(9).Gap(5).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "交换").FontSize(9.5).TextColor(colMuted).NoWrap()
			ui.Text(c, "").Grow(1)
			ui.Text(c, fmt.Sprintf("%.0f%% · %s / %s", pct,
				humanSize(int64(s.SwapUsed)), humanSize(int64(s.SwapTotal)))).
				FontSize(8.2).Font("Cascadia Code").TextColor(colMuted2).NoWrap()
		})
		barFill(c, pct/100, colAmber.Mix(colTermBg, 0.3), 5)
	})
}

type processGroup struct {
	name  string
	count int
	rss   uint64
	cpu   float64
}

// groupProcesses merges processes of the same name: several postgres workers
// read as one row with their combined footprint, instead of repeating a name
// and hiding how much the service uses in total.
func groupProcesses(procs []monitorx.Process) []processGroup {
	index := make(map[string]int, len(procs))
	groups := make([]processGroup, 0, len(procs))
	for _, p := range procs {
		if i, ok := index[p.Name]; ok {
			groups[i].count++
			groups[i].rss += p.RSS
			groups[i].cpu += p.CPU
			continue
		}
		index[p.Name] = len(groups)
		groups = append(groups, processGroup{name: p.Name, count: 1, rss: p.RSS, cpu: p.CPU})
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].rss > groups[j].rss })
	return groups
}

func inspectorProcesses(c *ui.Context, t *ui.Theme, s monitorx.Sample) {
	inspectorCard(c, t, func() {
		inspectorCardHead(c, t, "进程", "内存 · CPU", iconCommand)
		if len(s.Processes) == 0 {
			ui.Text(c, "正在采集进程…").FontSize(10).TextColor(colMuted2)
			return
		}
		groups := groupProcesses(s.Processes)
		maxRSS := groups[0].rss
		if maxRSS == 0 {
			maxRSS = 1
		}
		for _, p := range groups {
			cpuColor := colMuted2
			switch {
			case p.cpu >= 90:
				cpuColor = colRed
			case p.cpu >= 50:
				cpuColor = colAmber
			}
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Width(72).Gap(3).AlignItems(ui.Center).Children(func() {
					ui.Text(c, shortLabel(p.name, 9)).FontSize(10.5).TextColor(colMuted).NoWrap()
					if p.count > 1 {
						ui.Text(c, fmt.Sprintf("×%d", p.count)).FontSize(8.5).TextColor(colMuted2).NoWrap()
					}
				})
				barFill(c, float64(p.rss)/float64(maxRSS), colCyan.Alpha(0.75), 3).Grow(1)
				ui.Text(c, humanSize(int64(p.rss))).FontSize(9.5).Font("Cascadia Code").
					TextColor(colMuted2).Width(48).TextAlign(ui.End)
				ui.Text(c, fmt.Sprintf("%.1f%%", p.cpu)).FontSize(9).Font("Cascadia Code").
					TextColor(cpuColor).Width(38).TextAlign(ui.End).NoWrap()
			})
		}
	})
}

// mountLabel keeps the end of a long mount path, where the distinguishing
// part lives: /var/lib/containerd reads as …/containerd, not /var/lib….
func mountLabel(mount string, max int) string {
	if len([]rune(mount)) <= max {
		return mount
	}
	trimmed := strings.TrimRight(mount, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		return shortLabel(mount, max)
	}
	// Keep as many trailing segments as fit: …/abc/merged tells two container
	// layers apart where …/merged alone would not.
	best := ""
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := "…/" + strings.Join(parts[i:], "/")
		if len([]rune(candidate)) > max {
			break
		}
		best = candidate
	}
	if best != "" {
		return best
	}
	last := []rune(parts[len(parts)-1])
	if room := max - 2; room >= 5 && len(last) > room {
		head := (room - 1) / 2
		back := room - 1 - head
		return "…/" + string(last[:head]) + "…" + string(last[len(last)-back:])
	}
	return shortLabel(mount, max)
}

// maxDiskRows keeps the card short; the rest wait behind the expander.
const maxDiskRows = 8

func (a *App) inspectorDisks(c *ui.Context, t *ui.Theme, s monitorx.Sample, termID int64) {
	inspectorCard(c, t, func() {
		if len(s.Disks) > 0 {
			inspectorCardHead(c, t, "磁盘", "已用 / 总量", iconServer)
			disks := append([]monitorx.Disk(nil), s.Disks...)
			// Real filesystems lead; tmpfs and container layers stay visible
			// below, quieter, so the card is fuller without burying the disks
			// that matter.
			sort.SliceStable(disks, func(i, j int) bool { return !disks[i].Pseudo && disks[j].Pseudo })
			shown := disks
			if !a.diskMore[termID] && len(shown) > maxDiskRows {
				shown = shown[:maxDiskRows]
			}
			for _, d := range shown {
				color := colCyan
				if d.Pseudo {
					color = colMuted2.Alpha(0.4)
				} else {
					switch pct := percent(d.Used, d.Total); {
					case pct >= 90:
						color = colRed
					case pct >= 75:
						color = colAmber
					}
				}
				tip := d.Mount
				if d.Source != "" {
					tip += " · " + d.Source
				}
				diskRow(c, t, mountLabel(d.Mount, 12), d.Used, d.Total, color, d.Pseudo).Tooltip(tip)
			}
			if len(s.Disks) > maxDiskRows {
				label := fmt.Sprintf("显示全部 %d 个挂载点", len(s.Disks))
				icon := iconChevron
				if a.diskMore[termID] {
					label = "收起挂载点"
					icon = iconChevronUp
				}
				more := ui.ButtonBase(c.Key(fmt.Sprintf("disks-more-%d", termID))).
					Height(20).Radius(5).Gap(4).AlignItems(ui.Center)
				if more.Hovered() {
					more.Background(colPanel2.Alpha(0.6))
				}
				more.Children(func() {
					iconEl(c, icon, 10, colMuted2)
					ui.Text(c, label).FontSize(8.6).
						TextColor(condColor(more.Hovered(), colText2, colMuted2)).NoWrap()
				})
				if more.Clicked() {
					a.diskMore[termID] = !a.diskMore[termID]
				}
			}
			return
		}
		inspectorCardHead(c, t, "磁盘", fmt.Sprintf("%.0f%% · %s", percent(s.DiskUsed, s.DiskTotal), humanSize(int64(s.DiskTotal))), iconServer)
		diskRow(c, t, "/", s.DiskUsed, s.DiskTotal, colCyan, false)
	})
}

func diskRow(c *ui.Context, t *ui.Theme, label string, used, total uint64, color ui.Color, dim bool) ui.Element {
	pct := percent(used, total)
	labelColor := colText
	if dim {
		labelColor = colMuted2
	}
	return ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(9).Font("Cascadia Code").TextColor(labelColor).Width(68).NoWrap()
		barFill(c, pct/100, color, 3).Grow(1)
		ui.Text(c, fmt.Sprintf("%s / %s", humanSize(int64(used)), humanSize(int64(total)))).
			FontSize(8.4).Font("Cascadia Code").TextColor(colMuted2).
			Width(100).TextAlign(ui.End).NoWrap()
	})
}

func osTag(osName string) string {
	osName = strings.TrimSpace(osName)
	if osName == "" {
		return ""
	}
	fields := strings.Fields(osName)
	name := fields[0]
	for _, f := range fields[1:] {
		if f[0] < '0' || f[0] > '9' {
			continue
		}
		ver := f
		if parts := strings.Split(ver, "."); len(parts) > 2 {
			ver = parts[0] + "." + parts[1]
		}
		return shortLabel(name+" "+ver, 16)
	}
	return shortLabel(name, 16)
}

func formatUptime(sec uint64) string {
	if sec == 0 {
		return ""
	}
	days := sec / 86400
	hours := (sec % 86400) / 3600
	if days > 0 {
		return fmt.Sprintf("%d 天 %d 小时", days, hours)
	}
	mins := (sec % 3600) / 60
	return fmt.Sprintf("%d 小时 %d 分", hours, mins)
}
