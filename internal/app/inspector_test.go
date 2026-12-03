package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xu/internal/monitorx"
	"xu/internal/sshx"
)

func TestInspectorRendersSSH(t *testing.T) {
	a := New()
	a.formOpen = false
	a.bottomFiles = false
	a.terms = []*termSession{{
		ID:    1,
		Title: "root@test",
		profile: sshx.Profile{
			Host:     "test",
			Port:     22,
			Username: "root",
		},
	}}
	a.activeTerm = 0

	now := time.Now()
	samples := make([]monitorx.Sample, 0, 5)
	for i := 0; i < 5; i++ {
		samples = append(samples, monitorx.Sample{
			At:        now.Add(time.Duration(i) * 2 * time.Second),
			CPU:       float64(12 + i*3),
			MemUsed:   700 << 20,
			MemTotal:  1 << 30,
			SwapUsed:  20 << 20,
			SwapTotal: 512 << 20,
			DiskUsed:  10 << 30,
			DiskTotal: 40 << 30,
			Disks: []monitorx.Disk{
				{Mount: "/", Used: 10 << 30, Total: 40 << 30},
				{Mount: "/boot", Used: 500 << 20, Total: 1 << 30},
			},
			RxRate:    1024 * float64(i+1),
			TxRate:    512 * float64(i+1),
			LatencyMs: 14,
			Interfaces: []monitorx.Interface{
				{Name: "eth0", RxRate: 1024 * float64(i+1), TxRate: 512 * float64(i+1)},
			},
			Load1:     0.5,
			CPUs:      4,
			OS:        "Ubuntu 22.04.4 LTS",
			Kernel:    "Linux 5.15.0-91-generic",
			UptimeSec: 35444321,
			Processes: []monitorx.Process{
				{Name: "java", RSS: 1800 << 20, CPU: 11.3},
				{Name: "mysqld", RSS: 113 << 20, CPU: 3.7},
			},
		})
	}
	a.monitors[1] = &monitorState{termID: 1, samples: samples}

	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{
		"CPU 使用率", "内存", "交换", "网络", "全部网卡", "延迟 · PING", "SSH RTT · 14 ms",
		"磁盘", "/boot", "进程", "主机", "java", "11.3%",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts = %q", want, tt.Texts())
		}
	}

	if err := tt.Click("选择网卡"); err != nil {
		t.Fatalf("open the interface picker: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("eth0"); err != nil {
		t.Fatalf("choose eth0: %v", err)
	}
	tt.Frame()
	if a.netIface[1] != "eth0" || !tt.HasText("eth0") {
		t.Fatalf("interface selection = %q, texts = %q", a.netIface[1], tt.Texts())
	}
	for _, gone := range []string{"概览", "连接信息"} {
		if tt.HasText(gone) {
			t.Fatalf("inspector still has obsolete tab %q", gone)
		}
	}
}

func TestLocalInspectorOffersConnectionManager(t *testing.T) {
	a := New()
	a.stop()
	a.terms = []*termSession{{ID: 1, Title: "PowerShell 7", local: true}}
	a.syncTabs()

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	if !tt.HasText("连接管理") {
		t.Fatalf("local monitor has no connection manager action; texts = %q", tt.Texts())
	}
	if err := tt.Click("连接管理"); err != nil {
		t.Fatalf("click 连接管理: %v", err)
	}
	if !a.managerOpen {
		t.Fatal("the local monitor action must open the connection manager")
	}
}

