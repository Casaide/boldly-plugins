package survey

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// KnownTool is a command-line tool survey looks for, and what it is good for.
type KnownTool struct {
	Name string
	Kind string
	What string
	// Version are the args that make it print its version; nil skips asking.
	Version []string
	// Reads says it only reads, so tool.read may run it without holding the step back.
	Reads bool
	// Plugin is a plugin that does what it does, properly.
	Plugin string
}

// Tools are the tools survey knows. Any other program on the path is listed by tool.list
// with all: true.
var Tools = []KnownTool{
	{"ffmpeg", "media", "Converts and cuts video and audio, makes thumbnails", []string{"-version"}, false, ""},
	{"ffprobe", "media", "Says what is in a video: length, codecs, size", []string{"-version"}, true, ""},
	{"mpv", "media", "Plays video and audio", []string{"--version"}, false, ""},
	{"vlc", "media", "Plays video and audio", []string{"--version"}, false, ""},
	{"yt-dlp", "media", "Downloads video from websites", []string{"--version"}, false, ""},
	{"exiftool", "photos", "Reads and writes photo dates and details", []string{"-ver"}, true, ""},
	{"magick", "photos", "Resizes and converts pictures (ImageMagick)", []string{"-version"}, false, ""},
	{"convert", "photos", "Resizes and converts pictures (ImageMagick)", []string{"-version"}, false, ""},
	{"vips", "photos", "Fast picture resizing", []string{"--version"}, false, ""},
	{"sips", "photos", "Resizes and converts pictures (macOS)", nil, false, ""},
	{"tesseract", "documents", "Reads text out of scans (OCR)", []string{"--version"}, true, ""},
	{"pandoc", "documents", "Converts documents between formats", []string{"--version"}, false, ""},
	{"ebook-convert", "documents", "Converts e-books (Calibre)", []string{"--version"}, false, ""},
	{"pdftotext", "documents", "Text out of PDFs", []string{"-v"}, true, ""},
	{"whisper", "ai", "Turns speech into text", nil, false, ""},
	{"whisper-cli", "ai", "Turns speech into text (whisper.cpp)", nil, false, ""},
	{"ollama", "ai", "Runs language models locally", []string{"--version"}, false, ""},
	{"say", "speech", "Speaks text aloud (macOS)", nil, false, ""},
	{"espeak-ng", "speech", "Speaks text aloud", []string{"--version"}, false, ""},
	{"nmap", "network", "Finds machines and what they serve", []string{"--version"}, false, "survey"},
	{"tailscale", "network", "The tailnet: its machines, and sharing files to them", []string{"version"}, true, "survey"},
	{"arp-scan", "network", "Every device on the local network", []string{"--version"}, false, ""},
	{"avahi-browse", "network", "Devices that announce themselves (printers, TVs)", nil, true, ""},
	{"dns-sd", "network", "Devices that announce themselves (macOS)", nil, true, ""},
	{"iw", "network", "Wi-Fi radios and networks", []string{"--version"}, true, ""},
	{"nmcli", "network", "Wi-Fi and network settings", []string{"--version"}, true, ""},
	{"wakeonlan", "network", "Wakes a sleeping machine", nil, false, ""},
	{"curl", "network", "Fetches web pages and APIs", []string{"--version"}, false, ""},
	{"ssh", "remote", "Runs commands on other machines", []string{"-V"}, false, ""},
	{"rsync", "files", "Copies folders, only what changed", []string{"--version"}, false, ""},
	{"rclone", "files", "Copies to and from cloud storage", []string{"version"}, false, ""},
	{"smartctl", "disks", "Drive health from SMART", []string{"--version"}, true, "netdata"},
	{"lsblk", "disks", "Drives and partitions", []string{"--version"}, true, ""},
	{"df", "disks", "Free space", nil, true, "drives"},
	{"ddrescue", "disks", "Copies a failing drive", []string{"--version"}, false, ""},
	{"photorec", "disks", "Recovers deleted files", []string{"/version"}, false, ""},
	{"mdadm", "disks", "Software RAID", []string{"--version"}, true, "netdata"},
	{"zpool", "disks", "ZFS pools", []string{"version"}, true, ""},
	{"sensors", "machine", "Temperatures and fans", []string{"-v"}, true, ""},
	{"nvidia-smi", "machine", "The NVIDIA graphics card", nil, true, ""},
	{"vainfo", "machine", "Hardware video encoding (Intel/AMD)", []string{"--version"}, true, ""},
	{"cec-client", "screen", "Turns TVs on and off and switches input over HDMI", nil, false, ""},
	{"adb", "phone", "Talks to Android phones and TVs", []string{"version"}, false, ""},
	{"scrcpy", "phone", "Shows and controls an Android screen", []string{"--version"}, false, ""},
	{"docker", "admin", "Runs containers", []string{"--version"}, false, ""},
	{"podman", "admin", "Runs containers", []string{"--version"}, false, ""},
	{"systemctl", "admin", "Starts and stops services", []string{"--version"}, false, ""},
	{"shortcuts", "automation", "Runs Apple Shortcuts", nil, false, ""},
	{"osascript", "automation", "Drives Mac apps by script", nil, false, ""},
	{"mosquitto_pub", "home", "Sends messages to home devices (MQTT)", nil, false, ""},
	{"sqlite3", "data", "Reads and writes SQLite databases", []string{"--version"}, false, ""},
	{"jq", "data", "Picks apart JSON", []string{"--version"}, true, ""},
	{"git", "data", "Versions of files", []string{"--version"}, false, ""},
	{"python3", "code", "Runs Python", []string{"--version"}, false, ""},
	{"node", "code", "Runs JavaScript", []string{"--version"}, false, ""},
	{"go", "code", "Builds Go", []string{"version"}, false, ""},
}

