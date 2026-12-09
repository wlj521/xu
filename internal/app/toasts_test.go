package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStatusToastUpdatesInPlaceAtTopRight(t *testing.T) {
	a := New()
	a.stop()
	tt := ui.NewTester(a.View, 1440, 900)

	a.status = "正在删除 old.conf…"
	tt.Frame()
	if !tt.HasText("正在删除 old.conf…") {
		t.Fatalf("progress toast missing; texts = %q", tt.Texts())
	}

	a.status = "已删除 old.conf"
	tt.Frame()
	if !tt.HasText("已删除 old.conf") {
		t.Fatalf("completion toast missing; texts = %q", tt.Texts())
	}
	if tt.HasText("正在删除 old.conf…") {
		t.Fatalf("progress toast was not replaced; texts = %q", tt.Texts())
	}

	box, ok := tt.Find("已删除 old.conf")
	if !ok {
		t.Fatalf("completion toast cannot be located; texts = %q", tt.Texts())
	}
	if box.X < 1100 || box.X+box.W < 1400 || box.Y < 60 || box.Y > 120 {
		t.Fatalf("toast is not at the top right below the tab strip: %+v", box)
	}

	a.status = ""
	tt.Frame()
	if tt.HasText("已删除 old.conf") {
		t.Fatalf("cleared status toast stayed visible; texts = %q", tt.Texts())
	}
}