func TestSettingsAboutShowsGitHub(t *testing.T) {
	a := New()
	a.openSettings()
	a.settingsSection = 5

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	for _, want := range []string{"GitHub", "在浏览器打开 GitHub", "检查更新"} {
		if !tt.HasText(want) {
			t.Fatalf("about section is missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText(githubURL) {
		t.Fatalf("about section should not print the URL; texts = %q", tt.Texts())
	}
}

func TestMountLabelKeepsTail(t *testing.T) {
	for _, tc := range []struct{ mount, want string }{
		{"/", "/"},
		{"/boot/efi", "/boot/efi"},
		{"/var/lib/docker", "…/lib/docker"},
		{"/var/lib/containerd", "…/containerd"},
		{"/run/user/1000", "…/user/1000"},
		{"/var/lib/docker/overlay2/abc/merged", "…/abc/merged"},
	} {
		if got := mountLabel(tc.mount, 12); got != tc.want {
			t.Errorf("mountLabel(%q) = %q, want %q", tc.mount, got, tc.want)
		}
	}
}

func TestGroupProcessesMergesSameName(t *testing.T) {
	groups := groupProcesses([]monitorx.Process{
		{Name: "postgres", RSS: 3 << 30, CPU: 1.5},
		{Name: "java", RSS: 1 << 30, CPU: 2.5},
		{Name: "postgres", RSS: 2 << 30, CPU: 2.5},
	})
	if len(groups) != 2 {
		t.Fatalf("groups = %+v", groups)
	}
	if groups[0].name != "postgres" || groups[0].count != 2 ||
		groups[0].rss != 5<<30 || groups[0].cpu != 4 {
		t.Fatalf("first group = %+v", groups[0])
	}
	if groups[1].name != "java" || groups[1].count != 1 {
		t.Fatalf("second group = %+v", groups[1])
	}
}

func TestInspectorDisksExpand(t *testing.T) {
	a := New()
	a.stop()
	a.terms = []*termSession{{
		ID: 1, Title: "root@test",
		profile: sshx.Profile{Host: "test", Port: 22, Username: "root"},
	}}
	a.activeTerm = 0
	now := time.Now()
	a.monitors[1] = &monitorState{termID: 1, samples: []monitorx.Sample{{
		At: now, CPUs: 4, MemUsed: 1 << 30, MemTotal: 2 << 30,
		RxRate: 1024, TxRate: 2048, LatencyMs: 12,
		Disks: []monitorx.Disk{
			{Mount: "/", Used: 10 << 30, Total: 40 << 30},
			{Mount: "/boot", Used: 1 << 30, Total: 2 << 30},
			{Mount: "/data", Used: 5 << 30, Total: 20 << 30},
			{Mount: "/srv/media", Used: 2 << 30, Total: 8 << 30},
			{Mount: "/home", Used: 1 << 30, Total: 4 << 30},
			{Mount: "/mnt/backup", Used: 3 << 30, Total: 9 << 30},
			{Mount: "/opt", Used: 2 << 30, Total: 10 << 30},
			{Mount: "/srv/logs", Used: 1 << 30, Total: 12 << 30},
			{Mount: "/var/log", Used: 1 << 30, Total: 3 << 30},
		},
	}}}

	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("显示全部 9 个挂载点") {
		t.Fatalf("disk expander missing; texts = %q", tt.Texts())
	}
	if tt.HasText("/var/log") {
		t.Fatalf("the ninth mount shows before expanding; texts = %q", tt.Texts())
	}
	if err := tt.Click("显示全部 9 个挂载点"); err != nil {
		t.Fatalf("expand the disk list: %v", err)
	}
	tt.Frame()
	if !a.diskMore[1] || !tt.HasText("/var/log") || !tt.HasText("/srv/logs") {
		t.Fatalf("expanded disks = %v, texts = %q", a.diskMore, tt.Texts())
	}
}

func TestMonitorCardsKeepHeightWhileSampling(t *testing.T) {
	heights := func(n int) (float32, float32) {
		a := New()
		a.stop()
		a.terms = []*termSession{{
			ID: 1, Title: "root@test",
			profile: sshx.Profile{Host: "test", Port: 22, Username: "root"},
		}}
		a.activeTerm = 0
		now := time.Now()
		samples := make([]monitorx.Sample, n)
		for i := range samples {
			samples[i] = monitorx.Sample{
				At: now.Add(time.Duration(i) * 2 * time.Second), CPUs: 4,
				MemUsed: 1 << 30, MemTotal: 2 << 30,
				RxRate: 1024, TxRate: 2048, LatencyMs: 12,
			}
		}
		a.monitors[1] = &monitorState{termID: 1, samples: samples}

		tt := ui.NewTester(a.View, 1280, 800)
		tt.Frame()
		ping, ok := tt.Find("延迟 · PING")
		if !ok {
			t.Fatalf("ping header not found; texts = %q", tt.Texts())
		}
		disk, ok := tt.Find("磁盘")
		if !ok {
			t.Fatalf("disk header not found; texts = %q", tt.Texts())
		}
		return ping.Y, disk.Y
	}
	pingOne, diskOne := heights(1)
	pingMany, diskMany := heights(30)
	if pingOne != pingMany {
		t.Fatalf("network card changes height while sampling: ping y %.1f → %.1f", pingOne, pingMany)
	}
	if diskOne != diskMany {
		t.Fatalf("ping card changes height while sampling: disk y %.1f → %.1f", diskOne, diskMany)
	}
}
