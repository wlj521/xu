package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

const githubURL = "https://github.com/wlj521/xu"

type appSettings struct {
	FontFamily          string
	UIFontFamily        string
	FontSize            int
	ScrollbackMB        int
	Theme               int         // 0 follows the system, 1 dark, 2 light
	Accent              int         // 0 blue, 1 mint, 2 violet, 3 orange, 4 rose, 5 emerald, 6 gold, 7 indigo
	TerminalScheme      string      // Ghostty scheme name; empty follows the app theme
	CopyOnSelect        bool        // selection copies to the clipboard
	FindHighlight       bool        // terminal search highlights matches
	AutoReconnect       bool        // reconnects dropped sessions
	RestoreWorkspace    bool        // reopens the previous server tabs
	TransferConcurrency int         // concurrent transfer tasks
	TransferConflict    int         // 0 overwrite, 1 skip, 2 rename
	EditorWrap          bool        // soft-wrap long lines in the built-in editor
	MonitorAlerts       bool        // threshold alerts for connected servers
	MonitorDisconnect   bool        // notify when a connected server drops
	MonitorDesktop      bool        // desktop notifications while Xu is unfocused
	MonitorCPU          int         // CPU alert percentage
	MonitorMemory       int         // memory alert percentage
	MonitorDisk         int         // disk alert percentage
	MonitorLatency      int         // SSH round-trip alert in milliseconds
	LogHighlight        bool        // colorize log lines in SSH terminals
	LogAnchorOnly       bool        // only colorize lines that look like logs
	LogRules            []logRule   // log highlighting rules, in priority order
	LogFormats          []logFormat // user-defined ways to recognize a log line
}

func defaultSettings() appSettings {
	return appSettings{
		UIFontFamily: defaultUIFontFamily(),
		FontSize:     13, ScrollbackMB: 10, Theme: 1,
		Accent: defaultAccent, CopyOnSelect: true, FindHighlight: true, AutoReconnect: true,
		RestoreWorkspace:    true,
		TransferConcurrency: 2, TransferConflict: int(transferConflictOverwrite),
		EditorWrap:        true,
		MonitorAlerts:     true,
		MonitorDisconnect: true,
		MonitorDesktop:    true,
		MonitorCPU:        90,
		MonitorMemory:     90,
		MonitorDisk:       90,
		MonitorLatency:    500,
		LogHighlight:      true, LogAnchorOnly: true, LogRules: defaultLogRules(),
	}
}

// schemePickerState is the terminal color scheme picker: the names Ghostty
// offers, the themes loaded so far, and the list's filter and place.
type schemePickerState struct {
	names []string
	cache map[string]*terminal.Theme
	query string
	sel   int
	list  ui.ListState
}

func (a *App) ensureSchemes() *schemePickerState {
	if a.schemes == nil {
		a.schemes = &schemePickerState{cache: map[string]*terminal.Theme{}}
	}
	if a.schemes.cache == nil {
		a.schemes.cache = map[string]*terminal.Theme{}
	}
	return a.schemes
}

// reloadSchemes rescans the built-in list and the user's theme directory.
func (a *App) reloadSchemes() {
	s := a.ensureSchemes()
	s.names = terminal.GhosttyThemes()
	s.cache = map[string]*terminal.Theme{}
}

func (a *App) schemeTheme(name string) (*terminal.Theme, bool) {
	if name == "" {
		return nil, false
	}
	s := a.ensureSchemes()
	if th, ok := s.cache[name]; ok {
		return th, true
	}
	th, err := terminal.GhosttyTheme(name)
	if err != nil {
		return nil, false
	}
	s.cache[name] = th
	return th, true
}

func (a *App) openSettings() {
	if a.finding {
		a.closeFind()
	}
	a.settingsOpen = true
	a.formOpen = false
	a.searchOpen = false
	a.settingsErr = ""
	a.settingsInvalid = false
	a.settingsStatus = ""
	a.settingsFontPick = fontChoiceForFamily(a.settings.FontFamily)
	a.settingsUIFontPick = uiFontChoiceForFamily(a.settings.UIFontFamily)
	a.settingsFontSizeF = float64(a.settings.FontSize)
	a.settingsScrollPick = fmt.Sprintf("%d MB", a.settings.ScrollbackMB)
	a.refreshKnownHosts()
	a.reloadSchemes()
	a.schemes.query = ""
	a.schemes.list.ScrollTo(0, ui.Start)
	if name := a.settings.TerminalScheme; name != "" {
		for i, candidate := range a.schemes.names {
			if candidate == name {
				a.schemes.list.ScrollTo(i+1, ui.Center)
				break
			}
		}
	}
}

func (a *App) closeSettings() {
	a.settingsOpen = false
	a.knownHostsOpen = false
	a.logRulesOpen = false
}

