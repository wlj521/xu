package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"xu/internal/store"
)

func TestUploadFolderHistoryPersistsNewestFirst(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	st, err := store.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	a := New()
	defer a.stop()
	a.SetStore(st)

	root := t.TempDir()
	first := filepath.Join(root, "alpha")
	second := filepath.Join(root, "beta")
	for _, dir := range []string{first, second} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a.rememberUploadFolder(first)
	a.rememberUploadFolder(second)
	a.rememberUploadFolder(first)
	want := []string{first, second}
	if !reflect.DeepEqual(a.uploadFolderHistory, want) {
		t.Fatalf("history = %v, want %v", a.uploadFolderHistory, want)
	}

	restarted := New()
	defer restarted.stop()
	restarted.SetStore(st)
	if !reflect.DeepEqual(restarted.uploadFolderHistory, want) {
		t.Fatalf("restored history = %v, want %v", restarted.uploadFolderHistory, want)
	}

	restarted.removeUploadFolderHistory(first)
	if want := []string{second}; !reflect.DeepEqual(restarted.uploadFolderHistory, want) {
		t.Fatalf("history after removing one entry = %v, want %v", restarted.uploadFolderHistory, want)
	}
	again := New()
	defer again.stop()
	again.SetStore(st)
	if want := []string{second}; !reflect.DeepEqual(again.uploadFolderHistory, want) {
		t.Fatalf("restored history after removal = %v, want %v", again.uploadFolderHistory, want)
	}
}

func TestUploadFolderHistoryNormalizesAndLimits(t *testing.T) {
	root := t.TempDir()
	raw := make([]string, 0, uploadFolderHistoryLimit+6)
	raw = append(raw, "", "  ", root, root+string(filepath.Separator))
	for i := 0; i < uploadFolderHistoryLimit+4; i++ {
		raw = append(raw, filepath.Join(root, fmt.Sprintf("dir-%02d", i)))
	}
	got := normalizeUploadFolderHistory(raw)
	if len(got) != uploadFolderHistoryLimit {
		t.Fatalf("history length = %d, want %d", len(got), uploadFolderHistoryLimit)
	}
	if got[0] != root {
		t.Fatalf("first history entry = %q, want %q", got[0], root)
	}
	seen := map[string]bool{}
	for _, dir := range got {
		if !filepath.IsAbs(dir) {
			t.Fatalf("history entry %q is not absolute", dir)
		}
		key := uploadFolderKey(dir)
		if seen[key] {
			t.Fatalf("history contains duplicate %q: %v", dir, got)
		}
		seen[key] = true
	}
}

func TestUploadFolderHistorySkipsFilesAndMissingDirs(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New()
	defer a.stop()
	a.rememberUploadFolder(file)
	a.rememberUploadFolder(filepath.Join(root, "missing"))
	if len(a.uploadFolderHistory) != 0 {
		t.Fatalf("non-directories were remembered: %v", a.uploadFolderHistory)
	}
}

