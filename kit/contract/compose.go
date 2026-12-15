package contract

import (
	"encoding/json"
	"fmt"
)

// SurfaceKind is the class of device rendering a composition.
type SurfaceKind string

const (
	// A phone: one panel at a time, the rest in a swipeable deck.
	SurfacePhone SurfaceKind = "phone"
	// A tablet: two or three panels.
	SurfaceTablet SurfaceKind = "tablet"
	// A laptop or desktop: four panels, keyboard hotkeys.
	SurfaceLaptop SurfaceKind = "laptop"
	// A small screen such as a watch or e-ink panel.
	SurfaceSmall SurfaceKind = "small"
	// The shared, always-on 800x480 touchscreen on the wall.
	SurfaceWall SurfaceKind = "wall"
)

// Input is a way the user can act on a surface.
type Input string

const (
	// Touchscreen.
	InputTouch Input = "touch"
	// Keyboard; actions get letter hotkeys.
	InputKeys Input = "keys"
	// Mouse or trackpad.
	InputPointer Input = "pointer"
	// Speech.
	InputVoice Input = "voice"
)

// SurfaceProfile describes the rendering device. Missing fields are filled
// from the kind's defaults.
type SurfaceProfile struct {
	// Device class.
	Kind SurfaceKind `json:"kind"`
	// Viewport width in CSS pixels.
	Width int `json:"width,omitempty"`
	// Viewport height in CSS pixels.
	Height int `json:"height,omitempty"`
	// Ways the user can act.
	Inputs []Input `json:"inputs,omitempty"`
	// Device pixel ratio.
	Density float64 `json:"density,omitempty"`
}

// Intent is what the user asked for, on which surface.
type Intent struct {
	// What the user said or typed; empty means ambient.
	Text string `json:"text"`
	// Where the composition will render.
	Surface SurfaceProfile `json:"surface"`
}

// PanelType is how a panel renders.
type PanelType string

const (
	// One metric value as a dial or bar.
	PanelGauge PanelType = "gauge"
	// One or more metric series as a chart.
	PanelSeries PanelType = "series"
	// Rows: sessions, processes or notes.
	PanelList PanelType = "list"
	// Media posters in a grid.
	PanelMediaGrid PanelType = "media-grid"
	// A note's Markdown body.
	PanelNote PanelType = "note"
	// Tasks with checkboxes.
	PanelChecklist PanelType = "checklist"
	// Raised alerts.
	PanelAlert PanelType = "alert"
)

// Slot is where a panel is placed.
type Slot string

const (
	// The largest, first panel.
	SlotPrimary Slot = "primary"
	// Second panel.
	SlotSecondary Slot = "secondary"
	// Third panel.
	SlotTertiary Slot = "tertiary"
	// Fourth, narrow panel.
	SlotAside Slot = "aside"
	// Overflow, swipeable on phones.
	SlotDeck Slot = "deck"
)

// Mode is the overall attention level of a composition.
type Mode string

const (
	// Ambient, nothing asked for.
	ModeCalm Mode = "calm"
	// The user asked about something.
	ModeFocus Mode = "focus"
	// A monitoring alert is raised; it leads.
	ModeAlert Mode = "alert"
)

// ActionField names an action param the renderer fills in.
type ActionField string

const (
	// The item's id goes into params.id.
	FieldID ActionField = "id"
	// The item's title, or the user's answer, goes into params.title.
	FieldTitle ActionField = "title"
	// The user's answer goes into params.append.
	FieldAppend ActionField = "append"
)

// Binding ties a panel to a readable capability with its params.
type Binding struct {
	// The capability to read or stream.
	Capability CapabilityID `json:"capability" gents:"read"`
	// Its params; their type follows from capability.
	Params Params `json:"params,omitzero"`
}

// Bind makes a binding, taking the capability's params.
func Bind(id CapabilityID, p Params) Binding { return Binding{id, p} }

// UnmarshalJSON decodes params into the type the capability takes.
func (b *Binding) UnmarshalJSON(data []byte) error {
	var raw struct {
		Capability CapabilityID    `json:"capability"`
		Params     json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p, err := DecodeParams(raw.Capability, raw.Params)
	if err != nil {
		return err
	}
	*b = Binding{raw.Capability, p}
	return nil
}

// Prompt asks the user for text before an action runs.
type Prompt struct {
	// Question shown to the user.
	Label string `json:"label"`
	// Param that receives the answer.
	Field ActionField `json:"field"`
}

// Action is an action capability offered on a panel.
type Action struct {
	// The action to invoke.
	Capability CapabilityID `json:"capability" gents:"action"`
	// Button text.
	Label string `json:"label"`
	// Params, completed by item and prompt before invoking.
	Params Params `json:"params,omitzero"`
	// Set for per-item actions: the param that receives the item's id or title.
	Item ActionField `json:"item,omitempty"`
	// Ask the user for text first.
	Prompt *Prompt `json:"prompt,omitzero"`
	// Letter key that runs the action on keyboard surfaces.
	Hotkey string `json:"hotkey,omitempty"`
}

// UnmarshalJSON decodes params into the type the capability takes.
func (a *Action) UnmarshalJSON(data []byte) error {
	type plain Action
	var raw struct {
		plain
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p, err := DecodeParams(raw.Capability, raw.Params)
	if err != nil {
		return fmt.Errorf("action: %w", err)
	}
	*a = Action(raw.plain)
	a.Params = p
	return nil
}

// Empty is what a panel shows when its value has nothing in it.
type Empty struct {
	// Why there is nothing.
	Message string `json:"message"`
	// What the user could do about it.
	Action *Action `json:"action,omitzero"`
}

// PanelSpec is one panel of a composition.
type PanelSpec struct {
	// Panel id, unique in the composition.
	ID string `json:"id"`
	// How it renders.
	Type PanelType `json:"type"`
	// Heading.
	Title string `json:"title"`
	// Data it shows; series panels may have several.
	Bindings []Binding `json:"bindings"`
	// Order of importance; lower first, 0 only for an alert panel.
	Priority int `json:"priority"`
	// Where it goes.
	Slot Slot `json:"slot"`
	// Actions on the panel or its items.
	Actions []Action `json:"actions,omitempty"`
	// Shown instead of the value when it is an empty list.
	Empty *Empty `json:"empty,omitzero"`
}

// Composition is the composer's answer: what to show and how.
type Composition struct {
	// Attention level.
	Mode Mode `json:"mode"`
	// Heading for the whole screen.
	Title string `json:"title"`
	// Rule that matched the intent, e.g. "system" or "fallback".
	Rule string `json:"rule"`
	// Surface kind it was laid out for.
	Surface SurfaceKind `json:"surface"`
	// Panels in priority order.
	Panels []PanelSpec `json:"panels"`
	// What the composer left out, and why.
	Notes []string `json:"notes,omitempty"`
}