func (a *App) settingsModal(c *ui.Context, t *ui.Theme) {
	shade := ui.Hex("#000000").Alpha(0.58)
	if !a.uiDark() {
		shade = ui.Hex("#0f172a").Alpha(0.3)
	}
	sections := []struct {
		label string
		icon  *ui.SVG
	}{
		{"外观", iconSun},
		{"终端", iconTerm},
		{"配色", iconPalette},
		{"连接", iconLink},
		{"快捷键", iconCommand},
		{"关于", iconHelp},
	}
	titles := []string{"外观", "终端", "配色", "连接", "快捷键", "关于"}
	subtitles := []string{
		"深色与浅色拥有独立的表面层级与终端配色，切换会立即生效。",
		"字号与字体立即作用于已打开的终端，回滚缓冲对新会话生效。",
		"内置 Ghostty 配色，可搜索、预览并立即应用到已打开的终端。",
		"同一主机的终端、SFTP 与监控共用一个 SSH 连接；工作区可在启动时恢复。",
		"常用操作的键盘快捷键。",
		"Xu 是一个不依赖 WebView 的原生 SSH 工作台。",
	}
	section := a.settingsSection
	if section < 0 || section >= len(titles) {
		section = 0
	}

	dlgW, dlgH := fitDialog(c, 800, 580)
	ui.DialogBase(c, &a.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(shade)
		panel.Width(dlgW).Height(dlgH).Padding(0).Background(colPanel).
			Border(1, colLine2).Radius(14).
			Shadow(0, 26, 70, 0, ui.Hex("#000000").Alpha(0.42)).Children(func() {
			ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Width(220).FillHeight().Padding(24, 18, 20, 18).
					Background(colPanelTop).Radius(14, 0, 0, 14).
					BorderWidth(0, 1, 0, 0).BorderColor(colLine).Children(func() {
					ui.Column(c).FillWidth().Gap(3).Padding(0, 0, 20, 0).Children(func() {
						ui.Text(c, "设置").FontSize(18).FontWeight(650).TextColor(colText)
						ui.Text(c, "PREFERENCES").FontSize(8).FontWeight(650).
							LetterSpacing(1.3).TextColor(colMuted2)
					})

					ui.Column(c).FillWidth().Gap(4).Children(func() {
						for i, sectionItem := range sections {
							i, sectionItem := i, sectionItem
							active := section == i
							b := ui.ButtonBase(c.Key(fmt.Sprintf("settings-nav-%d", i))).
								FillWidth().Height(38).Padding(0, 12).Radius(8).
								Gap(9).AlignItems(ui.Center).Justify(ui.Start)
							if active {
								b.Background(colAccentSoft)
							} else if b.Hovered() {
								b.Background(colPanel2.Alpha(0.72))
							}
							b.Children(func() {
								iconEl(c, sectionItem.icon, 14, condColor(active, colCyan, colMuted))
								ui.Text(c, sectionItem.label).FontSize(11.8).
									FontWeight(condWeight(active, 600, 500)).
									TextColor(condColor(active, colText, colText2)).NoWrap()
							})
							if b.Clicked() {
								a.settingsSection = i
							}
						}
					})

					ui.Text(c, "").Grow(1)
					ui.Box(c).FillWidth().Height(1).Background(colLine).
						Margin(0, 0, 12, 0)
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Image(c, titleIcon).Size(24, 24).Fit(ui.Contain).Shrink(0)
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							ui.Text(c, "Xu "+mygo.App.Version()).FontSize(9.2).Font("Cascadia Code").
								TextColor(colText2)
							ui.Text(c, "修改即时生效").FontSize(8.2).TextColor(colMuted2)
						})
					})
				})

				ui.Column(c).Grow(1).FillHeight().Padding(24, 24, 20, 24).Gap(16).Children(func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
						ui.Column(c).Grow(1).Gap(5).Children(func() {
							ui.Text(c, titles[section]).FontSize(18).FontWeight(650).TextColor(colText)
							ui.Text(c, subtitles[section]).FontSize(11).TextColor(colMuted).
								LineHeight(1.55)
						})
						close := ui.ButtonBase(c.Key("settings-modal-close")).Size(26, 26).
							Radius(7).Center().Tooltip("关闭").Label("关闭")
						if close.Hovered() {
							close.Background(colPanel2)
						}
						close.Children(func() { iconEl(c, iconClose, 13, colMuted) })
						if close.Clicked() {
							a.closeSettings()
						}
					})

					if section == 2 {
						a.settingsScheme(c, t)
					} else {
						ui.Scroll(c).Grow(1).Children(func() {
							ui.Column(c).FillWidth().Gap(6).Padding(0, 16, 12, 0).Children(func() {
								ui.Column(c).FillWidth().Children(func() {
									switch section {
									case 1:
										a.settingsTerminal(c, t)
									case 3:
										a.settingsConnection(c, t)
									case 4:
										a.settingsShortcuts(c, t)
									case 5:
										a.settingsAbout(c, t)
									default:
										a.settingsAppearance(c, t)
									}
								})
							})
						})
					}
					if a.settingsErr != "" {
						ui.Box(c).FillWidth().Padding(9, 10).Radius(7).
							Background(colRed.Alpha(0.07)).Border(1, colRed.Alpha(0.2)).Children(func() {
							ui.Text(c, a.settingsErr).FontSize(10).TextColor(colRed).LineHeight(1.45)
						})
					}
				})
			})
		})
	})
}

func (a *App) settingsView(c *ui.Context, t *ui.Theme) {
	subtitles := []string{
		"主题与面板布局",
		"字体、字号与回滚缓冲",
		"终端配色、预览与主题文件",
		"连接保活、认证、主机密钥与工作区",
		"常用操作的键盘快捷键",
		"版本、数据目录与项目信息",
	}
	sub := "外观、终端与连接行为"
	if a.settingsSection >= 0 && a.settingsSection < len(subtitles) {
		sub = subtitles[a.settingsSection]
	}

	ui.Column(c).Grow(1).Fill().Padding(24, 28, 20, 28).Gap(16).Children(func() {
		pageHeader(c, t, iconGear, "设置", sub, func() {
			if ghostAction(c, t, "settings-close-top", "关闭", nil).Clicked() {
				a.closeSettings()
			}
		})

		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Width(680).Padding(0, 16, 0, 0).Gap(14).Children(func() {
				switch a.settingsSection {
				case 1:
					a.settingsTerminal(c, t)
				case 2:
					ui.Column(c).Height(440).Children(func() { a.settingsScheme(c, t) })
				case 3:
					a.settingsConnection(c, t)
				case 4:
					a.settingsShortcuts(c, t)
				case 5:
					a.settingsAbout(c, t)
				default:
					a.settingsAppearance(c, t)
				}
			})
		})
	})
}

func (a *App) settingsAppearance(c *ui.Context, t *ui.Theme) {
	settingsGroup(c, "主题", true, func() {
		ui.Row(c).Gap(8).Children(func() {
			a.themeChoiceCard(c, t, "set-theme-dark", "深色", 1, "dark")
			a.themeChoiceCard(c, t, "set-theme-light", "浅色", 2, "light")
			a.themeChoiceCard(c, t, "set-theme-system", "跟随系统", 0, "system")
		})
	})

	settingsGroup(c, "字体", false, func() {
		settingsRow(c, "界面字体", "用于面板、对话框与文件列表等界面文字；选择后立即生效。", func() {
			pick := ui.Combobox(c, &a.settingsUIFontPick, interfaceFontChoices(a.settings.UIFontFamily)).
				Width(250).Height(31).Label("界面字体")
			if pick.Changed() {
				a.settings.UIFontFamily = uiFontFamilyForChoice(a.settingsUIFontPick)
			}
		})
	})

	settingsGroup(c, "强调色", false, func() {
		settingsRow(c, "界面强调色", "用于选中态、图表、终端光标与主按钮。", func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				for _, choice := range accentChoices {
					a.accentSwatch(c, choice.index, choice.label)
				}
			})
		})
	})

	settingsGroup(c, "布局", false, func() {
		settingsRow(c, "桌面布局", "左侧栏是服务器监控；打开的会话与新标签页集中在顶部标签栏，文件、传输、隧道与命令在底部面板。", nil)
		settingsNote(c, iconActivity, "服务器监控与底部文件面板各自带收起按钮，收起后会保留一个可点击的展开入口，不占用顶部操作区。")
	})
}