// Tool is a tool found on this machine.
type Tool struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	What    string `json:"what,omitempty"`
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
	// Use is how Boldly can use it now: "plugin <name>", "routines <names>", or "not yet".
	Use   string `json:"use"`
	Reads bool   `json:"reads,omitempty"`
}

func knownTool(name string) (KnownTool, bool) {
	for _, t := range Tools {
		if t.Name == name {
			return t, true
		}
	}
	return KnownTool{}, false
}

// FindTools are the known tools on the path, or every program on it with all.
func FindTools(ctx context.Context, all bool, used Used) []Tool {
	var out []Tool
	seen := map[string]bool{}
	for _, k := range Tools {
		p, err := exec.LookPath(k.Name)
		if err != nil {
			continue
		}
		seen[k.Name] = true
		out = append(out, Tool{ID: k.Name, Name: k.Name, Kind: k.Kind, What: k.What, Path: p,
			Version: version(ctx, p, k.Version), Reads: k.Reads, Use: used.Tool(k.Name, k.Plugin)})
	}
	if all {
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			ents, _ := os.ReadDir(dir)
			for _, e := range ents {
				n := e.Name()
				if seen[n] || e.IsDir() {
					continue
				}
				if info, err := e.Info(); err != nil || info.Mode()&0o111 == 0 {
					continue
				}
				seen[n] = true
				out = append(out, Tool{ID: n, Name: n, Kind: "other", Path: filepath.Join(dir, n), Use: used.Tool(n, "")})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// version is the first line a tool prints about itself, given a second.
func version(ctx context.Context, path string, args []string) string {
	if args == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = nil
	b, _ := cmd.CombinedOutput()
	return versionLine(string(b))
}

var hasVersion = regexp.MustCompile(`[0-9]+\.[0-9]+`)

// versionLine is the first line of a tool's answer that gives a version, past any warnings.
func versionLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		low := strings.ToLower(l)
		if strings.Contains(low, "warn") || strings.Contains(low, "could not") || strings.Contains(low, "deprecat") || strings.Contains(low, "error") {
			continue
		}
		if hasVersion.MatchString(l) {
			return firstLine(l)
		}
	}
	// Only warnings: one that names a version will do ("Warning: client version is 0.13.1").
	for _, l := range strings.Split(s, "\n") {
		if hasVersion.MatchString(l) {
			_, after, found := strings.Cut(l, ":")
			if !found {
				after = l
			}
			return firstLine(after)
		}
	}
	return ""
}

// Used says, for each tool and server, how Boldly can use it: a plugin that handles it, or
// routines built on it with tool verbs.
type Used struct {
	// Routines are the names of routines that run each tool, from the routines folders.
	Routines map[string][]string
}

func (u Used) Tool(name, plugin string) string {
	var parts []string
	if plugin != "" {
		parts = append(parts, "plugin "+plugin)
	}
	if rs := u.Routines[name]; len(rs) > 0 {
		parts = append(parts, "routines "+strings.Join(rs, ", "))
	}
	if len(parts) == 0 {
		return "not yet"
	}
	return strings.Join(parts, "; ")
}
