package app

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/egoist/mygo/plugins/terminal"
)

func addTestEditor(t *testing.T, a *App, b *fileBrowser, name, body string) *editorSession {
	t.Helper()
	local := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(local, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	buf := editor.NewBuffer(body)
	a.nextEditorID++
	es := &editorSession{
		id:       a.nextEditorID,
		termID:   b.termID,
		browser:  b,
		name:     name,
		remote:   path.Join("/", name),
		local:    local,
		buffer:   buf,
		state:    a.newEditorState(buf),
		baseSize: int64(len(body)),
		baseMod:  time.Now(),
	}
	a.editorSessions = append(a.editorSessions, es)
	a.editorIndex = len(a.editorSessions) - 1
	return es
}

func TestEditorWindowShowsMultipleFilesAsTabs(t *testing.T) {
	a, b, _ := newRemoteDockApp(t)
	addTestEditor(t, a, b, "notes.txt", "notes\n")
	addTestEditor(t, a, b, "config.yaml", "port: 22\n")
	tt := ui.NewTester(a.editorWindowView, 1200, 780)
	tt.Frame()

	for _, want := range []string{"2 个文件", "编辑文件 notes.txt", "编辑文件 config.yaml"} {
		if !tt.HasText(want) {
			t.Fatalf("editor window missing %q; texts = %q", want, tt.Texts())
		}
	}
	if got := a.activeEditor(); got == nil || got.name != "config.yaml" {
		t.Fatalf("active editor = %#v, want config.yaml", got)
	}

	if err := tt.Click("编辑文件 notes.txt"); err != nil {
		t.Fatalf("switch editor tab: %v", err)
	}
	tt.Frame()
	if got := a.activeEditor(); got == nil || got.name != "notes.txt" {
		t.Fatalf("active editor after tab click = %#v, want notes.txt", got)
	}
	if !tt.HasText("/notes.txt") {
		t.Fatalf("active file path is not shown; texts = %q", tt.Texts())
	}
}

func TestEditorSessionsDoNotCoverFileDock(t *testing.T) {
	a, b, tt := newRemoteDockApp(t)
	addTestEditor(t, a, b, "config.yaml", "port: 22\n")
	tt.Frame()

	if _, ok := tt.Find("config.yaml"); ok {
		t.Fatalf("the editor must live in its own window; texts = %q", tt.Texts())
	}
	if _, ok := tt.Find("notes.txt"); !ok {
		t.Fatalf("file row missing; texts = %q", tt.Texts())
	}

	if err := tt.Click("notes.txt"); err != nil {
		t.Fatalf("click file with the editor open: %v", err)
	}
	tt.Frame()
	if b.remoteSel != 1 {
		t.Fatalf("remote selection = %d, want notes.txt at row 1", b.remoteSel)
	}
}

func TestEditorWrapToggleSyncsOpenEditors(t *testing.T) {
	a, b, _ := newRemoteDockApp(t)
	a.settings.EditorWrap = true
	first := addTestEditor(t, a, b, "notes.txt", "notes\n")
	second := addTestEditor(t, a, b, "config.yaml", "port: 22\n")

	tt := ui.NewTester(a.editorWindowView, 1200, 780)
	tt.Frame()
	if !tt.HasText("自动换行") {
		t.Fatalf("wrap action missing; texts = %q", tt.Texts())
	}

	if err := tt.Click("自动换行"); err != nil {
		t.Fatalf("click wrap action: %v", err)
	}
	tt.Frame()
	if a.settings.EditorWrap || first.state.SoftWrap || second.state.SoftWrap {
		t.Fatalf("wrap not disabled together: setting=%v first=%v second=%v",
			a.settings.EditorWrap, first.state.SoftWrap, second.state.SoftWrap)
	}

	tt.Key(ui.Alt, ui.KeyZ)
	tt.Frame()
	if !a.settings.EditorWrap || !first.state.SoftWrap || !second.state.SoftWrap {
		t.Fatalf("Alt+Z did not enable wrap: setting=%v first=%v second=%v",
			a.settings.EditorWrap, first.state.SoftWrap, second.state.SoftWrap)
	}
}

func TestEditorWrapChangesLineLayout(t *testing.T) {
	a, b, _ := newRemoteDockApp(t)
	a.settings.EditorWrap = false
	es := addTestEditor(t, a, b, "long.log", strings.Repeat("0123456789", 30)+"\nsecond\n")

	tt := ui.NewTester(a.editorWindowView, 720, 480)
	tt.Frame()
	withoutWrap := es.state.LineTop(1)

	a.setEditorWrap(true)
	for range 4 {
		tt.Frame()
	}
	withWrap := es.state.LineTop(1)
	if withWrap <= withoutWrap {
		t.Fatalf("wrapped second line top = %v, unwrapped = %v; long line did not wrap",
			withWrap, withoutWrap)
	}
}

func TestEditorThemeUsesTerminalPalette(t *testing.T) {
	a := New()
	a.settings.TerminalScheme = ""
	a.settings.Theme = 1
	dark, _ := a.defaultTermThemes()
	dark.Palette[14] = ui.Hex("#6DD6FF")
	dark.Foreground = ui.Hex("#DDEEFF")
	dark.Background = ui.Hex("#101418")

	theme := editorThemeFromTerminal(dark)
	if theme.Background != dark.Background || theme.Text != dark.Foreground {
		t.Fatalf("editor surface does not follow terminal: bg=%v text=%v", theme.Background, theme.Text)
	}
	if got := theme.Tokens[editor.TokenFunction].Color; got != ui.Hex("#6DD6FF") {
		t.Fatalf("function token = %v, want terminal cyan #6DD6FF", got)
	}
}

func TestEditorThemeKeepsLowContrastTokensReadable(t *testing.T) {
	th := terminal.DarkTheme()
	th.Background = ui.Hex("#202020")
	th.Palette[1] = ui.Hex("#242424")
	th.Foreground = ui.Hex("#DDDDDD")

	theme := editorThemeFromTerminal(th)
	if got := colorContrast(theme.Tokens[editor.TokenKeyword].Color, th.Background); got < 2.9 {
		t.Fatalf("keyword contrast = %.2f, want readable text", got)
	}
}

func TestEditorTabCloseKeepsOtherFilesOpen(t *testing.T) {
	a, b, _ := newRemoteDockApp(t)
	addTestEditor(t, a, b, "notes.txt", "notes\n")
	addTestEditor(t, a, b, "config.yaml", "port: 22\n")
	tt := ui.NewTester(a.editorWindowView, 1200, 780)
	tt.Frame()

	if err := tt.Click("关闭编辑文件 notes.txt"); err != nil {
		t.Fatalf("close editor tab: %v", err)
	}
	tt.Frame()
	if len(a.editorSessions) != 1 {
		t.Fatalf("editor sessions = %d, want 1", len(a.editorSessions))
	}
	if got := a.activeEditor(); got == nil || got.name != "config.yaml" {
		t.Fatalf("active editor after closing a tab = %#v, want config.yaml", got)
	}
	if !tt.HasText("config.yaml") {
		t.Fatalf("remaining file title missing; texts = %q", tt.Texts())
	}
}
