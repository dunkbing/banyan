package agents

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"

	"banyan/packages/api"
)

// The web client is generated from the OpenAPI document, so its field names must be those of the Go types.
func TestJSONMatchesOpenAPI(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(api.OpenAPI, &document); err != nil {
		t.Fatal(err)
	}
	for schema, value := range map[string]any{"Agent": Agent{}, "NewAgent": NewAgent{}, "AskAgentBody": askBody{},
		"AgentSource": Source{}, "AgentAnswer": Answer{}, "AgentLogEntry": LogEntry{}, "LibraryDocument": Document{},
		"LibrarySection": Section{}, "LibraryCell": Cell{}, "OpenLibraryDocument": openDocument{}, "LeaveBalance": Leave{}} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		got := slices.Sorted(maps.Keys(fields))
		want := slices.Sorted(maps.Keys(document.Components.Schemas[schema].Properties))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: Go has %v, OpenAPI has %v", schema, got, want)
		}
	}
}