func (a *App) accentSwatch(c *ui.Context, index int, label string) {
	accent, _, _, _, _, _ := accentPalette(a.uiDark(), index)
	active := a.settings.Accent == index
	b := ui.ButtonBase(c.Key(fmt.Sprintf("accent-%d", index))).Size(24, 24).Radius(7).
		Background(accent).Tooltip(label).Label(label)
	if active {
		b.Border(2, colText)
	} else {
		b.Border(2, ui.Transparent)
	}
	if b.Hovered() {
		b.Border(2, colLine2)
	}
	if b.Clicked() {
		a.setAccent(index)
	}
}

func (a *App) themeChoiceCard(c *ui.Context, t *ui.Theme, key, label string, mode int, kind string) {
	active := a.settings.Theme == mode
	b := ui.ButtonBase(c.Key(key)).Width(164).Height(88).Padding(0).Radius(9).
		Border(1, condColor(active, colAccentLine, colLine)).Background(colPanel2)
	if active {
		b.Background(colAccentSoft)
	} else if b.Hovered() {
		b.BorderColor(colLine2)
	}
	b.Children(func() {
		ui.Column(c).Width(164).Children(func() {
			thumb := ui.Box(c).Width(150).Height(52).Margin(6, 6, 2, 6).Radius(6).
				Border(1, colLine)
			if kind == "system" {
				thumb.Draw(func(p *ui.Painter, r ui.Rect) {
					half := r.W / 2
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: half, H: r.H}, ui.Hex("#1E1F22"), 1)
					p.Fill(ui.Rect{X: r.X + half, Y: r.Y, W: r.W - half, H: r.H}, ui.Hex("#FFFFFF"), 1)
				})
			} else if kind == "dark" {
				thumb.Background(ui.Hex("#1E1F22")).Children(func() {
					ui.Column(c).Padding(6).Gap(3).Children(func() {
						ui.Box(c).FillWidth().Height(8).Radius(2).Background(ui.Hex("#26282C"))
						ui.Box(c).FillWidth().Height(8).Radius(2).Background(ui.Hex("#2B2D30"))
						ui.Box(c).Width(48).Height(8).Radius(2).Background(ui.Hex("#4D8DFF"))
					})
				})
			} else {
				thumb.Background(ui.Hex("#FFFFFF")).Children(func() {
					ui.Column(c).Padding(6).Gap(3).Children(func() {
						ui.Box(c).FillWidth().Height(8).Radius(2).Background(ui.Hex("#F2F3F5"))
						ui.Box(c).FillWidth().Height(8).Radius(2).Background(ui.Hex("#E1E3E6"))
						ui.Box(c).Width(48).Height(8).Radius(2).Background(ui.Hex("#9CB7E5"))
					})
				})
			}
			ui.Row(c).Height(24).Padding(0, 8).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(11.5).FontWeight(condWeight(active, 600, 500)).
					TextColor(condColor(active, colText, colText2))
				ui.Text(c, "").Grow(1)
				if active {
					iconEl(c, iconCheck, 11, colCyan)
				}
			})
		})
	})
	if b.Clicked() && a.settings.Theme != mode {
		a.setThemeMode(mode)
	}
}

func (a *App) settingsTerminal(c *ui.Context, t *ui.Theme) {
	settingsGroup(c, "显示", true, func() {
		settingsRow(c, "字号", "终端等宽字体的显示大小。", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				slider := ui.StepSlider(c, &a.settingsFontSizeF, 11, 18, 0.5).Width(150)
				if slider.Changed() {
					a.settingsFontSize = strconv.Itoa(int(a.settingsFontSizeF + 0.5))
					a.settings.FontSize = int(a.settingsFontSizeF + 0.5)
					a.applyTermSettings()
				}
				ui.Text(c, fmt.Sprintf("%.1f px", a.settingsFontSizeF)).FontSize(10.5).
					Font("Cascadia Code").TextColor(colText2).Width(48).TextAlign(ui.End)
			})
		})
		settingsRow(c, "字体", "仅显示已安装的等宽字体，选择后立即应用。", func() {
			pick := ui.Combobox(c, &a.settingsFontPick, terminalFontChoices(a.settings.FontFamily)).
				Width(250).Height(31).Label("终端字体")
			if pick.Changed() {
				a.settings.FontFamily = fontFamilyForChoice(a.settingsFontPick)
				a.applyTermSettings()
			}
		})
	})

	settingsGroup(c, "缓冲", false, func() {
		settingsRow(c, "回滚缓冲", "每个终端保留的输出上限。", func() {
			sel := ui.Select(c, &a.settingsScrollPick, []string{"10 MB", "20 MB", "50 MB"}).Width(120)
			if sel.Changed() {
				a.settingsScrollback = strings.TrimSuffix(a.settingsScrollPick, " MB")
			}
		})
	})

	settingsGroup(c, "行为", false, func() {
		settingsRow(c, "选中即复制", "选择文本后立即写入剪贴板。", func() {
			if ui.Switch(c, &a.settings.CopyOnSelect).Changed() {
				a.applyTermSettings()
			}
		})
		settingsRow(c, "查找高亮", "终端内搜索的命中项使用强调色。", func() {
			if ui.Switch(c, &a.settings.FindHighlight).Changed() {
				a.applyTermSettings()
			}
		})
	})

	a.settingsLogHighlight(c, t)
}

