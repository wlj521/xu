package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"xu/internal/sshx"
)

func TestDockFilePanelKeepsTreeWithoutHeader(t *testing.T) {
	a := New()
	a.stop()
	a.terms = []*termSession{{
		ID: 1, Title: "root@test",
		profile: sshx.Profile{Host: "test", Port: 22, Username: "root"},
	}}
	a.syncTabs()
	a.bottomFiles = true

	b := newFileBrowser(1, nil, t.TempDir(), "/")
	b.remoteDir = "/"
	b.remotePathInput = "/"
	b.remoteEntries = []os.FileInfo{fakeInfo{name: "etc", dir: true}}
	b.treeKids["/"] = []string{"/etc"}
	b.treeLoaded["/"] = true
	a.browsers[1] = b

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	if _, ok := tt.Find("etc"); !ok {
		t.Fatalf("remote tree entry missing; texts = %q", tt.Texts())
	}
	if _, ok := tt.Find("etc/"); !ok {
		t.Fatalf("remote file row missing; texts = %q", tt.Texts())
	}
	if _, ok := tt.Find("目录"); ok {
		t.Fatalf("the tree header must be gone; texts = %q", tt.Texts())
	}
	if tt.HasText("本地") {
		t.Fatalf("the local pane must be gone from SSH sessions; texts = %q", tt.Texts())
	}
}

func TestDefaultRemoteDirIsRoot(t *testing.T) {
	b := newFileBrowser(1, nil, t.TempDir(), "/")
	if b.remoteDir != "/" || b.remotePathInput != "/" {
		t.Fatalf("remote starts at %q / %q, want /", b.remoteDir, b.remotePathInput)
	}
}

// clickText clicks the middle of the box showing s, which works for rows
// whose cell content sits under a clickable wrapper.
func clickText(tt *ui.Tester, s string) error {
	box, ok := tt.Find(s)
	if !ok {
		return fmt.Errorf("no element shows %q", s)
	}
	tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	return nil
}

func clickTextWith(tt *ui.Tester, mods ui.Modifiers, s string) error {
	box, ok := tt.Find(s)
	if !ok {
		return fmt.Errorf("no element shows %q", s)
	}
	tt.ClickAtWith(mods, box.X+box.W/2, box.Y+box.H/2)
	return nil
}

func newRemoteDockApp(t *testing.T) (*App, *fileBrowser, *ui.Tester) {
	t.Helper()
	a := New()
	a.stop()
	a.terms = []*termSession{{
		ID: 1, Title: "root@test",
		profile: sshx.Profile{Host: "test", Port: 22, Username: "root"},
	}}
	a.syncTabs()
	a.bottomFiles = true

	b := newFileBrowser(1, nil, t.TempDir(), "/")
	b.remoteDir = "/"
	b.remotePathInput = "/"
	b.remoteEntries = []os.FileInfo{
		fakeInfo{name: "etc", dir: true},
		fakeInfo{name: "notes.txt", size: 3},
	}
	b.treeKids["/"] = []string{"/etc"}
	b.treeLoaded["/"] = true
	a.browsers[1] = b

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	return a, b, tt
}

