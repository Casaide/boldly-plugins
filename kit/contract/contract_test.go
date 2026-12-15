package contract

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestCompositionRoundTrip(t *testing.T) {
	c := Composition{
		Mode: ModeFocus, Title: "House jobs", Rule: "house", Surface: SurfaceLaptop,
		Panels: []PanelSpec{{
			ID: "house-jobs", Type: PanelChecklist, Title: "House jobs", Priority: 1, Slot: SlotPrimary,
			Bindings: []Binding{Bind(TaskList, TaskListParams{Lists: []string{"House"}, Tags: []string{"house"}})},
			Actions: []Action{
				{Capability: TaskComplete, Label: "Done", Params: IDParams{}, Item: FieldID, Hotkey: "d"},
				{Capability: TaskCreate, Label: "Add job", Params: TaskCreateParams{List: "House"}, Prompt: &Prompt{"New house job", FieldTitle}},
			},
			Empty: &Empty{Message: "nothing"},
		}},
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"mode":"focus","title":"House jobs","rule":"house","surface":"laptop","panels":[{"id":"house-jobs","type":"checklist","title":"House jobs","bindings":[{"capability":"task.list","params":{"lists":["House"],"tags":["house"]}}],"priority":1,"slot":"primary","actions":[{"capability":"task.complete","label":"Done","params":{"id":""},"item":"id","hotkey":"d"},{"capability":"task.create","label":"Add job","params":{"title":"","list":"House"},"prompt":{"label":"New house job","field":"title"}}],"empty":{"message":"nothing"}}]}`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
	var back Composition
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, c) {
		t.Errorf("round trip mismatch:\n%+v\n%+v", back, c)
	}
}

func TestValueKeepsEmptyLists(t *testing.T) {
	b, _ := json.Marshal(Value{Kind: ValueTasks, Tasks: []Task{}})
	if string(b) != `{"kind":"tasks","tasks":[]}` {
		t.Errorf("got %s", b)
	}
}

func TestLiveValueEncoding(t *testing.T) {
	v := LiveValue{
		Binding: Bind(MetricGet, MetricParams{Name: MetricCPU}),
		At:      time.Unix(1700000000, 0).UTC(),
		Value:   &Value{Kind: ValueMetric, Metric: &Metric{Name: MetricCPU, Provider: "netdata", Unit: "%", Value: 42.5, At: time.Unix(1700000000, 0).UTC()}},
	}
	b, _ := json.Marshal(v)
	want := `{"binding":{"capability":"metric.get","params":{"name":"cpu"}},"at":"2023-11-14T22:13:20Z","value":{"kind":"metric","metric":{"name":"cpu","provider":"netdata","unit":"%","value":42.5,"at":"2023-11-14T22:13:20Z"}}}`
	if string(b) != want {
		t.Errorf("got %s", b)
	}
}

func TestDecodeParams(t *testing.T) {
	p, err := DecodeParams(TaskCreate, []byte(`{"title":"Bleed radiators","list":"House","tags":["house"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.(TaskCreateParams); got.List != "House" || got.Tags[0] != "house" {
		t.Errorf("params = %+v", got)
	}
	if _, err := DecodeParams(TaskCreate, []byte(`{"page":"House"}`)); err == nil {
		t.Error("unknown fields should fail")
	}
	if p, _ := DecodeParams(AlertList, nil); p != (NoParams{}) {
		t.Errorf("empty params = %#v", p)
	}
}

func TestSpecs(t *testing.T) {
	for _, s := range Specs {
		if s.ID.Entity() == "" || s.ID.Verb() == "" {
			t.Errorf("%s: not <entity>.<verb>", s.ID)
		}
		if s.Action && s.Live {
			t.Errorf("%s: actions cannot be live", s.ID)
		}
	}
}
