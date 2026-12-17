package survey

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Machine is what this machine is.
type Machine struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	System   string    `json:"system"`
	Readings []Reading `json:"readings"`
}

// Reading is one row of a card.
type Reading struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Look is this machine: its system, processor, memory and what it has for video.
func Look(ctx context.Context) Machine {
	host, _ := os.Hostname()
	m := Machine{ID: host, Name: host}
	add := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" {
			m.Readings = append(m.Readings, Reading{label, value})
		}
	}
	switch runtime.GOOS {
	case "darwin":
		m.System = "macOS " + out(ctx, "sw_vers", "-productVersion")
		add("Processor", out(ctx, "sysctl", "-n", "machdep.cpu.brand_string"))
		if b, err := strconv.ParseInt(out(ctx, "sysctl", "-n", "hw.memsize"), 10, 64); err == nil {
			add("Memory", gib(b))
		}
		add("Model", out(ctx, "sysctl", "-n", "hw.model"))
		add("Video", "VideoToolbox (hardware encoding)")
	case "linux":
		m.System = osRelease()
		add("Processor", cpuinfo())
		add("Memory", meminfo())
		add("Model", readFile("/sys/firmware/devicetree/base/model", "/sys/devices/virtual/dmi/id/product_name"))
		add("Video", video(ctx))
	default:
		m.System = runtime.GOOS
	}
	m.System += " · " + runtime.GOARCH
	add("Cores", strconv.Itoa(runtime.NumCPU()))
	if up := uptime(); up != "" {
		add("Up for", up)
	}
	return m
}

func out(ctx context.Context, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readFile(paths ...string) string {
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			return strings.Trim(string(b), "\x00\n ")
		}
	}
	return ""
}

func osRelease() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "Linux"
}

func cpuinfo() string {
	for _, l := range strings.Split(readFile("/proc/cpuinfo"), "\n") {
		k, v, ok := strings.Cut(l, ":")
		if ok && (strings.TrimSpace(k) == "model name" || strings.TrimSpace(k) == "Model") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func meminfo() string {
	for _, l := range strings.Split(readFile("/proc/meminfo"), "\n") {
		if v, ok := strings.CutPrefix(l, "MemTotal:"); ok {
			kb, _ := strconv.ParseInt(strings.Fields(v)[0], 10, 64)
			return gib(kb * 1024)
		}
	}
	return ""
}

// video says what the machine has for decoding and encoding video in hardware.
func video(ctx context.Context) string {
	var parts []string
	if r, _ := filepath.Glob("/dev/dri/renderD*"); len(r) > 0 {
		parts = append(parts, "VA-API (/dev/dri)")
	}
	if _, err := os.Stat("/dev/nvidia0"); err == nil {
		parts = append(parts, "NVIDIA")
	}
	if _, err := os.Stat("/dev/video10"); err == nil {
		parts = append(parts, "V4L2 (Pi)")
	}
	if len(parts) == 0 {
		return "None: video is converted on the processor"
	}
	return strings.Join(parts, ", ")
}

func uptime() string {
	f := strings.Fields(readFile("/proc/uptime"))
	if len(f) == 0 {
		return ""
	}
	s, _ := strconv.ParseFloat(f[0], 64)
	d := time.Duration(s) * time.Second
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d minutes", int(d.Minutes()))
}

func gib(b int64) string { return fmt.Sprintf("%.0f GB", float64(b)/(1<<30)) }