func TestFileDockKeepsTreeAndColumnsWithoutHeader(t *testing.T) {
	_, _, tt := newRemoteDockApp(t)
	for _, want := range []string{"文件名", "类型", "权限", "用户/组"} {
		if !tt.HasText(want) {
			t.Fatalf("file dock missing %q; texts = %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("目录"); ok {
		t.Fatalf("the tree header must be gone; texts = %q", tt.Texts())
	}
	tree, ok := tt.Find("etc")
	if !ok {
		t.Fatalf("remote tree entry missing; texts = %q", tt.Texts())
	}
	table, ok := tt.Find("文件名")
	if !ok {
		t.Fatalf("file table missing; texts = %q", tt.Texts())
	}
	if table.X < tree.X+100 {
		t.Fatalf("tree at %.1f and table at %.1f do not form two columns", tree.X, table.X)
	}
}

func TestRemoteRootSelectionShowsPickerNotice(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	b.remoteRootOnly = true
	b.remoteEntries = nil
	b.remoteSel = -1
	tt.Frame()

	for _, want := range []string{"无内容", "根目录"} {
		if !tt.HasText(want) {
			t.Fatalf("root notice missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText("文件名") || tt.HasText("notes.txt") {
		t.Fatalf("root contents are still listed; texts = %q", tt.Texts())
	}
}

func TestNavigateRemoteRootKeepsRightPaneEmpty(t *testing.T) {
	_, b, _ := newRemoteDockApp(t)
	b.client = newTestSFTP(t, t.TempDir())
	b.treeLoaded["/"] = true
	b.remoteEntries = []os.FileInfo{fakeInfo{name: "boot", dir: true}}

	a := New()
	a.stop()
	a.navigateRemote(b, "/")
	if !b.remoteRootOnly {
		t.Fatal("navigating to / did not switch to the tree-only root")
	}
	if len(b.remoteEntries) != 0 || b.remoteSel != -1 {
		t.Fatalf("root navigation kept a table listing: entries=%d sel=%d", len(b.remoteEntries), b.remoteSel)
	}
}

func TestFileTableFillsDockWidth(t *testing.T) {
	_, _, tt := newRemoteDockApp(t)
	tt.SetSize(2100, 900)
	tt.Frame()

	last, ok := tt.Find("用户/组")
	if !ok {
		t.Fatalf("last column missing; texts = %q", tt.Texts())
	}
	if right := last.X + last.W; right < 1900 {
		t.Fatalf("the file table ends at %.1f in a 2100-wide window: the dock leaves the right side empty", right)
	}
}

func TestFileToolbarUpNavigatesToParent(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	b.remoteDir = "/projects/jt808"
	b.remotePathInput = b.remoteDir
	tt.Frame()

	up, ok := tt.Find("返回上一级")
	if !ok {
		t.Fatalf("up button missing; texts = %q", tt.Texts())
	}
	count, ok := tt.Find("2 项")
	if !ok {
		t.Fatalf("item count missing; texts = %q", tt.Texts())
	}
	refresh, ok := tt.Find("刷新")
	if !ok {
		t.Fatalf("refresh button missing; texts = %q", tt.Texts())
	}
	if refresh.X > up.X {
		t.Fatalf("refresh button at %.1f is not before up at %.1f", refresh.X, up.X)
	}
	if count.X > refresh.X {
		t.Fatalf("item count at %.1f is not before refresh at %.1f", count.X, refresh.X)
	}
	if _, ok := tt.Find("新建文件夹"); ok {
		t.Fatalf("new folder action must not be in the toolbar; texts = %q", tt.Texts())
	}
	if err := tt.Click("返回上一级"); err != nil {
		t.Fatalf("up button: %v", err)
	}
	tt.Frame()
	if b.remoteErr != "SFTP 不可用" {
		t.Fatalf("up button did not navigate: err=%q", b.remoteErr)
	}
}

func TestFileErrorIsShownOnce(t *testing.T) {
	a, _, tt := newRemoteDockApp(t)
	a.fileErr = "测试提示"
	tt.Frame()

	count := 0
	for _, text := range tt.Texts() {
		if text == "测试提示" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("file error shown %d times, want once", count)
	}
}

func TestChooseDownloadDestination(t *testing.T) {
	a := New()
	b := newFileBrowser(1, nil, t.TempDir(), "")
	target := filepath.Join(t.TempDir(), "saved.sh")
	old := saveDownloadDialog
	defer func() { saveDownloadDialog = old }()

	var got mygo.SaveDialogOptions
	saveDownloadDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		got = opts
		return target, nil
	}
	path, err := a.chooseDownloadDestination(b, fakeInfo{name: "consumer.sh"})
	if err != nil {
		t.Fatalf("choose destination: %v", err)
	}
	if path != target {
		t.Fatalf("chosen path = %q, want %q", path, target)
	}
	wantDefault := filepath.Join(b.localDir, "consumer.sh")
	if got.Title != "选择下载位置" || got.DefaultPath != wantDefault || got.ButtonLabel != "保存" {
		t.Fatalf("dialog options = %+v, want the download default", got)
	}
}

func TestTransferLogShowsDownloadPath(t *testing.T) {
	a := New()
	a.terms = []*termSession{{ID: 1, Title: "root@test"}}
	a.syncTabs()
	a.activeTerm = 0
	a.transferOpen = true
	a.transferLog = []transferRecord{{
		Kind: transferDownload, Label: "下载 consumer.sh", Target: `C:\Downloads\consumer.sh`, Done: 375, Total: 375,
	}}

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	if !tt.HasText(`保存到 C:\Downloads\consumer.sh`) {
		t.Fatalf("download path missing from transfer log; texts = %q", tt.Texts())
	}
}

func TestPathBarBlankClickEditsAndSelectsPath(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	b.remoteDir = "/projects/jt808/platform"
	b.remotePathInput = b.remoteDir
	tt.Frame()

	crumbs, ok := tt.Find("platform")
	if !ok {
		t.Fatalf("current crumb missing; texts = %q", tt.Texts())
	}
	tt.ClickAt(crumbs.X+crumbs.W+120, crumbs.Y+crumbs.H/2)
	tt.Frame()
	tt.Frame()
	if !b.remotePathEdit {
		t.Fatal("clicking the empty path bar did not open the path editor")
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("the path editor does not have the keyboard focus")
	}

	// The whole path starts selected, so typing replaces it at once.
	tt.Type("x")
	tt.Frame()
	if b.remotePathInput != "x" {
		t.Fatalf("typing did not replace the selected path: %q", b.remotePathInput)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if b.remotePathEdit || b.remotePathInput != b.remoteDir {
		t.Fatalf("Escape did not restore the crumbs: edit=%v path=%q", b.remotePathEdit, b.remotePathInput)
	}
}

func TestPathBarCurrentCrumbEditsPath(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	b.remoteDir = "/projects/jt808/platform"
	b.remotePathInput = b.remoteDir
	tt.Frame()

	if err := clickText(tt, "platform"); err != nil {
		t.Fatalf("click current crumb: %v", err)
	}
	tt.Frame()
	if !b.remotePathEdit {
		t.Fatal("clicking the current crumb did not open the path editor")
	}
}

func TestPathBarEditorClosesWhenFocusLeaves(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	b.remoteDir = "/projects/jt808/platform"
	b.remotePathInput = b.remoteDir
	tt.Frame()

	crumbs, ok := tt.Find("platform")
	if !ok {
		t.Fatalf("current crumb missing; texts = %q", tt.Texts())
	}
	tt.ClickAt(crumbs.X+crumbs.W+120, crumbs.Y+crumbs.H/2)
	tt.Frame()
	tt.Frame()
	if !b.remotePathEdit {
		t.Fatal("the path editor did not open")
	}

	if err := clickText(tt, "文件名"); err != nil {
		t.Fatalf("click table header: %v", err)
	}
	tt.Frame()
	if b.remotePathEdit {
		t.Fatal("the path editor stayed open after the focus left it")
	}
	if b.remotePathInput != b.remoteDir {
		t.Fatalf("leaving the editor left the path as %q", b.remotePathInput)
	}
}

func TestPathBarParentCrumbStillNavigates(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	b.remoteDir = "/projects/jt808/platform"
	b.remotePathInput = b.remoteDir
	tt.Frame()

	if err := clickText(tt, "projects"); err != nil {
		t.Fatalf("click parent crumb: %v", err)
	}
	tt.Frame()
	if b.remotePathEdit {
		t.Fatal("clicking a parent crumb opened the editor instead of navigating")
	}
	if b.remoteErr != "SFTP 不可用" {
		t.Fatalf("parent crumb did not navigate: err=%q", b.remoteErr)
	}
}

func TestDoubleClickFolderOpensNextLevel(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	box, ok := tt.Find("etc/")
	if !ok {
		t.Fatalf("folder row missing; texts = %q", tt.Texts())
	}
	x, y := box.X+40, box.Y+box.H/2

	tt.ClickAt(x, y)
	tt.Frame()
	if b.remoteSel != 0 {
		t.Fatalf("folder row not chosen: sel=%d", b.remoteSel)
	}
	// A browser without SFTP cannot open the folder, so the error proves
	// whether the click navigated; one click must only choose the row.
	if b.remoteErr != "" {
		t.Fatalf("a single click opened the folder: err=%q", b.remoteErr)
	}

	tt.ClickAt(x, y)
	tt.Frame()
	if b.remoteErr != "SFTP 不可用" {
		t.Fatalf("double click did not try to open the folder: err=%q", b.remoteErr)
	}
}

func TestSingleClickFileOnlyChoosesIt(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	if err := clickText(tt, "notes.txt"); err != nil {
		t.Fatalf("click file: %v", err)
	}
	if b.remoteSel != 1 {
		t.Fatalf("file row not chosen: sel=%d", b.remoteSel)
	}
	if b.remoteErr != "" {
		t.Fatalf("clicking a file must not navigate: err=%q", b.remoteErr)
	}
}

func TestRemoteFileTableMultiSelectsWithCtrlAndShift(t *testing.T) {
	_, b, tt := newRemoteDockApp(t)
	b.remoteEntries = append(b.remoteEntries, fakeInfo{name: "readme.md", size: 8})
	tt.Frame()

	tt.Advance(time.Second)
	if err := clickText(tt, "etc/"); err != nil {
		t.Fatalf("click first file: %v", err)
	}
	tt.Advance(time.Second)
	if err := clickTextWith(tt, ui.Cmd, "readme.md"); err != nil {
		t.Fatalf("ctrl-click third file: %v", err)
	}
	if b.remoteSelection.Len() != 2 ||
		!b.remoteSelection.Has(remoteFileKey("etc")) ||
		!b.remoteSelection.Has(remoteFileKey("readme.md")) {
		t.Fatalf("ctrl selection = %v", remoteSelectedNames(b))
	}
	tt.Frame()
	if !tt.HasText("已选 2 / 3 项") {
		t.Fatalf("selected count missing; texts = %q", tt.Texts())
	}

	tt.Advance(time.Second)
	if err := clickTextWith(tt, ui.Cmd, "readme.md"); err != nil {
		t.Fatalf("ctrl-click selected file: %v", err)
	}
	if b.remoteSelection.Len() != 1 || !b.remoteSelection.Has(remoteFileKey("etc")) {
		t.Fatalf("ctrl toggle left %v", remoteSelectedNames(b))
	}

	tt.Advance(time.Second)
	if err := clickText(tt, "notes.txt"); err != nil {
		t.Fatalf("click anchor file: %v", err)
	}
	tt.Advance(time.Second)
	if err := clickTextWith(tt, ui.Shift, "readme.md"); err != nil {
		t.Fatalf("shift-click end file: %v", err)
	}
	if b.remoteSelection.Len() != 2 ||
		!b.remoteSelection.Has(remoteFileKey("notes.txt")) ||
		!b.remoteSelection.Has(remoteFileKey("readme.md")) {
		t.Fatalf("shift selection = %v", remoteSelectedNames(b))
	}
}

func remoteSelectedNames(b *fileBrowser) []string {
	out := make([]string, 0, b.remoteSelection.Len())
	for key := range b.remoteSelection.All() {
		out = append(out, strings.TrimPrefix(key, "r:"))
	}
	sort.Strings(out)
	return out
}

func TestFileTableSelectionUsesPaleBackground(t *testing.T) {
	a, b, tt := newRemoteDockApp(t)
	a.settings.Theme = 2
	tt.Frame()
	if err := clickText(tt, "notes.txt"); err != nil {
		t.Fatalf("click file: %v", err)
	}
	if b.remoteSel != 1 {
		t.Fatalf("file row not chosen: sel=%d", b.remoteSel)
	}

	label, ok := tt.Find("notes.txt")
	if !ok {
		t.Fatalf("selected row missing; texts = %q", tt.Texts())
	}
	// Sample the empty part of the selected row, clear of its icon and text.
	c := tt.Image().RGBAAt(int(label.X+200), int(label.Y+label.H/2))
	if c.R < 220 || c.G < 220 || c.B < 220 || c.B < c.R {
		t.Fatalf("selected row background = rgba(%d,%d,%d,%d), want a pale blue wash", c.R, c.G, c.B, c.A)
	}
}

func TestFileVisualsByType(t *testing.T) {
	cases := []struct {
		name string
		dir  bool
		mode os.FileMode
		want *ui.SVG
	}{
		{"projects", true, 0, iconFolder},
		{"deploy.sh", false, 0, iconFileScript},
		{"main.go", false, 0, iconFileCode},
		{"app.env", false, 0, iconFileConfig},
		{"cover.png", false, 0, iconFileImage},
		{"release.tar.gz", false, 0, iconFileArchive},
		{"report.csv", false, 0, iconFileTable},
		{"demo.mp4", false, 0, iconFileMedia},
		{"README.md", false, 0, iconFileText},
		{"current", false, os.ModeSymlink, iconLink},
		{"server", false, 0o755, iconFileScript},
		{"payload.bin", false, 0, iconFile},
	}
	for _, tc := range cases {
		got, _ := fileVisual(fakeInfo{name: tc.name, dir: tc.dir, mode: tc.mode})
		if got != tc.want {
			t.Errorf("fileVisual(%q) chose the wrong icon", tc.name)
		}
	}
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		0:           "0 B",
		512:         "512 B",
		1024:        "1.0 KiB",
		1024 * 1024: "1.0 MiB",
	}
	for in, want := range cases {
		if got := humanSize(in); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeLocalName(t *testing.T) {
	cases := map[string]string{
		"a:b.txt": "a_b.txt",
		"CON":     "_CON",
		"con.txt": "_con.txt",
		"..":      "unnamed",
		"a. ":     "a",
		"配置.txt":  "配置.txt",
	}
	for in, want := range cases {
		if got := safeLocalName(in); got != want {
			t.Errorf("safeLocalName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"a", "配置", "a b", ".hidden"} {
		if !validName(name) {
			t.Errorf("validName(%q) = false", name)
		}
	}
	for _, name := range []string{"", " ", ".", "..", "a/b", `a\b`, "a\x00b"} {
		if validName(name) {
			t.Errorf("validName(%q) = true", name)
		}
	}
}

type fakeInfo struct {
	name string
	dir  bool
	size int64
	mode os.FileMode
	mod  time.Time
}

func (f fakeInfo) Name() string { return f.name }
func (f fakeInfo) Size() int64  { return f.size }
func (f fakeInfo) Mode() os.FileMode {
	if f.dir {
		return os.ModeDir | f.mode
	}
	return f.mode
}
func (f fakeInfo) ModTime() time.Time { return f.mod }
func (f fakeInfo) IsDir() bool        { return f.dir }
func (f fakeInfo) Sys() any           { return nil }

func TestSortEntries(t *testing.T) {
	list := []os.FileInfo{
		fakeInfo{name: "b.txt"},
		fakeInfo{name: "adir", dir: true},
		fakeInfo{name: "A.txt"},
	}
	sortEntries(list)

	if got := []string{list[0].Name(), list[1].Name(), list[2].Name()}; got[0] != "adir" || got[1] != "A.txt" || got[2] != "b.txt" {
		t.Fatalf("sorted names = %v", got)
	}
}

// newEntryApp lays out a local file dock so the create dialog can be driven
// through the real view.
func newEntryApp(t *testing.T, dir string) (*App, *fileBrowser, *ui.Tester) {
	t.Helper()
	a := New()
	a.stop()
	a.terms = []*termSession{{ID: 1, Title: "PowerShell 7", local: true}}
	a.syncTabs()
	a.bottomFiles = true

	b := newFileBrowser(1, nil, dir, "")
	b.localMode = true
	if err := b.setLocalDir(dir); err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}
	b.revealLocalTreePath(dir)
	a.browsers[1] = b

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	return a, b, tt
}

func TestNewFileDialogCreatesLocalFile(t *testing.T) {
	dir := t.TempDir()
	a, b, tt := newEntryApp(t, dir)

	a.promptNewFile(b, false)
	tt.Frame()
	for _, want := range []string{"新建文件", "本机磁盘", "取消", "创建"} {
		if !tt.HasText(want) {
			t.Fatalf("new file dialog is missing %q; texts = %q", want, tt.Texts())
		}
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("the name field does not have the keyboard focus")
	}

	tt.Type("notes.txt")
	tt.Frame()
	if err := clickText(tt, "创建"); err != nil {
		t.Fatalf("create button: %v", err)
	}
	tt.Frame()

	if a.newEntryOpen {
		t.Fatal("the dialog stayed open after creating the file")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatalf("new file not created: %v", err)
	}
}

func TestNewFolderDialogCreatesLocalFolder(t *testing.T) {
	dir := t.TempDir()
	a, b, tt := newEntryApp(t, dir)

	a.promptMkdir(b, false)
	tt.Frame()
	if !tt.HasText("新建文件夹") {
		t.Fatalf("new folder dialog missing its title; texts = %q", tt.Texts())
	}

	tt.Type("logs")
	tt.Frame()
	if err := clickText(tt, "创建"); err != nil {
		t.Fatalf("create button: %v", err)
	}
	tt.Frame()

	f, err := os.Stat(filepath.Join(dir, "logs"))
	if err != nil || !f.IsDir() {
		t.Fatalf("new folder not created: %v", err)
	}
}

func TestNewEntryDialogRejectsBadName(t *testing.T) {
	dir := t.TempDir()
	a, b, tt := newEntryApp(t, dir)

	a.promptNewFile(b, false)
	tt.Frame()
	tt.Type("bad/name")
	tt.Frame()
	if err := clickText(tt, "创建"); err != nil {
		t.Fatalf("create button: %v", err)
	}
	tt.Frame()

	if !a.newEntryOpen || a.newEntryErr == "" {
		t.Fatalf("an invalid name closed the dialog or showed no error: open=%v err=%q", a.newEntryOpen, a.newEntryErr)
	}
	if !tt.HasText("名称不能为空，且不能包含 / 或 \\") {
		t.Fatalf("the dialog does not show the name error; texts = %q", tt.Texts())
	}
}

func TestRenameDialogRenamesLocalFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, b, tt := newEntryApp(t, dir)
	b.loadLocal()
	b.localSel = 0

	a.promptRename(b, false)
	tt.Frame()
	for _, want := range []string{"重命名文件", "本机磁盘", "old.txt", "取消", "重命名"} {
		if !tt.HasText(want) {
			t.Fatalf("rename dialog is missing %q; texts = %q", want, tt.Texts())
		}
	}

	tt.Type("new.txt")
	tt.Frame()
	if a.renameName != "new.txt" {
		t.Fatalf("typing should replace the selected old name, got %q", a.renameName)
	}
	if err := clickText(tt, "重命名"); err != nil {
		t.Fatalf("rename button: %v", err)
	}
	tt.Frame()

	if a.renameOpen {
		t.Fatal("the dialog stayed open after renaming")
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old file still exists or stat failed: %v", err)
	}
}

func TestBuildUploadPlanKeepsFolderTree(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "top.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "deep.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := buildUploadPlan([]string{src}, "/srv/app")
	if err != nil {
		t.Fatal(err)
	}
	if plan.total != 8 {
		t.Fatalf("total = %d, want 8", plan.total)
	}
	found := make(map[string]bool)
	for _, item := range plan.items {
		found[item.remote] = true
	}
	for _, want := range []string{
		"/srv/app/src",
		"/srv/app/src/empty",
		"/srv/app/src/nested",
		"/srv/app/src/nested/deep.txt",
		"/srv/app/src/top.txt",
	} {
		if !found[want] {
			t.Errorf("upload plan missing %q; got %v", want, found)
		}
	}
}

func TestFileRowContextMenu(t *testing.T) {
	a := New()
	a.terms = []*termSession{{ID: 1, Title: "root@test", profile: sshx.Profile{Host: "test", Port: 22, Username: "root"}}}
	a.activeTerm = 0
	a.bottomFiles = true
	b := newFileBrowser(1, nil, t.TempDir(), "/tmp")
	b.remoteDir = "/tmp"
	b.remotePathInput = "/tmp"
	b.remoteEntries = []os.FileInfo{fakeInfo{name: "config.yaml", size: 12}}
	a.browsers[1] = b

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	box, ok := tt.Find("config.yaml")
	if !ok {
		t.Fatalf("file row missing; texts = %q", tt.Texts())
	}
	// Click inside the name cell: the middle of the row-wide box can land on
	// a column boundary, where no cell takes the context menu.
	tt.RightClickAt(box.X+40, box.Y+box.H/2)
	menu := tt.Menu()
	want := map[string]bool{
		"新建文件": false, "新建文件夹": false, "重命名…": false, "删除": false,
		"下载到本机": false, "发送到其他服务器…": false,
		"修改权限…": false, "快速删除（rm）": false,
	}
	for _, item := range menu {
		if _, ok := want[item]; ok {
			want[item] = true
		}
	}
	for item, found := range want {
		if !found {
			t.Fatalf("context menu %q missing %q", menu, item)
		}
	}
}

// A folder on the remote server offers the quick rm item too, as the menu
// names rm rather than the confirmed delete.
func TestFolderContextMenuOffersQuickRemove(t *testing.T) {
	_, _, tt := newRemoteDockApp(t)
	box, ok := tt.Find("etc/")
	if !ok {
		t.Fatalf("folder row missing; texts = %q", tt.Texts())
	}
	tt.RightClickAt(box.X+40, box.Y+box.H/2)
	menu := tt.Menu()
	for _, item := range menu {
		if item == "快速删除（rm）" {
			return
		}
	}
	t.Fatalf("folder context menu %q missing %q", menu, "快速删除（rm）")
}

// The local pane keeps the confirmed delete only, so a local folder still has
// no quick rm.
func TestQuickRemoveLocalDirectoryRejected(t *testing.T) {
	a := New()
	b := newFileBrowser(1, nil, t.TempDir(), "")
	b.localEntries = []os.FileInfo{fakeInfo{name: "logs", dir: true}}
	b.localSel = 0

	a.quickRemoveSelected(b, false)
	if a.fileErr != "快速删除仅支持文件，目录请使用“删除”" {
		t.Fatalf("quick remove directory error = %q", a.fileErr)
	}
}

func TestQuickRemoveLocalFile(t *testing.T) {
	dir := t.TempDir()
	name := "old.conf"
	target := filepath.Join(dir, name)
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New()
	b := newFileBrowser(1, nil, dir, "")
	b.localSel = 0

	a.quickRemoveSelected(b, false)
	if a.fileErr != "" {
		t.Fatalf("quick remove: %s", a.fileErr)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("quick remove left the file behind: %v", err)
	}
}

func TestSortFileEntries(t *testing.T) {
	base := func() []os.FileInfo {
		return []os.FileInfo{
			fakeInfo{name: "b.log", size: 300, mod: time.Unix(300, 0)},
			fakeInfo{name: "adir", dir: true, mod: time.Unix(500, 0)},
			fakeInfo{name: "a.txt", size: 100, mod: time.Unix(200, 0)},
			fakeInfo{name: "c.bin", size: 200, mod: time.Unix(100, 0)},
		}
	}
	names := func(list []os.FileInfo) []string {
		out := make([]string, len(list))
		for i, f := range list {
			out[i] = f.Name()
		}
		return out
	}
	for _, tc := range []struct {
		name  string
		order ui.SortOrder
		want  []string
	}{
		{"name", ui.SortOrder{Column: "name"}, []string{"adir", "a.txt", "b.log", "c.bin"}},
		{"name desc", ui.SortOrder{Column: "name", Descending: true}, []string{"adir", "c.bin", "b.log", "a.txt"}},
		{"size", ui.SortOrder{Column: "size"}, []string{"adir", "a.txt", "c.bin", "b.log"}},
		{"size desc", ui.SortOrder{Column: "size", Descending: true}, []string{"adir", "b.log", "c.bin", "a.txt"}},
		{"time", ui.SortOrder{Column: "time"}, []string{"adir", "c.bin", "a.txt", "b.log"}},
		{"time desc", ui.SortOrder{Column: "time", Descending: true}, []string{"adir", "b.log", "a.txt", "c.bin"}},
	} {
		list := base()
		sortFileEntries(list, tc.order)
		got := names(list)
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: sorted = %v, want %v", tc.name, got, tc.want)
			}
		}
	}
}

func TestFilterFileEntries(t *testing.T) {
	list := []os.FileInfo{
		fakeInfo{name: "Prod-Web.log"},
		fakeInfo{name: "notes.txt"},
		fakeInfo{name: "prod.env"},
	}
	got := filterFileEntries(list, "PROD")
	if len(got) != 2 || got[0].Name() != "Prod-Web.log" || got[1].Name() != "prod.env" {
		t.Fatalf("filtered = %v", got)
	}
	if got := filterFileEntries(list, "  "); len(got) != 3 {
		t.Fatalf("blank filter kept %d entries, want all 3", len(got))
	}
}
