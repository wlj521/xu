package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
)

// writeTree lays out dir/a.txt, dir/sub/b.txt and dir/sub/deep/c.txt.
func writeTree(t *testing.T, dir string) {
	t.Helper()
	for _, p := range []string{"a.txt", "sub/b.txt", "sub/deep/c.txt", "sub/deep/d.txt"} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRemoveTreeStopsWhenCancelled(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "proj")
	writeTree(t, target)
	client := newTestSFTP(t, dir)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := removeTree(ctx, true, client, "proj", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled removeTree error = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("a cancelled delete must not remove anything: %v", err)
	}
}

// newTestSFTP pairs a client with an in-process SFTP server rooted at dir, so
// the remote path of a delete runs against a real SFTP protocol.
func newTestSFTP(t *testing.T, dir string) *sftp.Client {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	srv, err := sftp.NewServer(serverConn, sftp.WithServerWorkingDirectory(dir))
	if err != nil {
		t.Fatalf("sftp server: %v", err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = serverConn.Close()
	})

	client, err := sftp.NewClientPipe(clientConn, clientConn)
	if err != nil {
		t.Fatalf("sftp client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// TestRemoveTreeRemoteFolderWithChildren is the remote half of the same
// regression: SFTP's RMDIR refuses a folder that is not empty, so the delete
// has to walk the tree entry by entry.
func TestRemoveTreeRemoteFolderWithChildren(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, filepath.Join(dir, "admin.old-20261111-152628"))
	client := newTestSFTP(t, dir)

	removed, err := removeTree(context.Background(), true, client, "admin.old-20261111-152628", nil)
	if err != nil {
		t.Fatalf("removeTree: %v", err)
	}
	if removed != 7 {
		t.Fatalf("removed %d entries, want 7", removed)
	}
	if _, err := client.Stat("admin.old-20261111-152628"); !os.IsNotExist(err) {
		t.Fatalf("remote folder still there: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("temp dir not empty after delete: %v %v", entries, err)
	}
}

func TestRemoveTreeRemoteEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	client := newTestSFTP(t, dir)

	if _, err := removeTree(context.Background(), true, client, "empty", nil); err != nil {
		t.Fatalf("removeTree: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "empty")); !os.IsNotExist(err) {
		t.Fatalf("folder still there: %v", err)
	}
}

func TestRemoveTreeRemoteFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.log"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := newTestSFTP(t, dir)

	removed, err := removeTree(context.Background(), true, client, "old.log", nil)
	if err != nil {
		t.Fatalf("removeTree: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed %d entries, want 1", removed)
	}
}

// TestQuickRemoveRemoteFolderFallback is the quick menu path when no SSH
// connection is at hand: the SFTP walk still removes the folder with
// everything inside it, because SFTP's RMDIR alone refuses a non-empty one.
func TestQuickRemoveRemoteFolderFallback(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, filepath.Join(dir, "admin.old-20261111-152628"))
	client := newTestSFTP(t, dir)

	if err := remoteQuickRemove(context.Background(), nil, client, "admin.old-20261111-152628"); err != nil {
		t.Fatalf("remoteQuickRemove folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "admin.old-20261111-152628")); !os.IsNotExist(err) {
		t.Fatalf("folder still there: %v", err)
	}
}

// TestShellQuote pins the quoting that keeps rm -rf pointed at the entry the
// user picked, including a path that itself contains a quote.
func TestShellQuote(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"/var/log/app.log", `'/var/log/app.log'`, true},
		{"/home/o'neil", `'/home/o'\''neil'`, true},
		{"/tmp/a b", `'/tmp/a b'`, true},
		{"", "", false},
		{"/tmp/a\nb", "", false},
		{"/tmp/a\rb", "", false},
		{"/tmp/a\x00b", "", false},
	}
	for _, c := range cases {
		got, ok := shellQuote(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("shellQuote(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestDeleteDialogShowsRemoteTarget(t *testing.T) {
	a, b, tt := newRemoteDockApp(t)
	b.client = newTestSFTP(t, t.TempDir())
	b.remoteEntries = []os.FileInfo{fakeInfo{name: "logs", dir: true}}
	b.remoteSel = 0
	tt.Frame()

	a.deleteSelected(b, true)
	tt.Frame()

	if !tt.HasText("删除文件夹") || !tt.HasText("远端 · SFTP") {
		t.Fatalf("remote delete dialog missing its header; texts = %q", tt.Texts())
	}
	// The dialog names the folder it is about and the directory it is in.
	if !tt.HasText("logs") || !tt.HasText("位于 "+b.remoteDir) {
		t.Fatalf("remote delete dialog missing the target or its folder; texts = %q", tt.Texts())
	}
	a.closeDelete()
	if a.delOpen || a.delTarget != nil {
		t.Fatalf("closeDelete left delete state behind")
	}
}

func TestDeleteSelectedUsesMultiSelection(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		writeTree(t, filepath.Join(dir, "sub", name))
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := New()
	a.stop()
	a.terms = []*termSession{{ID: 1, Title: "root@test"}}
	a.syncTabs()
	a.bottomFiles = true

	client := newTestSFTP(t, dir)
	b := newFileBrowser(1, client, dir, "/")
	b.remoteRootOnly = false
	b.remoteDir = "sub"
	b.loadRemote()
	a.browsers[1] = b
	b.remoteSelection.Add(remoteFileKey("alpha"))
	b.remoteSelection.Add(remoteFileKey("beta"))
	b.remoteSel = -1

	a.deleteSelected(b, true)
	dt := a.delTarget
	if dt == nil || dt.count() != 2 || !dt.hasDir() {
		t.Fatalf("delete target = %+v, want two folders", dt)
	}
	if dt.title() != "删除 2 个项目" || dt.label() != "2 个项目" {
		t.Fatalf("delete labels = %q / %q", dt.title(), dt.label())
	}

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	for _, want := range []string{
		"删除 2 个项目", "2 个项目", "alpha", "beta",
		"位于 " + shortenMiddle("sub", 58),
		"文件夹及其中的全部内容都会被删除。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("multi-delete dialog missing %q; texts = %q", want, tt.Texts())
		}
	}
	for _, name := range []string{"alpha", "beta"} {
		if _, err := os.Stat(filepath.Join(dir, "sub", name)); err != nil {
			t.Fatalf("dialog removed %s before confirmation: %v", name, err)
		}
	}
}

func TestRemoveTargetsRemoteBatchSkipsMissing(t *testing.T) {
	dir := t.TempDir()
	alpha := filepath.Join(dir, "alpha")
	beta := filepath.Join(dir, "beta")
	writeTree(t, alpha)
	writeTree(t, beta)
	client := newTestSFTP(t, dir)

	removed, failed, err := removeTargets(context.Background(), true, client, []string{"alpha", "beta"}, nil)
	if err != nil || failed != "" {
		t.Fatalf("removeTargets failed=%q err=%v", failed, err)
	}
	if removed != 14 {
		t.Fatalf("removed %d entries, want 14", removed)
	}
	for _, target := range []string{alpha, beta} {
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", target, err)
		}
	}

	// A retry after the first batch already deleted both targets must not
	// fail on the missing entries.
	removed, failed, err = removeTargets(context.Background(), true, client, []string{"alpha", "beta"}, nil)
	if err != nil || failed != "" || removed != 0 {
		t.Fatalf("retry removed=%d failed=%q err=%v", removed, failed, err)
	}
}

func TestRemoveTargetsRemoteBatch(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, filepath.Join(dir, "alpha"))
	writeTree(t, filepath.Join(dir, "beta"))
	client := newTestSFTP(t, dir)

	removed, failed, err := removeTargets(context.Background(), true, client, []string{"alpha", "beta"}, nil)
	if err != nil || failed != "" {
		t.Fatalf("remote removeTargets failed=%q err=%v", failed, err)
	}
	if removed != 14 {
		t.Fatalf("remote removed %d entries, want 14", removed)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("remote batch left entries: %v %v", entries, err)
	}
}

func TestDeleteStartWithoutTarget(t *testing.T) {
	a := New()
	a.stop()
	a.startDelete()
	if a.delErr == "" {
		t.Fatalf("delete without a target must report an error")
	}
}

func TestDescribeDeleteError(t *testing.T) {
	target := "/projects/jt808/admin.old-20261111-152628"
	same := &os.PathError{Op: "remove", Path: target, Err: errors.New(`sftp: "Failure" (SSH_FX_FAILURE)`)}
	if got, want := describeDeleteError(same, target), `sftp: "Failure" (SSH_FX_FAILURE)`; got != want {
		t.Fatalf("describeDeleteError(same) = %q, want %q", got, want)
	}

	child := &os.PathError{Op: "remove", Path: target + "/a.txt", Err: errors.New("denied")}
	if got := describeDeleteError(child, target); got != target+"/a.txt: denied" {
		t.Fatalf("describeDeleteError(child) = %q", got)
	}

	if got := describeDeleteError(errors.New("boom"), target); got != "boom" {
		t.Fatalf("describeDeleteError(plain) = %q", got)
	}
}
