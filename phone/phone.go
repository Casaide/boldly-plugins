// Package phone is a phone as in-process plugins: the phone itself and each of its radios,
// NFC, microphone, torch, location, sensors, sound and screen, one manifest each in
// manifests/. Each verb goes to the phone through a Bridge, and the phone's answer comes back.
// Hardware that is missing, switched off or not allowed is away (contract.ErrUnavailable),
// never an error that stops the host.
//
// On the phone (the Helm app) the Bridge is the phone itself. Anywhere else there is none
// (Plugins(nil)): the verbs are still in the catalog, so routines can be written with them
// and read as they would on the phone, and each says it runs on the phone when run.
package phone

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly/plugin"
)

//go:embed manifests/*.cue
var manifests embed.FS

// Names are the plugins, one per piece of hardware: each is away on its own.
var Names = []string{"phone", "wifi", "bluetooth", "nfc", "speech", "torch", "location", "sensors", "sound", "screen"}

// Bridge is the phone's side: one call per verb, its params as JSON. The phone answers
// {"ok": value}, {"away": "why"} for hardware it can't use now, or {"error": "why"}.
// A call may block (a scan, a tap, a sentence); the phone bounds each one itself.
type Bridge interface {
	Call(verb, params string) string
}

// ErrNoPhone is what every verb says where there is no phone: a server, a desktop build.
var ErrNoPhone = fmt.Errorf("%w: this runs on the phone, in the Casa Rosa app", contract.ErrUnavailable)

// Plugins are the phone's plugins, by name, for app.Options.Plugins; a nil Bridge is no phone.
func Plugins(b Bridge) map[string]plugin.Func {
	out := map[string]plugin.Func{}
	for _, n := range Names {
		out[n] = Plugin(n, b)
	}
	return out
}

// Plugin is one of the phone's plugins.
func Plugin(name string, b Bridge) plugin.Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return manifests.ReadFile("manifests/" + name + ".cue")
		}
		var job struct {
			Verb   string          `json:"verb"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		if b == nil {
			return nil, ErrNoPhone
		}
		if len(job.Params) == 0 {
			job.Params = json.RawMessage("{}")
		}
		done := make(chan string, 1)
		go func() { done <- b.Call(job.Verb, string(job.Params)) }()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case a := <-done:
			return answer(a)
		}
	}
}

// answer reads the phone's answer.
func answer(a string) ([]byte, error) {
	var ans struct {
		OK    json.RawMessage `json:"ok"`
		Away  string          `json:"away"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal([]byte(a), &ans); err != nil {
		return nil, fmt.Errorf("the phone's answer: %w", err)
	}
	switch {
	case ans.Away != "":
		return nil, fmt.Errorf("%w: %s", contract.ErrUnavailable, ans.Away)
	case ans.Error != "":
		return nil, errors.New(ans.Error)
	case len(ans.OK) == 0:
		return nil, errors.New("the phone answered nothing")
	}
	return ans.OK, nil
}

// ASCII escapes everything past ASCII in JSON text as \u escapes (pairs past the BMP), so it
// passes through JNI's modified UTF-8 unchanged. Outside strings JSON is ASCII already.
func ASCII(js string) string {
	var b strings.Builder
	for _, r := range js {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case r > 0xffff:
			r1, r2 := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, r1, r2)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}
