package phone

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"
)

// fake is a phone: it answers each verb from answers, and remembers what it was asked.
type fake struct {
	answers map[string]string
	asked   []string
}

func (f *fake) Call(verb, params string) string {
	if strings.HasSuffix(verb, ".check") {
		return `{"ok":{}}`
	}
	f.asked = append(f.asked, verb+" "+params)
	if a, ok := f.answers[verb]; ok {
		return a
	}
	return `{"ok":{}}`
}

func host(t *testing.T, b Bridge) *adapter.Host {
	t.Helper()
	h, err := adapter.New(context.Background(), &plugin.Runner{Funcs: Plugins(b)})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Problems) > 0 {
		t.Fatalf("problems: %v", h.Problems)
	}
	return h
}

// The phone's manifest loads into Helm's catalog, every verb owned by the phone.
func TestThePhonesVerbsJoinHelm(t *testing.T) {
	cat := host(t, &fake{}).Catalog()
	for v, owner := range map[string]string{"phone.check": "phone", "phone.notify": "phone", "phone.vibrate": "phone", "battery.get": "phone",
		"wifi.check": "wifi", "wifi.scan": "wifi", "bluetooth.check": "bluetooth", "bluetooth.scan": "bluetooth",
		"nfc.check": "nfc", "nfc.read": "nfc", "speech.check": "speech", "speech.listen": "speech", "speech.say": "speech",
		"phone.about": "phone", "torch.get": "torch", "torch.on": "torch", "torch.off": "torch", "torch.toggle": "torch",
		"location.get": "location", "sensors.list": "sensors", "sensors.read": "sensors", "sound.get": "sound",
		"sound.mode": "sound", "sound.volume": "sound", "screen.get": "screen", "screen.awake": "screen",
		"screen.brightness": "screen", "sensors.watch": "sensors", "sensors.take": "sensors", "sensors.stop": "sensors",
		"bluetooth.watch": "bluetooth", "bluetooth.take": "bluetooth", "bluetooth.stop": "bluetooth",
		"sound.watch": "sound", "sound.take": "sound", "sound.stop": "sound",
		"location.watch": "location", "location.take": "location", "location.stop": "location", "wifi.link": "wifi", "sound.echo": "sound"} {
		if o, ok := cat.Owner(v); !ok || o.Adapter != owner {
			t.Errorf("%s: %+v, %v", v, o, ok)
		}
	}
	if !slices.Contains(cat.Verbs(), "wifi.scan") {
		t.Error("wifi.scan not listed")
	}
}

// A verb goes to the phone with its params, and the phone's answer comes back.
func TestAVerbGoesToThePhone(t *testing.T) {
	f := &fake{answers: map[string]string{"wifi.scan": `{"ok":{"networks":[{"id":"aa:bb","ssid":"Casa Rosa","bssid":"aa:bb","rssi":-51,"channel":6,"security":"WPA2"}]}}`}}
	res, err := host(t, f).Call(context.Background(), "wifi.scan", map[string]any{"seconds": 4})
	if err != nil {
		t.Fatal(err)
	}
	nets := res.(map[string]any)["networks"].([]any)
	if len(nets) != 1 || nets[0].(map[string]any)["ssid"] != "Casa Rosa" {
		t.Errorf("res = %v", res)
	}
	if want := `wifi.scan {"seconds":4}`; len(f.asked) == 0 || f.asked[len(f.asked)-1] != want {
		t.Errorf("asked %q, want %q", f.asked, want)
	}
}

// Hardware that is missing, switched off or not allowed is away, not broken: Helm carries on,
// and so does the rest of the phone.
func TestHardwareThatIsOffIsUnavailable(t *testing.T) {
	f := &fake{answers: map[string]string{"nfc.read": `{"away":"NFC is switched off"}`, "speech.listen": `{"error":"recogniser crashed"}`,
		"wifi.scan": `{"ok":{"networks":[]}}`}}
	h := host(t, f)
	_, err := h.Call(context.Background(), "nfc.read", nil)
	if !errors.Is(err, contract.ErrUnavailable) || !contains(err, "NFC is switched off") {
		t.Errorf("nfc off = %v", err)
	}
	if _, err := h.Call(context.Background(), "speech.listen", nil); err == nil || errors.Is(err, contract.ErrUnavailable) || !contains(err, "recogniser crashed") {
		t.Errorf("speech error = %v", err)
	}
	if _, err := h.Call(context.Background(), "wifi.scan", nil); err != nil {
		t.Errorf("wifi with NFC off = %v", err)
	}
}

// Params are checked against the manifest before the phone is asked.
func TestParamsAreCheckedFirst(t *testing.T) {
	f := &fake{}
	h := host(t, f)
	for _, p := range []map[string]any{{"ms": 99999}, {"ms": "long"}} {
		if _, err := h.Call(context.Background(), "phone.vibrate", p); err == nil {
			t.Errorf("vibrate %v accepted", p)
		}
	}
	if _, err := h.Call(context.Background(), "phone.notify", map[string]any{"text": "no title"}); err == nil {
		t.Error("notify without a title accepted")
	}
	if len(f.asked) > 0 {
		t.Errorf("the phone was asked: %q", f.asked)
	}
}

// Without a phone (a desktop build) every verb is away, and the manifest still loads.
func TestNoPhoneIsAway(t *testing.T) {
	_, err := host(t, nil).Call(context.Background(), "battery.get", nil)
	if !errors.Is(err, contract.ErrUnavailable) {
		t.Errorf("battery with no phone = %v", err)
	}
}

