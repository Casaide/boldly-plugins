package phone

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/casaide/boldly-plugins/kit/contract"
)

// Host is the Helm inside the app, as far as a page's call needs it: its Boldly host's Call,
// and which plugin owns a verb.
type Host struct {
	Call  func(ctx context.Context, verb string, params map[string]any) (any, error)
	Owner func(verb string) (plugin string, ok bool)
}

// Answer runs one of the phone's verbs for the page in the app's window (Casa Rosa at home),
// through the Boldly host of the Helm inside, so its params are checked against the manifest
// as for any press. Only the phone's own verbs: the page reaches nothing else of that Helm.
// The answer is the phone's own shape: {"ok": result}, {"away": "why"} or {"error": "why"}.
func Answer(ctx context.Context, h Host, verb, params string) string {
	if p, ok := h.Owner(verb); !ok || !slices.Contains(Names, p) {
		return reply("error", "no verb "+verb+" on this phone")
	}
	var ps map[string]any
	if params != "" {
		if err := json.Unmarshal([]byte(params), &ps); err != nil {
			return reply("error", "the params: "+err.Error())
		}
	}
	res, err := h.Call(ctx, verb, ps)
	switch {
	case errors.Is(err, contract.ErrUnavailable):
		return reply("away", err.Error())
	case err != nil:
		return reply("error", err.Error())
	}
	b, err := json.Marshal(map[string]any{"ok": res})
	if err != nil {
		return reply("error", err.Error())
	}
	return string(b)
}

func reply(key, why string) string {
	b, _ := json.Marshal(map[string]string{key: why})
	return string(b)
}
