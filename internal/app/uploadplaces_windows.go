//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// uploadQuickPlaces asks Windows for the real locations of the user's common
// folders. This follows redirected folders such as OneDrive Desktop and
// Downloads, which simply joining paths under the home directory would miss.
func uploadQuickPlaces() []uploadPlace {
	specs := []struct {
		name string
		kind string
		id   *windows.KNOWNFOLDERID
	}{
		{"主目录", "home", windows.FOLDERID_Profile},
		{"桌面", "desktop", windows.FOLDERID_Desktop},
		{"下载", "downloads", windows.FOLDERID_Downloads},
		{"文档", "documents", windows.FOLDERID_Documents},
		{"图片", "pictures", windows.FOLDERID_Pictures},
	}
	out := make([]uploadPlace, 0, len(specs))
	seen := map[string]bool{}
	for _, spec := range specs {
		path, err := windows.KnownFolderPath(spec.id, windows.KF_FLAG_DEFAULT)
		if err != nil || path == "" {
			continue
		}
		path = filepath.Clean(path)
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		key := uploadFolderKey(path)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, uploadPlace{name: spec.name, path: path, kind: spec.kind})
	}
	return out
}

// uploadLocalDrives lists the drive roots Windows currently has, in letter
// order, so another disk is one click away rather than something to type.
func uploadLocalDrives() []uploadPlace {
	mask, err := windows.GetLogicalDrives()
	if err != nil || mask == 0 {
		return nil
	}
	out := make([]uploadPlace, 0, 4)
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		ptr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		switch windows.GetDriveType(ptr) {
		case windows.DRIVE_NO_ROOT_DIR, windows.DRIVE_UNKNOWN:
			continue
		}
		name := strings.TrimSuffix(root, `\`)
		out = append(out, uploadPlace{name: name, path: root, kind: "drive"})
	}
	return out
}