// settingsScheme is the terminal color scheme page: searchable built-in and
// user themes on the left, a preview and the user theme folder on the right.
func (a *App) settingsScheme(c *ui.Context, t *ui.Theme) {
	s := a.ensureSchemes()
	rows := a.schemeRows()
	if len(rows) == 0 {
		rows = []string{""}
	}
	sel := 0
	if name := a.settings.TerminalScheme; name != "" {
		for i, row := range rows {
			if row == name {
				sel = i
				break
			}
		}
	}
	s.sel = sel
	s.list.Selected = &s.sel
	s.list.Label = func(i int) string {
		if i < 0 || i >= len(rows) {
			return ""
		}
		if rows[i] == "" {
			return "Default"
		}
		return rows[i]
	}

	active := rows[sel]
	th := a.schemePreviewTheme(active)

	ui.Row(c).Grow(1).Gap(14).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(1).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &s.query).Grow(1).Height(32).FontSize(10.5).
					Placeholder("搜索配色名称")
				ui.Text(c, fmt.Sprintf("%d 套", len(s.names))).FontSize(9.4).
					Font("Cascadia Code").TextColor(colMuted2).Shrink(0)
			})

			ui.Column(c).Grow(1).Padding(4).Background(colPanel2).
				Border(1, colLine).Radius(9).Children(func() {
				list := ui.List(c.Key("scheme-list"), &s.list, len(rows)).Grow(1).
					Rows(func(row ui.ListRow) {
						a.schemeRow(row, rows[row.Index])
					})
				if list.Changed() && s.sel >= 0 && s.sel < len(rows) {
					a.applyScheme(rows[s.sel])
				}
			})
		})

		ui.Column(c).Width(206).Gap(7).Children(func() {
			ui.Text(c, "预览").FontSize(10.5).FontWeight(620).TextColor(colText2)
			a.schemePreview(c, th)

			title := "Default · 跟随外观"
			if active != "" {
				title = active
			}
			ui.Text(c, title).FontSize(10.8).FontWeight(600).TextColor(colText).NoWrap()
			ui.Text(c, fmt.Sprintf("共 %d 套 · 内置 Ghostty 配色", len(s.names))).
				FontSize(9.2).TextColor(colMuted2)
			if active != "" && colorIsDark(th.Background) != a.uiDark() {
				ui.Text(c, "该配色与界面明暗相反，仅作用于终端区域。").
					FontSize(9).TextColor(colAmber).LineHeight(1.5)
			}

			ui.Text(c, "支持 Ghostty 主题文件，文件名即配色名。").
				FontSize(8.6).TextColor(colMuted2).LineHeight(1.45)
			ui.Text(c, "").Grow(1)
			if ghostAction(c, t, "scheme-folder", "主题文件夹", iconFolder).Clicked() {
				a.openThemeFolder()
			}
			if ghostAction(c, t, "scheme-reload", "重新加载", iconRefresh).Clicked() {
				a.reloadSchemes()
				a.applyTermSettings()
				a.status = "配色列表已重新加载"
			}
		})
	})
}

// schemeRows is the picker's rows: Default, then the active scheme when a
// filter hides it, then the matching names.
func (a *App) schemeRows() []string {
	s := a.ensureSchemes()
	q := strings.ToLower(strings.TrimSpace(s.query))
	rows := make([]string, 0, len(s.names)+2)
	rows = append(rows, "")
	seen := map[string]bool{"": true}
	if cur := a.settings.TerminalScheme; cur != "" {
		present := false
		for _, name := range s.names {
			if name == cur {
				present = true
				break
			}
		}
		if !present || (q != "" && !strings.Contains(strings.ToLower(cur), q)) {
			// Keep the active scheme visible, and reachable, even when its
			// file is gone or the filter hides its name.
			rows = append(rows, cur)
			seen[cur] = true
		}
	}
	for _, name := range s.names {
		if seen[name] {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(name), q) {
			continue
		}
		rows = append(rows, name)
		seen[name] = true
	}
	return rows
}

func (a *App) schemeRow(row ui.ListRow, name string) {
	c := row.Context
	selected := row.Selected()
	// The right padding keeps the swatches and check mark clear of the
	// list's scroll bar, which paints over the row at the edge.
	el := ui.Row(c).FillWidth().Height(31).Padding(0, 22, 0, 8).Gap(8).
		Radius(6).AlignItems(ui.Center)
	// An opaque row hides the list's accent choice; the bar and check mark
	// say which scheme is active without a full-width accent fill.
	if selected {
		el.Background(colPanelDeep).Border(1, colAccentLine)
	} else if el.Hovered() {
		el.Background(colCard)
	}
	th := a.schemePreviewTheme(name)
	el.Children(func() {
		bar := ui.Box(c).Width(2).Height(14).Radius(1).Shrink(0)
		if selected {
			bar.Background(colCyan)
		}
		ui.Box(c).Size(16, 16).Radius(4).Shrink(0).Background(th.Background).
			Border(1, colLine2).Center().Children(func() {
			ui.Text(c, "A").Font("Cascadia Code").FontSize(8).TextColor(th.Foreground)
		})
		label := name
		if label == "" {
			label = "Default"
		}
		ui.Text(c, label).FontSize(10.1).Grow(1).NoWrap().
			TextColor(condColor(selected, colText, colText2))
		for i := 1; i <= 6; i++ {
			ui.Box(c).Size(5, 9).Radius(2).Shrink(0).Background(th.Palette[i])
		}
		if selected {
			iconEl(c, iconCheck, 11, colCyan)
		}
	})
}

type schemePreviewPart struct {
	text  string
	color ui.Color
	bold  bool
}

func (a *App) schemePreview(c *ui.Context, th *terminal.Theme) {
	fg := th.Foreground
	line := func(parts ...schemePreviewPart) {
		ui.Row(c).Gap(0).AlignItems(ui.Center).Children(func() {
			for _, part := range parts {
				text := ui.Text(c, part.text).Font("Cascadia Code").FontSize(9).
					TextColor(part.color).NoWrap()
				if part.bold {
					text.FontWeight(700)
				}
			}
		})
	}
	ui.Column(c).FillWidth().Padding(10, 8).Gap(4).Background(th.Background).
		Border(1, colLine2).Radius(8).Children(func() {
		line(schemePreviewPart{"root@xu", th.Palette[2], false},
			schemePreviewPart{":", fg, false},
			schemePreviewPart{"~", th.Palette[4], false},
			schemePreviewPart{"$ ls -la", fg, false})
		line(schemePreviewPart{"drwxr-xr-x", th.Palette[6], false},
			schemePreviewPart{"  2 xu xu 4.0K .config", fg, false})
		line(schemePreviewPart{"13:21:05", th.Palette[8], false},
			schemePreviewPart{" INFO ", th.Palette[2], false},
			schemePreviewPart{"started in 812ms", fg, false})
		line(schemePreviewPart{"13:21:06", th.Palette[8], false},
			schemePreviewPart{" WARN ", th.Palette[3], false},
			schemePreviewPart{"slow query 1.2s", fg, false})
		line(schemePreviewPart{"13:21:07", th.Palette[8], false},
			schemePreviewPart{" ERROR ", th.Palette[1], true},
			schemePreviewPart{"connection reset", fg, false})
		ui.Row(c).FillWidth().Gap(2).Padding(0, 1).Children(func() {
			for i := 0; i < 16; i++ {
				ui.Box(c).Size(9, 9).Radius(2).Background(th.Palette[i])
			}
		})
	})
}

func (a *App) schemePreviewTheme(name string) *terminal.Theme {
	if name != "" {
		if th, ok := a.schemeTheme(name); ok {
			return th
		}
	}
	return a.defaultSchemeTheme()
}

func (a *App) defaultSchemeTheme() *terminal.Theme {
	light, dark := a.defaultTermThemes()
	if a.uiDark() {
		return dark
	}
	return light
}

