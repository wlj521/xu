//go:build windows

package app

import "golang.org/x/sys/windows/registry"

const fontsRegistryPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`

// defaultUIFontFamily is Windows 11's interface text face, as WinUI uses it;
// Windows 10 falls back to Segoe UI when it is missing.
func defaultUIFontFamily() string { return "Segoe UI Variable Text" }

func systemFontFamilies() []string {
	var names []string
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		key, err := registry.OpenKey(root, fontsRegistryPath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		values, err := key.ReadValueNames(-1)
		_ = key.Close()
		if err == nil {
			names = append(names, values...)
		}
	}
	if len(names) == 0 {
		return fallbackFontFamilies
	}
	return names
}

var fallbackFontFamilies = []string{
	"Cascadia Code",
	"Cascadia Mono",
	"Consolas",
	"Courier New",
	"Lucida Console",
}
