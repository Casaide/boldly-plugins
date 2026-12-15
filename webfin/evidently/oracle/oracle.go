// Package oracle runs webfin's learned routines against a real Jellyfin and asks Jellyfin's
// API the same questions, writing both answers as evidently trace events. The API is the
// oracle: the routines never use it, so any difference is something the web reading got
// wrong.
package oracle

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Trace appends trace v1 events to the file in EVIDENTLY_TRACE.
type Trace struct {
	f    *os.File
	seq  int
	lseq map[string]int
}

func Open() (*Trace, error) {
	f, err := os.OpenFile(os.Getenv("EVIDENTLY_TRACE"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return &Trace{f: f, lseq: map[string]int{}}, nil
}

func (t *Trace) Emit(actor, typ string, data map[string]any) {
	b, _ := json.Marshal(map[string]any{"v": 1, "seq": t.seq, "actor": actor, "lseq": t.lseq[actor], "type": typ, "data": data})
	t.f.Write(append(b, '\n'))
	t.seq++
	t.lseq[actor]++
}

// Setup is where everything is; a scenario without it can't run here (exit 77).
type Setup struct{ Server, Token, Sub, Plugins, Routines string }

func Need() Setup {
	s := Setup{Server: os.Getenv("JELLYFIN_URL"), Token: os.Getenv("JELLYFIN_TOKEN"), Sub: os.Getenv("SUB"), Plugins: os.Getenv("SUB_PLUGINS"), Routines: os.Getenv("WEBFIN_ROUTINES")}
	if s.Routines == "" {
		s.Routines = ".." // the routines beside this folder, in whichever checkout evidently runs
	}
	for k, v := range map[string]string{"JELLYFIN_URL": s.Server, "JELLYFIN_TOKEN": s.Token, "SUB": s.Sub, "SUB_PLUGINS": s.Plugins, "WEBFIN_ROUTINES": s.Routines} {
		if v == "" {
			fmt.Println(k + " is not set")
			os.Exit(77)
		}
	}
	return s
}

// Films is what Jellyfin's API says: title and year as the web shows them, and how far each
// started film has got, rounded to a whole percent as the web's progress bar is.
func (s Setup) Films() ([]map[string]any, error) {
	req, _ := http.NewRequest("GET", s.Server+"/Items?Recursive=true&IncludeItemTypes=Movie&SortBy=SortName", nil)
	req.Header.Set("Authorization", `MediaBrowser Token="`+s.Token+`"`)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var body struct {
		Items []struct {
			Name           string
			ProductionYear int
			RunTimeTicks   float64
			UserData       struct{ PlaybackPositionTicks float64 }
		}
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, it := range body.Items {
		watched := ""
		if p := it.UserData.PlaybackPositionTicks; p > 0 && it.RunTimeTicks > 0 {
			watched = fmt.Sprint(math.Round(p / it.RunTimeTicks * 100))
		}
		out = append(out, map[string]any{"title": it.Name, "year": fmt.Sprint(it.ProductionYear), "watched": watched, "started": watched != ""})
	}
	return out, nil
}

// Run runs one webfin routine with sub and gives what it gave.
func (s Setup) Run(routine string) ([]map[string]any, error) {
	files, _ := filepath.Glob(filepath.Join(s.Routines, "*.cue"))
	var main string
	var rest []string
	for _, f := range files {
		if strings.HasSuffix(f, ".test.cue") {
			continue
		}
		if filepath.Base(f) == routine+".cue" {
			main = f
		} else {
			rest = append(rest, f)
		}
	}
	if main == "" {
		return nil, errors.New("no routine " + routine)
	}
	args := append([]string{"run", "-plugins", s.Plugins, "-raw", "-arg", "server=" + s.Server, main}, rest...)
	out, err := exec.Command(s.Sub, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s", lastLine(string(out)))
	}
	var films []map[string]any
	if err := json.Unmarshal(out, &films); err != nil {
		return nil, fmt.Errorf("not a list: %s", lastLine(string(out)))
	}
	return films, nil
}

func lastLine(s string) string {
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if strings.Contains(l, "error") || strings.Contains(l, "waited") {
			return strings.TrimSpace(l)
		}
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// Compare writes the API's films and both routines' answers to the trace.
func Compare(t *Trace, s Setup) error {
	films, err := s.Films()
	if err != nil {
		return err
	}
	for _, f := range films {
		t.Emit("api", "api.film", f)
	}
	for _, r := range []struct{ routine, event string }{{"films", "web.film"}, {"resume", "web.resume"}} {
		got, err := s.Run(r.routine)
		if err != nil {
			t.Emit("web", "web.failed", map[string]any{"routine": r.routine, "reason": err.Error()})
			continue
		}
		for _, f := range got {
			t.Emit("web", r.event, f)
		}
	}
	return nil
}