func (a *App) applyScheme(name string) {
	if name != "" {
		if _, ok := a.schemeTheme(name); !ok {
			a.status = "无法读取配色 " + name
			return
		}
	}
	if a.settings.TerminalScheme == name {
		return
	}
	a.settings.TerminalScheme = name
	a.applyTermSettings()
	if name == "" {
		a.status = "已恢复默认配色"
	} else {
		a.status = "配色已切换为 " + name
	}
}

func (a *App) openThemeFolder() {
	dir := ghosttyThemeDir()
	if dir == "" {
		a.status = "无法定位用户主题文件夹"
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.status = "无法创建主题文件夹: " + err.Error()
		return
	}
	if err := exec.Command("explorer.exe", dir).Start(); err != nil {
		a.status = "无法打开主题文件夹: " + err.Error()
	}
}

// ghosttyThemeDir is where mygo reads the user's Ghostty themes, as Ghostty
// finds them too: XDG_CONFIG_HOME, else LOCALAPPDATA on Windows.
func ghosttyThemeDir() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "ghostty", "themes")
	}
	if runtime.GOOS == "windows" {
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			return filepath.Join(dir, "ghostty", "themes")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "ghostty", "themes")
}

func (a *App) settingsConnection(c *ui.Context, t *ui.Theme) {
	settingsGroup(c, "保持与重连", true, func() {
		settingsKV(c, "心跳保活", "每 30 秒")
		settingsKV(c, "握手超时", "15 秒")
		settingsKV(c, "空闲回收", "5 分钟")
		settingsKV(c, "重连策略", "指数退避 · 最多 3 次")
		settingsRow(c, "断线自动重连", "网络恢复后自动恢复终端与 SFTP 会话。", func() {
			ui.Switch(c, &a.settings.AutoReconnect)
		})
		settingsRow(c, "恢复上次工作区", "启动时只恢复标签顺序，不会自动建立 SSH 连接；点击标签内的「连接」后才拨号并启动自动转发。", func() {
			ui.Switch(c, &a.settings.RestoreWorkspace)
		})
	})

	settingsGroup(c, "安全", false, func() {
		settingsKV(c, "密码保存", "系统钥匙串")
		settingsKV(c, "数据库明文", "不保存")
		settingsRow(c, "主机密钥", fmt.Sprintf("%d 个已保存；可查看完整指纹或删除，删除后下次连接会重新核对。", len(a.knownHosts)), func() {
			if ghostAction(c, t, "settings-known-hosts", "管理", iconShield).Clicked() {
				a.openKnownHosts()
			}
		})
		settingsNote(c, iconShield, "私钥可选择任意路径；加密私钥的口令只停留在内存中，不写入数据库或日志。")
	})

	settingsGroup(c, "文件传输", false, func() {
		settingsRow(c, "并发任务", "同时执行的传输任务数量；更高的并发会占用更多带宽。", func() {
			ui.Select(c, &a.transferLimitPick, transferConcurrencyOptions()).Width(110)
		})
		settingsRow(c, "同名文件", "目录上传或下载遇到相同文件时使用该策略。", func() {
			ui.Select(c, &a.transferConflictPick, []string{"覆盖", "跳过", "重命名"}).Width(110)
		})
		settingsKV(c, "历史保留", "最近 7 天")
	})

	settingsGroup(c, "监控告警", false, func() {
		settingsRow(c, "阈值告警", "CPU、内存、磁盘或 SSH 延迟超过阈值时提醒；持续超限不会重复通知。", func() {
			ui.Switch(c, &a.settings.MonitorAlerts)
		})
		settingsRow(c, "断线提醒", "已连接的服务器断开时显示一次提醒，重连后自动恢复。", func() {
			ui.Switch(c, &a.settings.MonitorDisconnect)
		})
		settingsRow(c, "桌面通知", "Xu 在后台时发送系统通知；窗口在前台时使用应用内提示。", func() {
			ui.Switch(c, &a.settings.MonitorDesktop)
		})
		settingsRow(c, "资源阈值", "CPU / 内存 / 磁盘使用率，范围 50–100%；默认 90%。", func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "CPU").FontSize(8.2).TextColor(colMuted2)
				ui.TextInput(c.Key("monitor-cpu"), &a.monitorCPUPick).Width(48).Height(28).
					Font("Cascadia Code").FontSize(9.5).MaxLength(5).Label("CPU 阈值")
				ui.Text(c, "%").FontSize(8.2).TextColor(colMuted2)
				ui.Text(c, "内存").FontSize(8.2).TextColor(colMuted2)
				ui.TextInput(c.Key("monitor-memory"), &a.monitorMemPick).Width(48).Height(28).
					Font("Cascadia Code").FontSize(9.5).MaxLength(5).Label("内存阈值")
				ui.Text(c, "%").FontSize(8.2).TextColor(colMuted2)
				ui.Text(c, "磁盘").FontSize(8.2).TextColor(colMuted2)
				ui.TextInput(c.Key("monitor-disk"), &a.monitorDiskPick).Width(48).Height(28).
					Font("Cascadia Code").FontSize(9.5).MaxLength(5).Label("磁盘阈值")
				ui.Text(c, "%").FontSize(8.2).TextColor(colMuted2)
			})
		})
		settingsRow(c, "延迟阈值", "通过 SSH keepalive 测得的往返时间，范围 50–5000 ms；默认 500 ms。", func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("monitor-latency"), &a.monitorLatencyPick).Width(56).Height(28).
					Font("Cascadia Code").FontSize(9.5).MaxLength(5).Label("延迟阈值")
				ui.Text(c, "ms").FontSize(8.2).TextColor(colMuted2)
			})
		})
		settingsNote(c, iconActivity, "超过阈值后需回落到阈值以下才会再次提醒，避免同一告警持续刷屏。")
	})

	settingsGroup(c, "备份与迁移", false, func() {
		settingsRow(c, "连接与设置备份", "导出连接、分组、快捷命令、转发和常规设置，不包含密码、私钥内容或 known_hosts。", func() {
			ui.Row(c).Gap(6).Children(func() {
				if ghostAction(c, t, "settings-backup-import", "导入…", iconDownload).Clicked() {
					a.openBackupImporter()
				}
				if ghostAction(c, t, "settings-backup-export", "导出…", iconUpload).Clicked() {
					a.exportBackup()
				}
			})
		})
		settingsNote(c, iconShield, "支持 Xu JSON 备份与标准 OpenSSH config；导入前可选择跳过、覆盖或重命名冲突连接。")
	})
}

