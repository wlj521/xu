//go:build !windows

package app

import (
	"os"
	"path/filepath"
)

func uploadQuickPlaces() []uploadPlace {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	specs := []struct {
		name string
		kind string
		dir  string
	}{
		{"主目录", "home", home},
		{"桌面", "desktop", filepath.Join(home, "Desktop")},
		{"下载", "downloads", filepath.Join(home, "Downloads")},
		{"文档", "documents", filepath.Join(home, "Documents")},
		{"图片", "pictures", filepath.Join(home, "Pictures")},
	}
	out := make([]uploadPlace, 0, len(specs))
	for _, spec := range specs {
		info, err := os.Stat(spec.dir)
		if err != nil || !info.IsDir() {
			continue
		}
		out = append(out, uploadPlace{name: spec.name, path: spec.dir, kind: spec.kind})
	}
	return out
}

func uploadLocalDrives() []uploadPlace {
	return []uploadPlace{{name: "根目录", path: string(filepath.Separator), kind: "drive"}}
}
