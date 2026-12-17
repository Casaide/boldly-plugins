package survey

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// App is an installed app.
type App struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	From    string `json:"from"`
}

// Apps are the apps installed on this machine: /Applications on a Mac; desktop entries,
// Flatpaks and Snaps on Linux.
func Apps(ctx context.Context) []App {
	var out []App
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, dir := range []string{"/Applications", "/Applications/Utilities", filepath.Join(home, "Applications")} {
			ms, _ := filepath.Glob(filepath.Join(dir, "*.app"))
			for _, m := range ms {
				name := strings.TrimSuffix(filepath.Base(m), ".app")
				out = append(out, App{ID: m, Name: name, Version: plistVersion(m), From: dir})
			}
		}
	case "linux":
		seen := map[string]bool{}
		for _, dir := range []string{"/usr/share/applications", "/var/lib/flatpak/exports/share/applications", "/var/lib/snapd/desktop/applications"} {
			ds, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
			for _, d := range ds {
				name, hidden := desktopName(d)
				if name == "" || hidden || seen[name] {
					continue
				}
				seen[name] = true
				out = append(out, App{ID: d, Name: name, From: dir})
			}
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if b, err := exec.CommandContext(ctx, "dpkg-query", "-W", "-f", "${Package}\t${Version}\n", "jellyfin-server", "kodi", "plexmediaserver", "netdata", "tailscale", "docker-ce", "docker.io", "calibre", "samba").Output(); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				n, v, ok := strings.Cut(l, "\t")
				if ok && v != "" && !seen[n] {
					out = append(out, App{ID: "dpkg:" + n, Name: n, Version: v, From: "package"})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

var versionKey = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]*)</string>`)

// plistVersion reads an app's version from its Info.plist when it is XML (most are).
func plistVersion(app string) string {
	b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	if m := versionKey.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

func desktopName(path string) (name string, hidden bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", true
	}
	in := false
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[Desktop Entry]"
			continue
		}
		if !in {
			continue
		}
		switch {
		case strings.HasPrefix(l, "Name=") && name == "":
			name = l[5:]
		case l == "NoDisplay=true", l == "Hidden=true":
			hidden = true
		}
	}
	return name, hidden
}
