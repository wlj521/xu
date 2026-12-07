package app

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"xu/internal/store"
)

func TestTruncateCommandOutputKeepsBinaryPrefix(t *testing.T) {
	limit := 64 << 10
	text := strings.Repeat("a", 8) + string([]byte{0xff}) + strings.Repeat("b", limit)
	got := truncateCommandOutput(text, limit)
	if len(got) < limit {
		t.Fatalf("binary output was cut to %d bytes, want about %d", len(got), limit)
	}
	if !strings.HasSuffix(got, "（输出已截断）") {
		t.Fatalf("missing truncation marker: %q", got[max(0, len(got)-32):])
	}
}

func TestTruncateCommandOutputDoesNotSplitRune(t *testing.T) {
	limit := 64 << 10
	text := strings.Repeat("a", limit-1) + "界" + strings.Repeat("b", 32)
	got := truncateCommandOutput(text, limit)
	prefix := strings.TrimSuffix(got, "\n…（输出已截断）")
	if !utf8.ValidString(prefix) {
		t.Fatalf("output prefix ends with a partial rune: %q", prefix[max(0, len(prefix)-8):])
	}
}

func TestBatchPanelRendersInDock(t *testing.T) {
	a := New()
	a.formOpen = false
	a.profiles = []store.Profile{{ID: 1, Name: "test-server"}}
	a.terms = []*termSession{{ID: 1, Title: "test-server"}}
	a.activeTerm = 0
	a.bottomFiles = true
	a.openBatch()

	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()

	for _, want := range []string{"批量命令", "目标 1 / 1", "执行", "执行结果会显示在这里"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts = %q", want, tt.Texts())
		}
	}
}