func (a *App) settingsAbout(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Padding(12, 14).Gap(12).Radius(9).
		Background(colPanel2).Border(1, colLine).AlignItems(ui.Center).Children(func() {
		ui.Image(c, titleIcon).Size(38, 38).Fit(ui.Contain).Shrink(0)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "Xu "+mygo.App.Version()).FontSize(14.5).FontWeight(650).TextColor(colText)
			ui.Text(c, "SSH Workspace · mygo + Ghostty VT").FontSize(10.5).
				Font("Cascadia Code").TextColor(colMuted)
		})
	})

	settingsGroup(c, "数据", false, func() {
		settingsKV(c, "数据目录", "~/.xu")
		settingsKV(c, "会话数据库", "xu.db · SQLite")
		settingsKV(c, "终端引擎", "Ghostty VT")
	})

	settingsGroup(c, "项目", false, func() {
		settingsRow(c, "GitHub", "", func() {
			if iconButton(c, t, "settings-github", iconGitHub, "在浏览器打开 GitHub").Clicked() {
				if err := mygo.Shell.OpenExternal(githubURL); err != nil {
					a.settingsErr = "打开 GitHub 失败: " + err.Error()
				} else {
					a.settingsStatus = "已在浏览器打开 GitHub"
				}
			}
		})
	})

	settingsGroup(c, "更新", false, func() {
		settingsRow(c, "检查更新", "启动后每天自动检查一次；有新版本时会提示下载、安装并重启。", func() {
			if ghostAction(c, t, "settings-check-updates", "检查更新", iconRefresh).Clicked() {
				a.checkUpdates(true)
			}
		})
	})

}

// settingsShortcuts is the keyboard shortcut reference, kept out of the
// About page so neither section outgrows the dialog.
func (a *App) settingsShortcuts(c *ui.Context, t *ui.Theme) {
	pairs := [][2]string{
		{"新建连接", "Ctrl N"},
		{"本地终端", "Ctrl T"},
		{"新建标签页", "Ctrl Alt T"},
		{"连接管理器", "Ctrl Alt C"},
		{"终端查找", "Ctrl Shift F"},
		{"服务器监控", "Ctrl B"},
		{"服务器总览", "Ctrl Alt M"},
		{"底部面板", "Ctrl J"},
		{"全局搜索", "Ctrl K"},
		{"保存远程编辑", "Ctrl S"},
		{"设置", "Ctrl Alt S"},
	}
	for i := 0; i < len(pairs); i += 2 {
		i := i
		ui.Row(c).FillWidth().Gap(24).Children(func() {
			for j := 0; j < 2 && i+j < len(pairs); j++ {
				pair := pairs[i+j]
				ui.Row(c).Grow(1).AlignItems(ui.Center).Children(func() {
					ui.Text(c, pair[0]).FontSize(10.8).TextColor(colText2)
					ui.Text(c, "").Grow(1)
					ui.Box(c).Height(18).Padding(0, 6).Radius(4).Background(colPanel2).
						Border(1, colLine).Center().Children(func() {
						ui.Text(c, pair[1]).FontSize(9.2).Font("Cascadia Code").TextColor(colMuted2)
					})
				})
			}
			// An odd last row keeps the pair's key on the same right edge as
			// the rows above, instead of pushing it to the far side.
			if len(pairs)-i == 1 {
				ui.Box(c).Grow(1)
			}
		})
	}
}

func settingsGroup(c *ui.Context, label string, first bool, build func()) {
	top := float32(13)
	if first {
		top = 0
	}
	col := ui.Column(c).FillWidth().Padding(top, 0, 13, 0).Gap(9)
	if !first {
		col.BorderWidth(1, 0, 0, 0).BorderColor(colLine)
	}
	col.Children(func() {
		if label != "" {
			ui.Text(c, label).FontSize(9.5).FontWeight(650).LetterSpacing(0.8).TextColor(colMuted2)
		}
		build()
	})
}

func settingsRow(c *ui.Context, title, desc string, control func()) {
	ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(colText2)
			if desc != "" {
				ui.Text(c, desc).FontSize(10).TextColor(colMuted).LineHeight(1.55)
			}
		})
		if control != nil {
			control()
		}
	})
}

func settingsKV(c *ui.Context, key, value string) {
	ui.Row(c).FillWidth().Padding(6, 0).BorderWidth(0, 0, 1, 0).BorderColor(colLine).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, key).FontSize(10.8).TextColor(colMuted)
		ui.Text(c, "").Grow(1)
		ui.Text(c, value).FontSize(10.2).Font("Cascadia Code").TextColor(colText2)
	})
}

func settingsNote(c *ui.Context, icon *ui.SVG, text string) {
	ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(7).
		Background(colPanel2).Border(1, colLine).AlignItems(ui.Start).Children(func() {
		iconEl(c, icon, 11, colMuted)
		ui.Text(c, text).FontSize(10).TextColor(colMuted).LineHeight(1.55)
	})
}

func (a *App) settingsFooter(c *ui.Context, t *ui.Theme) {
	if a.settingsErr != "" {
		ui.Box(c).FillWidth().Padding(9, 11).Radius(6).
			Background(colRed.Alpha(0.07)).Border(1, colRed.Alpha(0.18)).Children(func() {
			ui.Text(c, a.settingsErr).FontSize(11).TextColor(colRed)
		})
	}
	if a.settingsStatus != "" {
		ui.Box(c).FillWidth().Padding(9, 11).Radius(6).
			Background(colGreen.Alpha(0.07)).Border(1, colGreen.Alpha(0.18)).Children(func() {
			ui.Text(c, a.settingsStatus).FontSize(11).TextColor(colGreen)
		})
	}
	ui.Row(c).Gap(8).Children(func() {
		if primaryAction(c, "settings-save", "保存设置", iconSave).Clicked() {
			a.saveSettings()
		}
		ui.Text(c, "修改会立即作用于此窗口。").
			FontSize(10.5).TextColor(colMuted2).NoWrap()
	})
}

func settingsCard(c *ui.Context, title, desc string, build func()) {
	ui.Column(c).FillWidth().Padding(18).Background(colPanel).
		Border(1, colLine).Radius(8).Gap(12).Children(func() {
		if title != "" {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(colText)
				if desc != "" {
					ui.Text(c, desc).FontSize(11).TextColor(colMuted2).LineHeight(1.5)
				}
			})
		}
		build()
	})
}

