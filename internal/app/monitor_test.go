package app

import (
	"testing"
	"time"

	"xu/internal/monitorx"
)

func TestDockTabsAndCollapse(t *testing.T) {
	a, _, tt := newRemoteDockApp(t)
	for _, want := range []string{"文件", "隧道", "命令", "文件名"} {
		if !tt.HasText(want) {
			t.Fatalf("dock missing %q; texts = %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("传输"); ok {
		t.Fatalf("the transfer tab must move to the title bar; texts = %q", tt.Texts())
	}

	a.toggleDock()
	tt.Frame()
	if a.bottomFiles {
		t.Fatal("dock should be collapsed")
	}
	if tt.HasText("文件名") {
		t.Fatal("collapsed dock should hide its panel")
	}

	a.setDockTab(dockTransfers)
	tt.Frame()
	if !a.transferOpen {
		t.Fatal("the transfer tab should open the top-right popup")
	}
	if !tt.HasText("暂无传输任务") {
		t.Fatalf("transfers panel missing; texts = %q", tt.Texts())
	}
}

func TestRateAxisLabels(t *testing.T) {
	if got := rateTickLabel(0); got != "0" {
		t.Fatalf("zero label = %q", got)
	}
	if got := rateTickLabel(262144); got != "256 KiB/s" {
		t.Fatalf("256 KiB label = %q", got)
	}
	if got := rateTickLabel(2 << 20); got != "2 MiB/s" {
		t.Fatalf("2 MiB label = %q", got)
	}
	if got := rateCeiling(200000); got != 262144 {
		t.Fatalf("ceiling = %v, want 262144", got)
	}
}

func TestSampleSpanLabel(t *testing.T) {
	now := time.Now()
	mk := func(span time.Duration) []monitorx.Sample {
		return []monitorx.Sample{{At: now.Add(-span)}, {At: now}}
	}
	for _, tc := range []struct {
		span time.Duration
		want string
	}{
		{58 * time.Second, "近 1 分钟"},
		{2 * time.Minute, "近 2 分钟"},
		{6 * time.Minute, "近 6 分钟"},
	} {
		if got := sampleSpanLabel(mk(tc.span)); got != tc.want {
			t.Fatalf("span %v = %q, want %q", tc.span, got, tc.want)
		}
	}
}