// uploadFolderDialogApp builds a connected file dock plus two existing upload
// folders whose names are unique in the dialog.
func uploadFolderDialogApp(t *testing.T) (*App, *fileBrowser, *ui.Tester, string, string, string) {
	t.Helper()
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	nested := filepath.Join(alpha, "nested")
	for _, dir := range []string{nested, filepath.Join(beta, "inside"), filepath.Join(nested, "leaf")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a, b, tt := newEntryApp(t, root)
	b.remoteDir = "/work"
	a.uploadFolderHistory = []string{beta, alpha}
	return a, b, tt, root, alpha, beta
}

func TestUploadFolderDialogHistoryJumpsAndUploads(t *testing.T) {
	a, b, tt, _, alpha, beta := uploadFolderDialogApp(t)

	a.openUploadFolderDialog(b)
	tt.Frame()
	for _, want := range []string{
		"选择要上传的文件夹", "历史上传目录", "alpha", "beta", "inside", "上传此文件夹", "取消",
	} {
		if !tt.HasText(want) {
			t.Fatalf("upload folder dialog is missing %q; texts = %q", want, tt.Texts())
		}
	}
	if a.uploadFolderDir != beta {
		t.Fatalf("dialog opened at %q, want newest history entry %q", a.uploadFolderDir, beta)
	}

	if err := clickText(tt, "alpha"); err != nil {
		t.Fatalf("click history entry: %v", err)
	}
	tt.Frame()
	if a.uploadFolderDir != alpha {
		t.Fatalf("history click went to %q, want %q", a.uploadFolderDir, alpha)
	}
	if !tt.HasText("nested") {
		t.Fatalf("right pane did not list alpha's subfolder; texts = %q", tt.Texts())
	}

	if err := clickText(tt, "nested"); err != nil {
		t.Fatalf("click subfolder: %v", err)
	}
	tt.Frame()
	if want := filepath.Join(alpha, "nested"); a.uploadFolderDir != want {
		t.Fatalf("subfolder click went to %q, want %q", a.uploadFolderDir, want)
	}
	if err := tt.Click("上一级文件夹"); err != nil {
		t.Fatalf("click up: %v", err)
	}
	tt.Frame()
	if a.uploadFolderDir != alpha {
		t.Fatalf("up went to %q, want %q", a.uploadFolderDir, alpha)
	}

	if err := clickText(tt, "上传此文件夹"); err != nil {
		t.Fatalf("click upload: %v", err)
	}
	tt.Frame()
	if a.uploadFolderOpen {
		t.Fatal("dialog stayed open after confirming upload")
	}
	if len(a.uploadFolderHistory) == 0 || a.uploadFolderHistory[0] != alpha {
		t.Fatalf("uploaded folder did not move to the top of history: %v", a.uploadFolderHistory)
	}
	if len(a.transferTasks) == 0 {
		t.Fatal("confirming the folder did not queue an upload")
	}
	upload := a.transferTasks[len(a.transferTasks)-1].payload.Upload
	if upload == nil || len(upload.Paths) != 1 || upload.Paths[0] != alpha || upload.RemoteDir != "/work" {
		t.Fatalf("queued upload = %+v", upload)
	}
}

func TestUploadFolderDialogErrorKeepsListingAndPathInputNavigates(t *testing.T) {
	a, b, tt, root, _, beta := uploadFolderDialogApp(t)
	a.openUploadFolderDialog(b)
	tt.Frame()
	if a.uploadFolderDir != beta {
		t.Fatalf("dialog opened at %q, want %q", a.uploadFolderDir, beta)
	}

	missing := filepath.Join(root, "does-not-exist")
	a.loadUploadFolder(missing)
	tt.Frame()
	if a.uploadFolderDir != beta || a.uploadFolderErr == "" {
		t.Fatalf("bad path should keep %q and show an error; dir=%q err=%q", beta, a.uploadFolderDir, a.uploadFolderErr)
	}
	if !tt.HasText("无法打开文件夹") {
		t.Fatalf("dialog did not show the path error; texts = %q", tt.Texts())
	}

	if err := tt.Click("路径 " + beta); err != nil {
		t.Fatalf("click current path crumb: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if info, ok := tt.Access("本机文件夹路径"); !ok || !info.Focused {
		t.Fatal("path field did not take keyboard focus")
	}
	// Replace the current path with a relative path: it resolves against the
	// folder shown in the right pane.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("../alpha")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.uploadFolderDir != filepath.Join(filepath.Dir(beta), "alpha") {
		t.Fatalf("typed path went to %q, want alpha; err=%q", a.uploadFolderDir, a.uploadFolderErr)
	}
	if a.uploadFolderErr != "" {
		t.Fatalf("successful navigation kept error %q", a.uploadFolderErr)
	}
}

func TestUploadViaDialogShowsHistoryAndUploadsSelectedFiles(t *testing.T) {
	a, b, tt, _, alpha, beta := uploadFolderDialogApp(t)
	one := filepath.Join(alpha, "one.txt")
	two := filepath.Join(alpha, "two.log")
	deep := filepath.Join(alpha, "nested", "deep.txt")
	for _, file := range []struct{ path, body string }{
		{one, "one"},
		{two, "two"},
		{deep, "deep"},
	} {
		if err := os.WriteFile(file.path, []byte(file.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// This is the handler behind the toolbar's upload icon.
	a.uploadViaDialog(b)
	tt.Frame()
	for _, want := range []string{
		"选择要上传的文件", "本机文件 · 可多选", "历史上传目录", "alpha", "beta", "inside",
		"上传所选文件", "取消",
	} {
		if !tt.HasText(want) {
			t.Fatalf("file picker is missing %q; texts = %q", want, tt.Texts())
		}
	}
	if a.uploadFolderDir != beta || !a.uploadFolderChooseFiles {
		t.Fatalf("file picker opened at %q modeFiles=%v, want %q and file mode", a.uploadFolderDir, a.uploadFolderChooseFiles, beta)
	}
	if tt.HasText("one.txt") {
		t.Fatalf("files from another folder appeared before navigating: %q", tt.Texts())
	}

	if err := clickText(tt, "alpha"); err != nil {
		t.Fatalf("click history entry: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"one.txt", "two.log", "nested"} {
		if !tt.HasText(want) {
			t.Fatalf("right pane is missing %q; texts = %q", want, tt.Texts())
		}
	}

	if err := clickText(tt, "one.txt"); err != nil {
		t.Fatalf("choose one.txt: %v", err)
	}
	tt.Frame()
	if !a.uploadFolderSelected[one] || len(a.selectedUploadFiles()) != 1 ||
		!tt.HasText("共 3 项 · 已选 1 项 · 上传到 /work") {
		t.Fatalf("one.txt was not chosen: selected=%v files=%v texts=%q", a.uploadFolderSelected, a.selectedUploadFiles(), tt.Texts())
	}
	if err := clickText(tt, "two.log"); err != nil {
		t.Fatalf("choose two.log: %v", err)
	}
	tt.Frame()
	if len(a.selectedUploadFiles()) != 2 || !tt.HasText("共 3 项 · 已选 2 项 · 上传到 /work") {
		t.Fatalf("multi-select failed: selected=%v texts=%q", a.selectedUploadFiles(), tt.Texts())
	}

	if err := clickText(tt, "one.txt"); err != nil {
		t.Fatalf("unchoose one.txt: %v", err)
	}
	tt.Frame()
	if a.uploadFolderSelected[one] || !a.uploadFolderSelected[two] || len(a.selectedUploadFiles()) != 1 {
		t.Fatalf("clicking a chosen file did not deselect just that file: %v", a.selectedUploadFiles())
	}

	if err := clickText(tt, "nested"); err != nil {
		t.Fatalf("enter nested folder: %v", err)
	}
	tt.Frame()
	if want := filepath.Join(alpha, "nested"); a.uploadFolderDir != want || len(a.selectedUploadFiles()) != 0 {
		t.Fatalf("entering %q should clear choices: dir=%q selected=%v", want, a.uploadFolderDir, a.selectedUploadFiles())
	}
	if !tt.HasText("deep.txt") {
		t.Fatalf("file listing missing deep.txt; texts = %q", tt.Texts())
	}
	if err := tt.Click("上一级文件夹"); err != nil {
		t.Fatalf("click up: %v", err)
	}
	tt.Frame()

	if err := clickText(tt, "one.txt"); err != nil {
		t.Fatalf("choose one.txt again: %v", err)
	}
	tt.Frame()
	if err := clickText(tt, "two.log"); err != nil {
		t.Fatalf("choose two.log again: %v", err)
	}
	tt.Frame()
	if err := clickText(tt, "上传所选文件"); err != nil {
		t.Fatalf("click upload: %v", err)
	}
	tt.Frame()
	if a.uploadFolderOpen {
		t.Fatal("file picker stayed open after confirming upload")
	}
	if len(a.uploadFolderHistory) == 0 || a.uploadFolderHistory[0] != alpha {
		t.Fatalf("uploaded files' folder did not move to the top of history: %v", a.uploadFolderHistory)
	}
	if len(a.transferTasks) == 0 {
		t.Fatal("confirming the files did not queue an upload")
	}
	upload := a.transferTasks[len(a.transferTasks)-1].payload.Upload
	want := []string{one, two}
	if upload == nil || !reflect.DeepEqual(upload.Paths, want) || upload.RemoteDir != "/work" {
		t.Fatalf("queued upload = %+v, want paths %v to /work", upload, want)
	}
}

func TestUploadPickerPathCrumbsNavigateAndEdit(t *testing.T) {
	a, b, tt, _, alpha, _ := uploadFolderDialogApp(t)
	a.uploadViaDialog(b)
	tt.Frame()
	if err := clickText(tt, "alpha"); err != nil {
		t.Fatalf("click history entry: %v", err)
	}
	tt.Frame()
	if err := clickText(tt, "nested"); err != nil {
		t.Fatalf("enter nested: %v", err)
	}
	tt.Frame()
	nested := filepath.Join(alpha, "nested")
	if a.uploadFolderDir != nested {
		t.Fatalf("current dir = %q, want %q", a.uploadFolderDir, nested)
	}

	// Every folder in the path is a real button, not plain text in a field.
	for _, target := range []string{alpha, nested} {
		if _, ok := tt.Find("路径 " + target); !ok {
			t.Fatalf("path crumb for %q is missing; texts = %q", target, tt.Texts())
		}
	}

	if err := tt.Click("路径 " + alpha); err != nil {
		t.Fatalf("click parent crumb: %v", err)
	}
	tt.Frame()
	if a.uploadFolderDir != alpha {
		t.Fatalf("parent crumb went to %q, want %q", a.uploadFolderDir, alpha)
	}
	if a.uploadFolderPathEdit {
		t.Fatal("clicking a parent crumb opened the editor instead of navigating")
	}

	if err := tt.Click("路径 " + alpha); err != nil {
		t.Fatalf("click current crumb: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.uploadFolderPathEdit {
		t.Fatal("clicking the current crumb did not open the path editor")
	}
	if info, ok := tt.Access("本机文件夹路径"); !ok || !info.Focused {
		t.Fatal("path editor did not take keyboard focus")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.uploadFolderPathEdit || a.uploadFolderInput != alpha {
		t.Fatalf("Escape should return to crumbs at %q; edit=%v input=%q", alpha, a.uploadFolderPathEdit, a.uploadFolderInput)
	}
}

func TestUploadPickerDeleteHistoryRow(t *testing.T) {
	a, b, tt, _, alpha, beta := uploadFolderDialogApp(t)
	a.uploadViaDialog(b)
	tt.Frame()
	if len(a.uploadFolderHistory) != 2 || a.uploadFolderDir != beta {
		t.Fatalf("unexpected initial history/path: %v at %q", a.uploadFolderHistory, a.uploadFolderDir)
	}

	if err := tt.Click("删除历史目录 " + beta); err != nil {
		t.Fatalf("click delete on beta: %v", err)
	}
	tt.Frame()
	if want := []string{alpha}; !reflect.DeepEqual(a.uploadFolderHistory, want) {
		t.Fatalf("history after deleting beta = %v, want %v", a.uploadFolderHistory, want)
	}
	if a.uploadFolderDir != beta {
		t.Fatalf("deleting history navigated away from %q to %q", beta, a.uploadFolderDir)
	}

	if err := clickText(tt, "alpha"); err != nil {
		t.Fatalf("click remaining history entry: %v", err)
	}
	tt.Frame()
	if err := tt.Click("删除历史目录 " + alpha); err != nil {
		t.Fatalf("click delete on alpha: %v", err)
	}
	tt.Frame()
	if len(a.uploadFolderHistory) != 0 {
		t.Fatalf("history should be empty, got %v", a.uploadFolderHistory)
	}
	if !tt.HasText("还没有上传记录") {
		t.Fatalf("empty history hint missing; texts = %q", tt.Texts())
	}
}

func TestUploadPickerQuickPlacesJumpToOneClickFolders(t *testing.T) {
	a, b, tt, _, _, _ := uploadFolderDialogApp(t)
	a.uploadViaDialog(b)
	tt.Frame()
	for _, want := range []string{"快速访问", "此电脑", "历史上传目录"} {
		if !tt.HasText(want) {
			t.Fatalf("picker sidebar is missing %q; texts = %q", want, tt.Texts())
		}
	}
	if len(a.uploadFolderPlaces) == 0 {
		t.Fatal("Windows-like quick places were not listed")
	}

	place := a.uploadFolderPlaces[0]
	if err := tt.Click("快速跳转到 " + place.name); err != nil {
		t.Fatalf("click quick place %q: %v", place.name, err)
	}
	tt.Frame()
	if want := filepath.Clean(place.path); a.uploadFolderDir != want {
		t.Fatalf("quick place %q went to %q, want %q", place.name, a.uploadFolderDir, want)
	}
	if a.uploadFolderErr != "" {
		t.Fatalf("quick place jump kept error %q", a.uploadFolderErr)
	}

	if len(a.uploadFolderDrives) == 0 {
		return
	}
	drive := a.uploadFolderDrives[0]
	if err := tt.Click("快速跳转到 " + drive.name); err != nil {
		t.Fatalf("click drive %q: %v", drive.name, err)
	}
	tt.Frame()
	if want := filepath.Clean(drive.path); a.uploadFolderDir != want {
		t.Fatalf("drive %q went to %q, want %q", drive.name, a.uploadFolderDir, want)
	}
	if a.uploadFolderErr != "" {
		t.Fatalf("drive jump kept error %q", a.uploadFolderErr)
	}
}

func TestUploadPickerShowsExplorerMetadataColumns(t *testing.T) {
	a, b, tt, _, alpha, _ := uploadFolderDialogApp(t)
	note := filepath.Join(alpha, "note.txt")
	if err := os.WriteFile(note, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2026, 3, 14, 9, 26, 0, 0, time.Local)
	if err := os.Chtimes(note, stamp, stamp); err != nil {
		t.Fatal(err)
	}

	a.uploadViaDialog(b)
	tt.Frame()
	if err := clickText(tt, "alpha"); err != nil {
		t.Fatalf("click history entry: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		"名称", "修改日期", "类型", "大小",
		"2026/03/14 09:26", "TXT 文件", "3 B",
		"nested", "文件夹",
	} {
		if !tt.HasText(want) {
			t.Fatalf("upload picker is missing %q; texts = %q", want, tt.Texts())
		}
	}
}

func TestUploadEntryMetadataLabels(t *testing.T) {
	for _, tc := range []struct {
		size int64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1 KB"},
		{1536, "1.5 KB"},
		{10 * 1024, "10 KB"},
		{1024 * 1024, "1 MB"},
		{15 * 1024 * 1024, "15 MB"},
	} {
		if got := uploadEntrySize(tc.size); got != tc.want {
			t.Errorf("uploadEntrySize(%d) = %q, want %q", tc.size, got, tc.want)
		}
	}
	for _, tc := range []struct {
		entry uploadFolderEntry
		want  string
	}{
		{uploadFolderEntry{name: "nested", dir: true}, "文件夹"},
		{uploadFolderEntry{name: "README.md"}, "MD 文件"},
		{uploadFolderEntry{name: "archive.tar.gz"}, "GZ 文件"},
		{uploadFolderEntry{name: "Makefile"}, "文件"},
	} {
		if got := uploadEntryType(tc.entry); got != tc.want {
			t.Errorf("uploadEntryType(%+v) = %q, want %q", tc.entry, got, tc.want)
		}
	}
}