func (a *App) loadSettings() {
	a.settings = defaultSettings()
	a.settingsFontSize = strconv.Itoa(a.settings.FontSize)
	a.settingsScrollback = strconv.Itoa(a.settings.ScrollbackMB)

	if a.store == nil {
		return
	}
	values, err := a.store.Settings(a.ctx)
	if err != nil {
		return
	}

	if v := values["terminal.font.family"]; v != "" {
		a.settings.FontFamily = v
	}
	if v, ok := values["ui.font.family"]; ok {
		a.settings.UIFontFamily = strings.TrimSpace(v)
	}
	if v := values["terminal.font.size"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 8 && n <= 40 {
			a.settings.FontSize = n
		}
	}
	if v := values["terminal.scrollback_mb"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 100 {
			a.settings.ScrollbackMB = n
		}
	}
	if v := values["terminal.theme"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 2 {
			a.settings.Theme = n
		}
	}
	if v := values["terminal.scheme"]; v != "" {
		a.settings.TerminalScheme = v
	}
	if v := values["terminal.log_highlight"]; v != "" {
		a.loadLogHighlight(v)
	}
	if v := values["ui.accent"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(accentChoices) {
			a.settings.Accent = n
		}
	}
	if values["terminal.copy_on_select"] == "0" {
		a.settings.CopyOnSelect = false
	}
	if values["terminal.find_highlight"] == "0" {
		a.settings.FindHighlight = false
	}
	if values["connection.auto_reconnect"] == "0" {
		a.settings.AutoReconnect = false
	}
	if values["workspace.restore"] == "0" {
		a.settings.RestoreWorkspace = false
	}
	if v := values["transfer.concurrency"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 4 {
			a.settings.TransferConcurrency = n
		}
	}
	if v := values["transfer.conflict"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 2 {
			a.settings.TransferConflict = n
		}
	}
	if values["editor.soft_wrap"] == "0" {
		a.settings.EditorWrap = false
	}
	if values["connection.monitor_alerts"] == "0" {
		a.settings.MonitorAlerts = false
	}
	if values["connection.monitor_disconnect"] == "0" {
		a.settings.MonitorDisconnect = false
	}
	if values["connection.monitor_desktop"] == "0" {
		a.settings.MonitorDesktop = false
	}
	if v := values["connection.monitor_cpu"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= monitorPercentMin && n <= monitorPercentMax {
			a.settings.MonitorCPU = n
		}
	}
	if v := values["connection.monitor_memory"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= monitorPercentMin && n <= monitorPercentMax {
			a.settings.MonitorMemory = n
		}
	}
	if v := values["connection.monitor_disk"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= monitorPercentMin && n <= monitorPercentMax {
			a.settings.MonitorDisk = n
		}
	}
	if v := values["connection.monitor_latency"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= monitorLatencyMin && n <= monitorLatencyMax {
			a.settings.MonitorLatency = n
		}
	}

	a.settingsFontSize = strconv.Itoa(a.settings.FontSize)
	a.settingsScrollback = strconv.Itoa(a.settings.ScrollbackMB)
	a.settingsFontSizeF = float64(a.settings.FontSize)
	a.settingsScrollPick = fmt.Sprintf("%d MB", a.settings.ScrollbackMB)
	a.settingsFontPick = fontChoiceForFamily(a.settings.FontFamily)
	a.settingsUIFontPick = uiFontChoiceForFamily(a.settings.UIFontFamily)
	a.transferLimitPick = transferConcurrencyLabel(a.settings.TransferConcurrency)
	a.transferConflictPick = transferConflictLabel(transferConflict(a.settings.TransferConflict))
	a.monitorCPUPick = monitorPercentInput(a.settings.MonitorCPU)
	a.monitorMemPick = monitorPercentInput(a.settings.MonitorMemory)
	a.monitorDiskPick = monitorPercentInput(a.settings.MonitorDisk)
	a.monitorLatencyPick = monitorLatencyInput(a.settings.MonitorLatency)
	a.resetMonitorThresholdAlerts()
	if !a.settings.MonitorDisconnect {
		a.clearMonitorAlertKind(monitorAlertDisconnect)
	}
}

func (a *App) saveSettings() {
	a.settingsInvalid = false
	size, err := strconv.Atoi(strings.TrimSpace(a.settingsFontSize))
	if err != nil || size < 8 || size > 40 {
		a.settingsErr = "字号需在 8–40 之间"
		a.settingsInvalid = true
		return
	}
	scroll, err := strconv.Atoi(strings.TrimSpace(a.settingsScrollback))
	if err != nil || scroll < 1 || scroll > 100 {
		a.settingsErr = "回滚缓冲需在 1–100 MB 之间"
		a.settingsInvalid = true
		return
	}
	cpu, ok := monitorPercentValue(a.monitorCPUPick)
	if !ok {
		a.settingsErr = "CPU 阈值需为 50–100 的整数"
		a.settingsInvalid = true
		return
	}
	memory, ok := monitorPercentValue(a.monitorMemPick)
	if !ok {
		a.settingsErr = "内存阈值需为 50–100 的整数"
		a.settingsInvalid = true
		return
	}
	disk, ok := monitorPercentValue(a.monitorDiskPick)
	if !ok {
		a.settingsErr = "磁盘阈值需为 50–100 的整数"
		a.settingsInvalid = true
		return
	}
	latency, ok := monitorLatencyValue(a.monitorLatencyPick)
	if !ok {
		a.settingsErr = "延迟阈值需为 50–5000 的整数"
		a.settingsInvalid = true
		return
	}

	a.settings.FontFamily = strings.TrimSpace(a.settings.FontFamily)
	a.settings.UIFontFamily = uiFontFamilyForChoice(a.settingsUIFontPick)
	a.settings.FontSize = size
	a.settings.ScrollbackMB = scroll
	a.settings.TransferConcurrency = transferConcurrencyValue(a.transferLimitPick)
	a.settings.TransferConflict = int(transferConflictValue(a.transferConflictPick))
	oldMonitor := a.settings
	a.settings.MonitorCPU = cpu
	a.settings.MonitorMemory = memory
	a.settings.MonitorDisk = disk
	a.settings.MonitorLatency = latency
	a.monitorCPUPick = monitorPercentInput(cpu)
	a.monitorMemPick = monitorPercentInput(memory)
	a.monitorDiskPick = monitorPercentInput(disk)
	a.monitorLatencyPick = monitorLatencyInput(latency)
	if !a.settings.MonitorAlerts ||
		oldMonitor.MonitorCPU != a.settings.MonitorCPU ||
		oldMonitor.MonitorMemory != a.settings.MonitorMemory ||
		oldMonitor.MonitorDisk != a.settings.MonitorDisk ||
		oldMonitor.MonitorLatency != a.settings.MonitorLatency {
		a.resetMonitorThresholdAlerts()
	}
	if !a.settings.MonitorDisconnect {
		a.clearMonitorAlertKind(monitorAlertDisconnect)
	}

	if a.store != nil {
		values := map[string]string{
			"terminal.font.family":          a.settings.FontFamily,
			"ui.font.family":                a.settings.UIFontFamily,
			"terminal.font.size":            strconv.Itoa(size),
			"terminal.scrollback_mb":        strconv.Itoa(scroll),
			"terminal.theme":                strconv.Itoa(a.settings.Theme),
			"terminal.scheme":               a.settings.TerminalScheme,
			"terminal.log_highlight":        a.logHighlightValue(),
			"ui.accent":                     strconv.Itoa(a.settings.Accent),
			"terminal.copy_on_select":       boolText(a.settings.CopyOnSelect),
			"terminal.find_highlight":       boolText(a.settings.FindHighlight),
			"connection.auto_reconnect":     boolText(a.settings.AutoReconnect),
			"workspace.restore":             boolText(a.settings.RestoreWorkspace),
			"transfer.concurrency":          strconv.Itoa(a.settings.TransferConcurrency),
			"transfer.conflict":             strconv.Itoa(a.settings.TransferConflict),
			"editor.soft_wrap":              boolText(a.settings.EditorWrap),
			"connection.monitor_alerts":     boolText(a.settings.MonitorAlerts),
			"connection.monitor_disconnect": boolText(a.settings.MonitorDisconnect),
			"connection.monitor_desktop":    boolText(a.settings.MonitorDesktop),
			"connection.monitor_cpu":        strconv.Itoa(a.settings.MonitorCPU),
			"connection.monitor_memory":     strconv.Itoa(a.settings.MonitorMemory),
			"connection.monitor_disk":       strconv.Itoa(a.settings.MonitorDisk),
			"connection.monitor_latency":    strconv.Itoa(a.settings.MonitorLatency),
		}
		for key, value := range values {
			if err := a.store.SetSetting(a.ctx, key, value); err != nil {
				a.settingsErr = "保存失败: " + err.Error()
				return
			}
		}
		a.settingsStatus = "已保存"
	} else {
		a.settingsStatus = "已保存（仅本次运行，会话库未就绪）"
	}

	a.settingsErr = ""
	a.applyTermSettings()
	a.ApplyThemeSource()
	a.pumpTransfers()
}

