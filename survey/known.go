package survey

import "strings"

// Known is a kind of server survey can name: where it usually listens, a cheap page to ask
// for, what in the answer gives it away, and, when a plugin can use it, which one.
type Known struct {
	Name  string
	Kind  string // "media", "files", "home", "watch", "notes", "remote", "ai", ...
	Ports []int
	Path  string // asked over HTTP; "" for servers only told by their banner
	Match string // in the body, a header or the banner, case ignored
	What  string // what it lets you do, in a few words
	// Plugin is the boldly-plugins plugin that can use it, and Env the variable its
	// address goes in.
	Plugin string
	Env    string
}

// Catalog is every server survey knows by sight. A server it doesn't know is still listed,
// named by its page title or banner.
var Catalog = []Known{
	{"Jellyfin", "media", []int{8096, 8920}, "/System/Info/Public", "jellyfin", "Films, series, music and photos, streamed", "jellyfin", "JELLYFIN_URL"},
	{"Plex", "media", []int{32400}, "/identity", "mediacontainer", "Films and series, streamed", "", ""},
	{"Emby", "media", []int{8096}, "/System/Info/Public", "emby", "Films and series, streamed", "", ""},
	{"Kavita", "books", []int{5000}, "/", "kavita", "Books and comics to read", "", ""},
	{"Immich", "photos", []int{2283}, "/api/server/ping", "pong", "Photos and videos, backed up from phones", "", ""},
	{"PhotoPrism", "photos", []int{2342}, "/", "photoprism", "Photos, browsed and searched", "", ""},
	{"Netdata", "watch", []int{19999}, "/api/v1/info", "netdata", "How the machine is doing: CPU, disks, alerts", "netdata", "NETDATA_URL"},
	{"Grafana", "watch", []int{3000}, "/api/health", "database", "Dashboards", "", ""},
	{"Prometheus", "watch", []int{9090}, "/-/healthy", "prometheus", "Metrics over time", "", ""},
	{"Uptime Kuma", "watch", []int{3001}, "/", "uptime kuma", "Whether services are up", "", ""},
	{"SilverBullet", "notes", []int{3000}, "/", "silverbullet", "Notes, lists and tasks", "silverbullet", "SILVERBULLET_URL"},
	{"Casa Rosa", "home", []int{8470}, "/", "casa rosa", "The family app", "", ""},
	{"Home Assistant", "home", []int{8123}, "/", "home assistant", "Lights, sensors and switches in the house", "", ""},
	{"Node-RED", "home", []int{1880}, "/", "node-red", "Wiring things together", "", ""},
	{"Pi-hole", "network", []int{80, 8080}, "/admin/", "pi-hole", "Ad blocking and names for the network", "", ""},
	{"Syncthing", "files", []int{8384}, "/", "syncthing", "Folders kept in sync between machines", "", ""},
	{"Nextcloud", "files", []int{80, 443}, "/status.php", "nextcloud", "Files, calendars and contacts", "", ""},
	{"Transmission", "files", []int{9091}, "/transmission/web/", "transmission", "Downloads", "", ""},
	{"qBittorrent", "files", []int{8080}, "/", "qbittorrent", "Downloads", "", ""},
	{"Ollama", "ai", []int{11434}, "/", "ollama is running", "Language models run on this machine, free", "", ""},
	{"Open WebUI", "ai", []int{8080, 3000}, "/", "open webui", "Chat with local models", "", ""},
	{"CUPS", "print", []int{631}, "/", "cups", "Printing", "", ""},
	{"Portainer", "admin", []int{9000, 9443}, "/", "portainer", "Containers", "", ""},
	{"Cockpit", "admin", []int{9090}, "/", "cockpit", "Running the machine from a browser", "", ""},
	{"Chromecast", "screen", []int{8008}, "/setup/eureka_info", "cast_build_revision", "Plays things on a TV", "", ""},
	{"Hikvision NVR", "cameras", []int{80, 8000}, "/doc/page/login.asp", "hikvision", "Security cameras", "", ""},
	{"Camera stream", "cameras", []int{554}, "", "rtsp", "Live camera video (RTSP)", "", ""},
	{"SSH", "remote", []int{22}, "", "ssh-", "Commands on this machine from elsewhere", "", ""},
	{"VNC", "remote", []int{5900}, "", "rfb ", "Its screen, from elsewhere", "", ""},
	{"File sharing (SMB)", "files", []int{445}, "", "", "Shared folders", "", ""},
	{"MQTT", "home", []int{1883}, "", "", "Messages between home devices", "", ""},
	{"DNS", "network", []int{53}, "", "", "Names for machines", "", ""},
	{"Android bridge (adb)", "phone", []int{5037}, "", "", "Talks to Android phones and TVs plugged in or paired", "", ""},
	{"Netdata metrics in (statsd)", "watch", []int{8125}, "", "", "Where programs send numbers for Netdata", "", ""},
	{"ntfy", "notify", []int{2586}, "/v1/health", "healthy", "Notifications sent to phones", "", ""},
}

// Ports are every port the catalog names, for a scan of a machine from outside.
func Ports() []int {
	seen := map[int]bool{}
	var out []int
	for _, k := range Catalog {
		for _, p := range k.Ports {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	// Common web ports a server we don't know might be on.
	for _, p := range []int{80, 443, 8000, 8080, 8443, 8888} {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// byPort are the known servers that usually listen on port, HTTP ones first.
func byPort(port int) []Known {
	var web, other []Known
	for _, k := range Catalog {
		for _, p := range k.Ports {
			if p == port {
				if k.Path != "" {
					web = append(web, k)
				} else {
					other = append(other, k)
				}
			}
		}
	}
	return append(web, other...)
}

// recognise names what answered, from its body, headers or banner, when the catalog knows it.
func recognise(port int, text string, paths map[string]string) (Known, bool) {
	text = strings.ToLower(text)
	for _, k := range byPort(port) {
		body := text
		if k.Path != "" {
			body = strings.ToLower(paths[k.Path])
		}
		if k.Match == "" && k.Path == "" {
			return k, true // known only by its port (SMB, MQTT)
		}
		if k.Match != "" && strings.Contains(body, k.Match) {
			return k, true
		}
	}
	// Anywhere else: a banner that gives it away (SSH on 2222), or a known name in the front page.
	if text != "" {
		for _, k := range Catalog {
			if k.Path == "" && k.Match != "" && strings.HasPrefix(text, k.Match) {
				return k, true
			}
		}
	}
	for _, k := range Catalog {
		if k.Path != "" && k.Match != "" && len(k.Match) > 5 && strings.Contains(strings.ToLower(paths["/"]), k.Match) {
			return k, true
		}
	}
	return Known{}, false
}
