package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	uploadFolderHistoryKey   = "upload.recent_dirs"
	uploadFolderHistoryLimit = 30
)

// uploadFolderEntry is one row in the picker: a subfolder to enter, or in
// file mode a file that can be chosen for upload.
type uploadFolderEntry struct {
	name string
	dir  bool
	mod  time.Time
	size int64
}

// uploadPlace is a one-click destination in the picker's left rail: a common
// Windows folder or a drive root.
type uploadPlace struct {
	name string
	path string
	kind string
}

// loadUploadFolderHistory restores the directories the user has uploaded,
// newest first. Bad or stale JSON only loses the history, never startup.
func (a *App) loadUploadFolderHistory(values map[string]string) {
	a.uploadFolderHistory = nil
	if values == nil {
		return
	}
	raw := values[uploadFolderHistoryKey]
	if raw == "" {
		return
	}
	var dirs []string
	if err := json.Unmarshal([]byte(raw), &dirs); err != nil {
		return
	}
	a.uploadFolderHistory = normalizeUploadFolderHistory(dirs)
}

func uploadFolderKey(p string) string {
	if os.PathSeparator == '\\' {
		return strings.ToLower(p)
	}
	return p
}

func normalizeUploadFolderHistory(dirs []string) []string {
	seen := make(map[string]bool, len(dirs))
	out := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		if !filepath.IsAbs(dir) {
			abs, err := filepath.Abs(dir)
			if err != nil {
				continue
			}
			dir = abs
		}
		dir = filepath.Clean(dir)
		key := uploadFolderKey(dir)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, dir)
		if len(out) == uploadFolderHistoryLimit {
			break
		}
	}
	return out
}

// rememberUploadFolder puts a chosen upload directory at the top of the
// history and stores it in the settings database for the next run.
func (a *App) rememberUploadFolder(dir string) {
	a.rememberUploadFolders(dir)
}

func (a *App) rememberUploadFolders(dirs ...string) {
	valid := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		if !filepath.IsAbs(dir) {
			abs, err := filepath.Abs(dir)
			if err != nil {
				continue
			}
			dir = abs
		}
		dir = filepath.Clean(dir)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		valid = append(valid, dir)
	}
	if len(valid) == 0 {
		return
	}

	merged := append(append([]string{}, valid...), a.uploadFolderHistory...)
	a.uploadFolderHistory = normalizeUploadFolderHistory(merged)
	a.saveUploadFolderHistory()
}

// removeUploadFolderHistory forgets one recorded upload folder, both in the
// open picker and in the settings database for the next run.
func (a *App) removeUploadFolderHistory(dir string) {
	key := uploadFolderKey(filepath.Clean(dir))
	kept := make([]string, 0, len(a.uploadFolderHistory))
	for _, entry := range a.uploadFolderHistory {
		if uploadFolderKey(filepath.Clean(entry)) == key {
			continue
		}
		kept = append(kept, entry)
	}
	a.uploadFolderHistory = kept
	a.saveUploadFolderHistory()
}

func (a *App) saveUploadFolderHistory() {
	if a.store == nil {
		return
	}
	data, err := json.Marshal(a.uploadFolderHistory)
	if err != nil {
		return
	}
	_ = a.store.SetSetting(a.ctx, uploadFolderHistoryKey, string(data))
}

// rememberUploadSources records the uploaded folders themselves, and the
// folder holding each uploaded file, so the history can jump back next time.
func (a *App) rememberUploadSources(paths []string) {
	dirs := make([]string, 0, len(paths))
	for _, local := range paths {
		info, err := os.Stat(local)
		if err != nil {
			continue
		}
		if info.IsDir() {
			dirs = append(dirs, local)
		} else {
			dirs = append(dirs, filepath.Dir(local))
		}
	}
	if len(dirs) > 0 {
		a.rememberUploadFolders(dirs...)
	}
}

func uploadFolderBase(dir string) string {
	base := filepath.Base(dir)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return dir
	}
	return base
}

func sameUploadFolder(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return uploadFolderKey(filepath.Clean(a)) == uploadFolderKey(filepath.Clean(b))
}