func boolText(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func (a *App) termDisplay() termDisplay {
	// New terminals must see the palette of the current theme, even when the
	// app creates one before the first frame paints the interface.
	a.updatePalette(a.uiDark())
	size := a.settings.FontSize
	if size < 8 || size > 40 {
		size = 14
	}
	scroll := a.settings.ScrollbackMB
	if scroll < 1 || scroll > 100 {
		scroll = 10
	}
	light, dark := a.termThemes()
	return termDisplay{
		Font:         terminal.Font{Family: a.settings.FontFamily, Size: float32(size)},
		Scrollback:   scroll << 20,
		CopyOnSelect: a.settings.CopyOnSelect,
		Light:        light,
		Dark:         dark,
	}
}

func copyOnSelect(display termDisplay) terminal.CopyOnSelect {
	if display.CopyOnSelect {
		return terminal.CopyOnSelectClipboard
	}
	return terminal.CopyOnSelectNone
}

func (a *App) termThemes() (*terminal.Theme, *terminal.Theme) {
	if name := a.settings.TerminalScheme; name != "" {
		if th, ok := a.schemeTheme(name); ok {
			cp := *th
			if !a.settings.FindHighlight {
				cp.Search, cp.SearchSelected = cp.Background, cp.Background
			}
			return &cp, &cp
		}
	}
	return a.defaultTermThemes()
}

func (a *App) defaultTermThemes() (*terminal.Theme, *terminal.Theme) {
	light := terminal.LightTheme()
	light.Background = colTermBg
	light.Foreground = ui.Hex("#1E1F22")
	light.Cursor = colCyan
	light.CursorText = ui.Hex("#FFFFFF")
	light.Selection = ui.Hex("#CCE0FF")
	light.SelectionText = ui.Hex("#1E1F22")
	light.Search = ui.Hex("#FFD37A")
	light.SearchText = ui.Hex("#1E1F22")
	light.SearchSelected = ui.Hex("#FF9DA6")
	light.SearchSelectedText = ui.Hex("#1E1F22")
	light.Palette = [16]ui.Color{
		ui.Hex("#000000"), ui.Hex("#CD3131"), ui.Hex("#00BC00"), ui.Hex("#949800"),
		ui.Hex("#0451A5"), ui.Hex("#BC05BC"), ui.Hex("#0598BC"), ui.Hex("#555555"),
		ui.Hex("#666666"), ui.Hex("#CD3131"), ui.Hex("#14CE14"), ui.Hex("#B5BA00"),
		ui.Hex("#0451A5"), ui.Hex("#BC05BC"), ui.Hex("#0598BC"), ui.Hex("#A5A5A5"),
	}

	dark := terminal.DarkTheme()
	dark.Background = colTermBg
	dark.Foreground = ui.Hex("#BCBEC4")
	dark.Cursor = colCyan
	dark.CursorText = colAccentText
	dark.Selection = ui.Hex("#214283")
	dark.SelectionText = colText
	dark.Search = colAmber
	dark.SearchText = colInk
	dark.SearchSelected = colRed
	dark.SearchSelectedText = colInk
	dark.Palette = [16]ui.Color{
		ui.Hex("#000000"), ui.Hex("#CD3131"), ui.Hex("#0DBC79"), ui.Hex("#E5E510"),
		ui.Hex("#2472C8"), ui.Hex("#BC3FBC"), ui.Hex("#11A8CD"), ui.Hex("#E5E5E5"),
		ui.Hex("#666666"), ui.Hex("#F14C4C"), ui.Hex("#23D18B"), ui.Hex("#F5F543"),
		ui.Hex("#3B8EEA"), ui.Hex("#D670D6"), ui.Hex("#29B8DB"), ui.Hex("#F0F0F0"),
	}
	if !a.settings.FindHighlight {
		light.Search = light.Background
		light.SearchSelected = light.Background
		dark.Search = dark.Background
		dark.SearchSelected = dark.Background
	}

	switch a.settings.Theme {
	case 1:
		return dark, dark
	case 2:
		return light, light
	default:
		return light, dark
	}
}

func (a *App) applyTermSettings() {
	display := a.termDisplay()
	for _, ts := range a.terms {
		if ts.Term == nil {
			continue
		}
		ts.Term.SetFont(display.Font)
		ts.Term.SetTheme(display.Light, display.Dark)
		ts.Term.SetCopyOnSelect(copyOnSelect(display))
	}
	// The editor follows the terminal scheme and palette.
	a.refreshEditorWindow()
}