// A phone that doesn't answer in time gives up with the call, rather than hold Helm.
func TestASlowPhoneIsLetGo(t *testing.T) {
	fn := Plugin("phone", slow{})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := fn(ctx, []byte(`{"verb":"battery.get","params":{}}`)); err == nil || time.Since(start) > time.Second {
		t.Errorf("slow = %v after %s", err, time.Since(start))
	}
}

type slow struct{}

func (slow) Call(verb, params string) string { time.Sleep(3 * time.Second); return `{"ok":{}}` }

func contains(err error, s string) bool { return err != nil && strings.Contains(err.Error(), s) }

// What goes to the phone is ASCII, as JNI needs, and still the same JSON.
func TestASCII(t *testing.T) {
	in := `{"title":"Disk über 90% 🔥","text":"a\"b"}`
	out := ASCII(in)
	for _, r := range out {
		if r > 0x7f {
			t.Fatalf("not ASCII: %q", out)
		}
	}
	var a, b any
	if json.Unmarshal([]byte(in), &a) != nil || json.Unmarshal([]byte(out), &b) != nil || !reflect.DeepEqual(a, b) {
		t.Errorf("%s is not %s", out, in)
	}
}

// The torch is one press: its routine toggles it, and the card says whether it's on.
func TestTorchToggles(t *testing.T) {
	f := &fake{answers: map[string]string{"torch.toggle": `{"ok":{"torch":{"id":"torch","title":"Torch","on":true,"strength":"60%"}}}`}}
	res, err := host(t, f).Call(context.Background(), "torch.toggle", nil)
	if err != nil {
		t.Fatal(err)
	}
	if on := res.(map[string]any)["torch"].(map[string]any)["on"]; on != true {
		t.Errorf("torch = %v", res)
	}
	if _, err := host(t, f).Call(context.Background(), "torch.on", map[string]any{"strength": 150}); err == nil {
		t.Error("torch at 150% accepted")
	}
}

// Ringer and volume take only the modes and streams the phone has, and levels in percent.
func TestSoundParams(t *testing.T) {
	f := &fake{}
	h := host(t, f)
	for verb, p := range map[string]map[string]any{
		"sound.mode":   {"mode": "loud"},
		"sound.volume": {"stream": "media", "level": 101},
	} {
		if _, err := h.Call(context.Background(), verb, p); err == nil {
			t.Errorf("%s %v accepted", verb, p)
		}
	}
	if _, err := h.Call(context.Background(), "sound.volume", map[string]any{"stream": "alarm", "level": 40}); err != nil {
		t.Errorf("alarm at 40%%: %v", err)
	}
	if len(f.asked) != 1 {
		t.Errorf("asked %q", f.asked)
	}
}

func pageHost(t *testing.T, b Bridge) Host {
	h := host(t, b)
	return Host{Call: h.Call, Owner: func(verb string) (string, bool) {
		o, ok := h.Catalog().Owner(verb)
		return o.Adapter, ok
	}}
}

// The page in the window reaches the phone's verbs through Helm's host, in the phone's
// own answer shape; params are checked as for any press, and away stays away.
func TestThePageUsesThePhone(t *testing.T) {
	f := &fake{answers: map[string]string{"torch.on": `{"ok":{"torch":{"id":"torch","on":true}}}`, "location.get": `{"away":"location is off"}`}}
	h := pageHost(t, f)
	ctx := context.Background()
	if got := Answer(ctx, h, "torch.on", `{"strength":50}`); got != `{"ok":{"torch":{"id":"torch","on":true}}}` {
		t.Errorf("torch.on = %s", got)
	}
	if got := Answer(ctx, h, "location.get", `{}`); !strings.Contains(got, `"away":`) || !strings.Contains(got, "location is off") {
		t.Errorf("location off = %s", got)
	}
	if got := Answer(ctx, h, "torch.on", `{"strength":500}`); !strings.Contains(got, `"error":`) {
		t.Errorf("torch at 500%% = %s", got)
	}
	if got := Answer(ctx, h, "torch.on", `not json`); !strings.Contains(got, `"error":`) {
		t.Errorf("bad params = %s", got)
	}
	if want := []string{`torch.on {"strength":50}`, `location.get {}`}; !slices.Equal(f.asked, want) {
		t.Errorf("asked %q, want %q", f.asked, want)
	}
}

// The page reaches only the phone: a verb of anything else the Helm inside has is refused.
func TestThePageReachesOnlyThePhone(t *testing.T) {
	h := pageHost(t, &fake{})
	h.Owner = func(verb string) (string, bool) {
		if verb == "jellyfin.play" {
			return "jellyfin", true
		}
		return "", false
	}
	called := false
	h.Call = func(context.Context, string, map[string]any) (any, error) { called = true; return nil, nil }
	for _, v := range []string{"jellyfin.play", "nothing.at.all"} {
		if got := Answer(context.Background(), h, v, `{}`); !strings.Contains(got, `"error":"no verb`) {
			t.Errorf("%s = %s", v, got)
		}
	}
	if called {
		t.Error("a verb that isn't the phone's was called")
	}
}

// Off the phone (a server), the verbs are still known, with what they give, so a routine
// written with them reads as it would on the phone; running one says where it runs.
func TestOffThePhoneTheVerbsAreKnown(t *testing.T) {
	h := host(t, nil)
	vb, ok := h.Catalog().Verb("wifi.scan")
	if !ok || vb.Items != "networks" {
		t.Errorf("wifi.scan = %+v, %v", vb, ok)
	}
	if g := h.Catalog().Group("torch.toggle"); g != "phone" {
		t.Errorf("torch.toggle in group %q", g)
	}
	if _, err := h.Call(context.Background(), "torch.toggle", nil); !errors.Is(err, contract.ErrUnavailable) || !contains(err, "runs on the phone") {
		t.Errorf("torch off the phone = %v", err)
	}
}