// normalizeUploadFolderPath turns typed text (including ~ and quoted paths)
// into the cleaned absolute path a directory picker can inspect.
func normalizeUploadFolderPath(raw, base string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if s == "" {
		return "", fmt.Errorf("请输入本机文件夹路径")
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		switch {
		case s == "~":
			s = home
		case strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`):
			s = filepath.Join(home, s[2:])
		}
	}
	if !filepath.IsAbs(s) && base != "" {
		s = filepath.Join(base, s)
	}
	abs, err := filepath.Abs(s)
	if err != nil {
		return "", fmt.Errorf("无效的文件夹路径: %s", raw)
	}
	return filepath.Clean(abs), nil
}

func (a *App) openUploadFolderDialog(b *fileBrowser) {
	a.openUploadDialog(b, false)
}

func (a *App) openUploadFilesDialog(b *fileBrowser) {
	a.openUploadDialog(b, true)
}

func (a *App) openUploadDialog(b *fileBrowser, chooseFiles bool) {
	a.fileErr = ""
	a.uploadFolderOpen = true
	a.uploadFolderBrowser = b
	a.uploadFolderDir = ""
	a.uploadFolderInput = ""
	a.uploadFolderEntries = nil
	a.uploadFolderChooseFiles = chooseFiles
	a.uploadFolderSelected = make(map[string]bool)
	a.uploadFolderErr = ""
	a.uploadFolderPathEdit = false
	a.uploadFolderPathPick = false
	a.uploadFolderPathWait = false
	a.uploadFolderPlaces = uploadQuickPlaces()
	a.uploadFolderDrives = uploadLocalDrives()

	// Open on the newest recorded folder that still exists, as FinalShell
	// does, and fall back to the home directory on first use.
	start := a.latestUploadFolder()
	if start == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			start = home
		}
	}
	if start == "" {
		if wd, err := os.Getwd(); err == nil && wd != "" {
			start = wd
		}
	}
	a.loadUploadFolder(start)
}

// latestUploadFolder is the newest recorded upload folder that still exists.
func (a *App) latestUploadFolder() string {
	for _, dir := range a.uploadFolderHistory {
		p, err := normalizeUploadFolderPath(dir, "")
		if err != nil {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return ""
}

func (a *App) closeUploadFolderDialog() {
	a.uploadFolderOpen = false
	a.uploadFolderBrowser = nil
	a.uploadFolderDir = ""
	a.uploadFolderInput = ""
	a.uploadFolderEntries = nil
	a.uploadFolderSelected = nil
	a.uploadFolderPlaces = nil
	a.uploadFolderDrives = nil
	a.uploadFolderPathEdit = false
	a.uploadFolderPathPick = false
	a.uploadFolderPathWait = false
	a.uploadFolderErr = ""
}

// loadUploadFolder navigates the right pane to a directory. A bad path leaves
// the current listing in place and keeps the reason in the dialog.
func (a *App) loadUploadFolder(raw string) {
	dir, err := normalizeUploadFolderPath(raw, a.uploadFolderDir)
	if err != nil {
		a.uploadFolderErr = err.Error()
		return
	}
	info, err := os.Stat(dir)
	if err != nil {
		a.uploadFolderErr = "无法打开文件夹: " + err.Error()
		return
	}
	if !info.IsDir() {
		a.uploadFolderErr = "这不是文件夹: " + dir
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		a.uploadFolderErr = "无法读取文件夹: " + err.Error()
		return
	}
	found := make([]uploadFolderEntry, 0, len(entries))
	for _, entry := range entries {
		// Uploads refuse symbolic links, so offer only real folders and files.
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			found = append(found, uploadFolderEntry{
				name: entry.Name(), dir: true, mod: info.ModTime(), size: info.Size(),
			})
		} else if a.uploadFolderChooseFiles {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			found = append(found, uploadFolderEntry{
				name: entry.Name(), mod: info.ModTime(), size: info.Size(),
			})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].dir != found[j].dir {
			return found[i].dir
		}
		li, lj := strings.ToLower(found[i].name), strings.ToLower(found[j].name)
		if li == lj {
			return found[i].name < found[j].name
		}
		return li < lj
	})

	// A listing in a new folder starts with no files chosen. Refreshing the
	// same folder keeps the choices, dropping any file that has gone away.
	if !sameUploadFolder(dir, a.uploadFolderDir) {
		a.uploadFolderSelected = make(map[string]bool)
	} else if a.uploadFolderSelected != nil {
		listed := make(map[string]bool, len(found))
		for _, entry := range found {
			if !entry.dir {
				listed[filepath.Join(dir, entry.name)] = true
			}
		}
		for path := range a.uploadFolderSelected {
			if !listed[path] {
				delete(a.uploadFolderSelected, path)
			}
		}
	}

	a.uploadFolderDir = dir
	a.uploadFolderInput = dir
	a.uploadFolderEntries = found
	a.uploadFolderPathEdit = false
	a.uploadFolderPathPick = false
	a.uploadFolderPathWait = false
	a.uploadFolderErr = ""
}

func (a *App) toggleUploadFile(path string) {
	if a.uploadFolderSelected == nil {
		a.uploadFolderSelected = make(map[string]bool)
	}
	if a.uploadFolderSelected[path] {
		delete(a.uploadFolderSelected, path)
	} else {
		a.uploadFolderSelected[path] = true
	}
	a.uploadFolderErr = ""
}

func (a *App) selectedUploadFiles() []string {
	chosen := make([]string, 0, len(a.uploadFolderSelected))
	for _, entry := range a.uploadFolderEntries {
		if entry.dir {
			continue
		}
		path := filepath.Join(a.uploadFolderDir, entry.name)
		if a.uploadFolderSelected[path] {
			chosen = append(chosen, path)
		}
	}
	return chosen
}

func (a *App) uploadFolderUp() {
	if a.uploadFolderDir == "" {
		return
	}
	parent := filepath.Dir(a.uploadFolderDir)
	if parent == a.uploadFolderDir {
		return
	}
	a.loadUploadFolder(parent)
}

func (a *App) confirmUploadFolder() {
	b := a.uploadFolderBrowser
	if b == nil || b.client == nil {
		a.uploadFolderErr = "需要 SSH 连接才能上传"
		return
	}
	if a.uploadFolderChooseFiles {
		files := a.selectedUploadFiles()
		if len(files) == 0 {
			a.uploadFolderErr = "请至少选择一个文件"
			return
		}
		a.closeUploadFolderDialog()
		a.uploadPathsTo(b, files, b.remoteDir)
		return
	}
	dir := a.uploadFolderDir
	if dir == "" {
		a.uploadFolderErr = "请选择一个文件夹"
		return
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		a.uploadFolderErr = "文件夹不存在或无法访问: " + dir
		return
	}

	a.closeUploadFolderDialog()
	a.uploadPathsTo(b, []string{dir}, b.remoteDir)
}

func (a *App) uploadFolderModal(c *ui.Context, t *ui.Theme) {
	if !a.uploadFolderOpen {
		return
	}
	if a.uploadFolderBrowser == nil {
		a.closeUploadFolderDialog()
		return
	}
	shade := ui.Hex("#000000").Alpha(0.58)
	if !a.uiDark() {
		shade = ui.Hex("#0f172a").Alpha(0.3)
	}
	w, h := fitDialog(c, 880, 600)
	panel := ui.DialogBase(c, &a.uploadFolderOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(shade)
		panel.Width(w).Height(h).Padding(0).Background(colPanel).
			Border(1, colLine2).Radius(12).
			Shadow(0, 26, 70, 0, ui.Hex("#000000").Alpha(0.42)).Children(func() {
			ui.Column(c).FillHeight().Children(func() {
				a.uploadFolderHeader(c, t)
				a.uploadFolderBody(c, t)
				a.uploadFolderFooter(c, t)
			})
		})
	})
	if panel.Dismissed() {
		a.closeUploadFolderDialog()
	}
}

func (a *App) uploadFolderHeader(c *ui.Context, t *ui.Theme) {
	target := ""
	if a.uploadFolderBrowser != nil {
		target = shortenMiddle(a.uploadFolderBrowser.remoteDir, 48)
	}
	title := "选择要上传的文件夹"
	kind := "本机文件夹"
	if a.uploadFolderChooseFiles {
		title = "选择要上传的文件"
		kind = "本机文件 · 可多选"
	}
	ui.Row(c).Height(52).Shrink(0).Padding(0, 18).Gap(11).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		ui.Box(c).Size(30, 30).Radius(8).
			Background(colCyan.Alpha(0.1)).Border(1, colCyan.Alpha(0.26)).Center().Children(func() {
			iconEl(c, iconUpload, 15, colCyan)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14.5).FontWeight(650)
			ui.Text(c, kind+" · 上传到远端 "+target).FontSize(9.5).
				TextColor(colMuted).NoWrap()
		})
		if iconButton(c, t, "upload-folder-close", iconClose, "关闭").Clicked() {
			a.closeUploadFolderDialog()
		}
	})
}

func (a *App) uploadFolderBody(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Children(func() {
		a.uploadFolderSidebar(c, t)
		a.uploadFolderBrowsePane(c, t)
	})
}

func (a *App) uploadFolderSidebar(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Width(236).FillHeight().Background(colTreeBg).
		BorderWidth(0, 1, 0, 0).BorderColor(colLine).Children(func() {
		ui.Scroll(c).Grow(1).Padding(7, 18, 7, 7).Gap(2).
			ScrollbarInsets(0, 4, 0, 0).ScrollbarStyle(uploadListScrollbarStyle()).
			Children(func() {
				if len(a.uploadFolderPlaces) > 0 {
					a.uploadFolderSideHeading(c, "快速访问", iconHome, 0)
					for i, place := range a.uploadFolderPlaces {
						a.uploadFolderPlaceRow(c, t, i, place)
					}
				}
				if len(a.uploadFolderDrives) > 0 {
					a.uploadFolderSideHeading(c, "此电脑", iconDesktop, 0)
					for i, drive := range a.uploadFolderDrives {
						a.uploadFolderPlaceRow(c, t, i, drive)
					}
				}
				a.uploadFolderSideDivider(c)
				a.uploadFolderSideHeading(c, "历史上传目录", iconHistory, len(a.uploadFolderHistory))
				if len(a.uploadFolderHistory) == 0 {
					ui.Column(c).FillWidth().Padding(8, 6).Gap(6).Children(func() {
						iconEl(c, iconHistory, 18, colMuted2)
						ui.Text(c, "还没有上传记录").FontSize(10).TextColor(colMuted)
						ui.Text(c, "上传过的本机文件夹会保存在这里，下次点一下就能回到该目录。").
							FontSize(8.8).TextColor(colMuted2).LineHeight(1.55)
					})
					return
				}
				for i, dir := range a.uploadFolderHistory {
					a.uploadFolderHistoryRow(c, t, i, dir)
				}
			})
	})
}

func (a *App) uploadFolderSideHeading(c *ui.Context, label string, icon *ui.SVG, count int) {
	ui.Row(c).Height(32).Shrink(0).Padding(0, 6).Gap(6).AlignItems(ui.Center).Children(func() {
		iconEl(c, icon, 11, colMuted2)
		ui.Text(c, label).FontSize(9).FontWeight(650).LetterSpacing(0.6).
			TextColor(colMuted).NoWrap()
		ui.Text(c, "").Grow(1)
		if count > 0 {
			ui.Text(c, fmt.Sprintf("%d", count)).FontSize(8.4).
				Font("Cascadia Code").TextColor(colMuted2).NoWrap()
		}
	})
}

func (a *App) uploadFolderSideDivider(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Background(colLine).MarginY(5).MarginX(4).Shrink(0)
}

func uploadPlaceIcon(kind string) *ui.SVG {
	switch kind {
	case "home":
		return iconHome
	case "desktop":
		return iconDesktop
	case "downloads":
		return iconDownload
	case "documents":
		return iconFileText
	case "pictures":
		return iconPicture
	case "drive":
		return iconDrive
	}
	return iconFolder
}

func (a *App) uploadFolderPlaceRow(c *ui.Context, t *ui.Theme, index int, place uploadPlace) {
	selected := sameUploadFolder(place.path, a.uploadFolderDir)
	row := ui.ButtonBase(c.Key(fmt.Sprintf("upload-place-%s-%d", place.kind, index))).
		FillWidth().Height(30).Padding(0, 8).Gap(8).Radius(5).AlignItems(ui.Center).
		Tooltip(place.path).Label("快速跳转到 " + place.name)
	if selected {
		row.Background(colCyan.Alpha(0.10))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		iconEl(c, uploadPlaceIcon(place.kind), 13, condColor(selected, colCyan, colMuted))
		ui.Text(c, place.name).FontSize(10.2).
			TextColor(condColor(selected, colCyan, colText2)).NoWrap()
		ui.Text(c, "").Grow(1)
	})
	if row.Clicked() {
		a.loadUploadFolder(place.path)
	}
}

func (a *App) uploadFolderHistoryRow(c *ui.Context, t *ui.Theme, index int, dir string) {
	selected := sameUploadFolder(dir, a.uploadFolderDir)
	actioned := false
	row := ui.ButtonBase(c.Key(fmt.Sprintf("upload-folder-history-%d", index))).
		FillWidth().Height(36).Padding(0, 7).Gap(7).Radius(6).AlignItems(ui.Center).
		Tooltip(dir).Label("历史上传目录 " + dir)
	if selected {
		row.Background(colCyan.Alpha(0.10))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		iconEl(c, iconFolder, 13, condColor(selected, colCyan, colMuted))
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, shortLabel(uploadFolderBase(dir), 18)).FontSize(10.5).FontWeight(600).
				TextColor(condColor(selected, colCyan, colText)).NoWrap()
			ui.Text(c, shortenMiddle(dir, 25)).FontSize(8.0).
				Font("Cascadia Code").TextColor(colMuted2).NoWrap()
		})
		del := ui.ButtonBase(c.Key(fmt.Sprintf("upload-folder-history-delete-%d", index))).
			Size(20, 20).Radius(5).Center().Tooltip("从历史中移除").
			Label("删除历史目录 " + dir)
		if del.Hovered() {
			del.Background(colRed.Alpha(0.1))
		}
		del.Children(func() {
			iconEl(c, iconTrash, 11, condColor(del.Hovered(), colRed, colMuted2))
		})
		if del.Clicked() {
			actioned = true
			a.removeUploadFolderHistory(dir)
		}
	})
	if row.Clicked() && !actioned {
		a.loadUploadFolder(dir)
	}
}

func (a *App) uploadFolderBrowsePane(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Grow(1).FillHeight().Children(func() {
		a.uploadFolderPathBar(c, t)
		if msg := a.uploadFolderErr; msg != "" {
			ui.Row(c).Shrink(0).FillWidth().Padding(8, 12).Gap(7).AlignItems(ui.Start).
				Background(colRed.Alpha(0.08)).BorderWidth(0, 0, 1, 0).
				BorderColor(colRed.Alpha(0.2)).Children(func() {
				iconEl(c, iconAlert, 11, colRed)
				ui.Text(c, msg).FontSize(9.2).TextColor(colRed).LineHeight(1.4)
			})
		}
		a.uploadFolderColumnHeader(c)
		ui.Scroll(c).Grow(1).Padding(8, 28, 8, 14).Gap(2).
			ScrollbarInsets(0, 8, 0, 0).ScrollbarStyle(uploadListScrollbarStyle()).
			Children(func() {
				if len(a.uploadFolderEntries) == 0 {
					if a.uploadFolderErr == "" {
						title, hint := "这里没有子文件夹", "可以直接上传当前文件夹，或在路径栏输入其他路径"
						if a.uploadFolderChooseFiles {
							title, hint = "这里没有可上传的文件", "可进入子文件夹，或在路径栏输入其他路径"
						}
						ui.Column(c).FillWidth().Padding(20, 18).Center().Gap(7).Children(func() {
							iconEl(c, iconFolder, 22, colMuted2)
							ui.Text(c, title).FontSize(10.5).TextColor(colMuted)
							ui.Text(c, hint).
								FontSize(9).TextColor(colMuted2)
						})
					}
					return
				}
				for i, entry := range a.uploadFolderEntries {
					a.uploadFolderEntryRow(c, t, i, entry)
				}
			})
	})
}

const (
	uploadDateColumnWidth float32 = 112
	uploadTypeColumnWidth float32 = 68
	uploadSizeColumnWidth float32 = 74
)

func uploadListScrollbarStyle() ui.ScrollbarStyle {
	return ui.ScrollbarStyle{
		TrackWidth: 10, ThumbWidth: 5,
		Track:  ui.Transparent,
		Thumb:  colMuted2.Alpha(0.55),
		Hover:  colMuted.Alpha(0.8),
		Active: colCyan.Alpha(0.85),
	}
}

func (a *App) uploadFolderColumnHeader(c *ui.Context) {
	ui.Row(c).Height(24).Shrink(0).FillWidth().Padding(0, 38, 0, 24).Gap(4).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		ui.Text(c, "名称").Grow(1).FontSize(8.6).FontWeight(600).
			TextColor(colMuted2).NoWrap()
		ui.Text(c, "修改日期").Width(uploadDateColumnWidth).FontSize(8.6).FontWeight(600).
			TextColor(colMuted2).NoWrap()
		ui.Text(c, "类型").Width(uploadTypeColumnWidth).FontSize(8.6).FontWeight(600).
			TextColor(colMuted2).NoWrap()
		ui.Text(c, "大小").Width(uploadSizeColumnWidth).FontSize(8.6).FontWeight(600).
			TextColor(colMuted2).TextAlign(ui.End).NoWrap()
	})
}

func uploadEntryType(entry uploadFolderEntry) string {
	if entry.dir {
		return "文件夹"
	}
	ext := strings.TrimPrefix(filepath.Ext(entry.name), ".")
	if ext == "" {
		return "文件"
	}
	return shortLabel(strings.ToUpper(ext)+" 文件", 12)
}

// uploadEntrySize uses the units Explorer shows in its Size column.
func uploadEntrySize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	for _, unit := range units {
		v /= 1024
		if v < 1024 || unit == "TB" {
			text := fmt.Sprintf("%.1f", v)
			if v >= 10 {
				text = fmt.Sprintf("%.0f", v)
			}
			text = strings.TrimSuffix(text, ".0")
			return text + " " + unit
		}
	}
	return fmt.Sprintf("%.1f TB", v)
}

func uploadFolderMetaCells(c *ui.Context, entry uploadFolderEntry) {
	modified := "—"
	if !entry.mod.IsZero() {
		modified = entry.mod.Format("2006/01/02 15:04")
	}
	size := "—"
	if !entry.dir {
		size = uploadEntrySize(entry.size)
	}
	ui.Text(c, modified).Width(uploadDateColumnWidth).Font("Cascadia Code").
		FontSize(8.8).TextColor(colMuted2).NoWrap()
	ui.Text(c, uploadEntryType(entry)).Width(uploadTypeColumnWidth).
		FontSize(9).TextColor(colMuted2).NoWrap()
	ui.Text(c, size).Width(uploadSizeColumnWidth).Font("Cascadia Code").
		FontSize(8.8).TextColor(colMuted2).TextAlign(ui.End).NoWrap()
}

func (a *App) uploadFolderPathBar(c *ui.Context, t *ui.Theme) {
	a.syncUploadFolderPathEdit(c)
	ui.Row(c).Height(44).Shrink(0).Padding(0, 12).Gap(7).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colLine).Children(func() {
		up := ui.ButtonBase(c.Key("upload-folder-up")).Size(28, 28).Radius(6).Center().
			Tooltip("上一级文件夹").Label("上一级文件夹")
		if up.Hovered() {
			up.Background(t.SurfaceHover)
		}
		up.Children(func() { iconEl(c, iconGoUp, 13.5, colMuted) })
		if up.Clicked() {
			a.uploadFolderUp()
		}
		if a.uploadFolderPathEdit {
			input := ui.TextInput(c.Key("upload-folder-path"), &a.uploadFolderInput).
				Grow(1).Height(30).Padding(0, 8).Font("Cascadia Code").FontSize(9.8).
				Placeholder("输入本机文件夹路径，回车跳转").Label("本机文件夹路径").
				Bind(&a.uploadFolderPathFocus)
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEscape || k.Mods != 0 {
					return false
				}
				a.endUploadFolderPathEdit()
				return true
			})
			if a.uploadFolderPathPick {
				// Entering the editor selects the whole path, as Explorer does,
				// so typing replaces it and copying takes the full address.
				input.SetTextSelection(0, len([]rune(a.uploadFolderInput)))
				a.uploadFolderPathFocus.Focus(c)
				a.uploadFolderPathPick = false
				a.uploadFolderPathWait = true
			}
			if input.Submitted() {
				a.loadUploadFolder(a.uploadFolderInput)
			}
		} else {
			// As in Explorer's address bar, each folder in the path is a
			// button. Ancestors navigate there; the current folder (or the
			// empty part of the bar) turns the path into an editor.
			crumbs := uploadPathCrumbs(a.uploadFolderDir)
			ui.ScrollHorizontal(c).Grow(1).Height(30).Padding(0, 6).
				Background(colPanel2.Alpha(0.45)).Border(1, colLine).Radius(6).
				Label("地址栏路径").OnClick(a.beginUploadFolderPathEdit).Children(func() {
				ui.Row(c).Height(28).Gap(1).AlignItems(ui.Center).Children(func() {
					for i, crumb := range crumbs {
						if i > 0 {
							ui.Text(c, "›").FontSize(10).TextColor(colMuted2).NoWrap()
						}
						a.uploadFolderPathCrumb(c, t, i, crumb, i == len(crumbs)-1)
					}
				})
			})
		}
		if iconButton(c, t, "upload-folder-refresh", iconRefresh, "刷新文件夹").Clicked() {
			a.loadUploadFolder(a.uploadFolderDir)
		}
	})
}

// uploadPathCrumb is one clickable segment of the local folder path.
type uploadPathCrumb struct {
	label  string
	target string
}

// uploadPathCrumbs splits an absolute local path into Explorer-style
// breadcrumbs. A Windows drive (or UNC share) anchors the path, then every
// folder below it is a segment; on Unix "/" anchors it.
func uploadPathCrumbs(dir string) []uploadPathCrumb {
	if dir == "" {
		return nil
	}
	dir = filepath.Clean(dir)
	volume := filepath.VolumeName(dir)
	rest := strings.TrimPrefix(dir, volume)
	root := ""
	out := make([]uploadPathCrumb, 0, 6)
	if volume != "" {
		root = volume + string(filepath.Separator)
		out = append(out, uploadPathCrumb{label: shortLabel(volume, 18), target: root})
		rest = strings.TrimLeft(rest, `/\`)
	} else if strings.HasPrefix(dir, string(filepath.Separator)) {
		root = string(filepath.Separator)
		out = append(out, uploadPathCrumb{label: root, target: root})
		rest = strings.TrimLeft(rest, `/\`)
	}
	acc := root
	if acc == "" {
		acc = dir
	}
	for _, seg := range strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' }) {
		acc = filepath.Join(acc, seg)
		out = append(out, uploadPathCrumb{label: shortLabel(seg, 18), target: acc})
	}
	return out
}

func (a *App) uploadFolderPathCrumb(c *ui.Context, t *ui.Theme, index int, crumb uploadPathCrumb, active bool) {
	btn := ui.ButtonBase(c.Key(fmt.Sprintf("upload-crumb-%d", index))).
		Height(24).Padding(0, 5).Radius(4).Center().Tooltip(crumb.target).
		Label("路径 " + crumb.target)
	if active {
		btn.Background(colCyan.Alpha(0.08))
	} else if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Text(c, crumb.label).FontSize(10.2).
			TextColor(condColor(active, colCyan, condColor(btn.Hovered(), colText, colText2))).NoWrap()
	})
	if btn.Clicked() {
		if active {
			a.beginUploadFolderPathEdit()
		} else {
			a.loadUploadFolder(crumb.target)
		}
	}
}

func (a *App) beginUploadFolderPathEdit() {
	a.uploadFolderPathEdit = true
	a.uploadFolderInput = a.uploadFolderDir
	a.uploadFolderPathPick = true
	a.uploadFolderPathWait = false
}

func (a *App) endUploadFolderPathEdit() {
	a.uploadFolderPathEdit = false
	a.uploadFolderInput = a.uploadFolderDir
	a.uploadFolderPathPick = false
	a.uploadFolderPathWait = false
}

// syncUploadFolderPathEdit leaves the editor once its focus moves away, after
// waiting for the focus requested when it opened.
func (a *App) syncUploadFolderPathEdit(c *ui.Context) {
	if !a.uploadFolderPathEdit || a.uploadFolderPathPick {
		return
	}
	if a.uploadFolderPathWait {
		if a.uploadFolderPathFocus.Focused(c) {
			a.uploadFolderPathWait = false
		}
		return
	}
	if !a.uploadFolderPathFocus.Focused(c) {
		a.endUploadFolderPathEdit()
	}
}

func (a *App) uploadFolderEntryRow(c *ui.Context, t *ui.Theme, index int, entry uploadFolderEntry) {
	path := filepath.Join(a.uploadFolderDir, entry.name)
	if !entry.dir {
		chosen := a.uploadFolderSelected[path]
		row := ui.ButtonBase(c.Key(fmt.Sprintf("upload-folder-entry-%d", index))).
			FillWidth().Height(36).Padding(0, 10).Gap(4).Radius(6).AlignItems(ui.Center).
			Tooltip(path).Label("选择文件 " + entry.name)
		if chosen {
			row.Background(colCyan.Alpha(0.10))
		} else if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Children(func() {
			ui.Row(c).Grow(1).Gap(9).AlignItems(ui.Center).Children(func() {
				iconEl(c, iconFile, 15, condColor(chosen, colCyan, colMuted))
				ui.Text(c, shortLabel(entry.name, 36)).FontSize(11).
					TextColor(condColor(chosen, colText, colText2)).NoWrap()
				ui.Text(c, "").Grow(1)
				if chosen {
					iconEl(c, iconCheck, 12, colCyan)
				}
			})
			uploadFolderMetaCells(c, entry)
		})
		if row.Clicked() {
			a.toggleUploadFile(path)
		}
		return
	}
	row := ui.ButtonBase(c.Key(fmt.Sprintf("upload-folder-entry-%d", index))).
		FillWidth().Height(36).Padding(0, 10).Gap(4).Radius(6).AlignItems(ui.Center).
		Tooltip(path).Label("进入文件夹 " + entry.name)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).Grow(1).Gap(9).AlignItems(ui.Center).Children(func() {
			iconEl(c, iconFolder, 15, colCyan)
			ui.Text(c, shortLabel(entry.name, 36)).FontSize(11).TextColor(colText2).NoWrap()
			ui.Text(c, "").Grow(1)
			iconEl(c, iconChevronRight, 10, colMuted2)
		})
		uploadFolderMetaCells(c, entry)
	})
	if row.Clicked() {
		a.loadUploadFolder(path)
	}
}

func (a *App) uploadFolderFooter(c *ui.Context, t *ui.Theme) {
	count := len(a.uploadFolderEntries)
	note := fmt.Sprintf("共 %d 项 · 将上传整个文件夹到远端", count)
	confirmLabel := "上传此文件夹"
	enabled := true
	if a.uploadFolderBrowser != nil && a.uploadFolderDir != "" {
		note = fmt.Sprintf("共 %d 项 · 将 %s 整个上传到 %s",
			count, shortLabel(uploadFolderBase(a.uploadFolderDir), 20),
			shortenMiddle(a.uploadFolderBrowser.remoteDir, 30))
	}
	if a.uploadFolderChooseFiles {
		confirmLabel = "上传所选文件"
		if a.uploadFolderBrowser != nil {
			target := shortenMiddle(a.uploadFolderBrowser.remoteDir, 28)
			chosen := len(a.uploadFolderSelected)
			if chosen > 0 {
				note = fmt.Sprintf("共 %d 项 · 已选 %d 项 · 上传到 %s", count, chosen, target)
			} else {
				note = fmt.Sprintf("共 %d 项 · 点击文件可多选 · 上传到 %s", count, target)
			}
			enabled = chosen > 0
		} else {
			enabled = false
		}
	}
	ui.Row(c).Height(46).Shrink(0).Padding(0, 18).Gap(8).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(colLine).Children(func() {
		iconEl(c, iconUpload, 11, colMuted2)
		ui.Text(c, note).FontSize(9).TextColor(colMuted2).NoWrap()
		ui.Text(c, "").Grow(1)
		if ghostAction(c, t, "upload-folder-cancel", "取消", nil).Clicked() {
			a.closeUploadFolderDialog()
		}
		if primaryAction(c, "upload-folder-confirm", confirmLabel, iconUpload).Disabled(!enabled).Clicked() {
			a.confirmUploadFolder()
		}
	})
}
