package shapes

import (
	"encoding/json"
	"strings"
	"testing"
)

// The one thing this package must never do is carry somebody's words into a
// file that gets committed.
func TestRedactKeepsShapeAndDropsContent(t *testing.T) {
	raw := `{
		"type": "user",
		"uuid": "3f2a91bc-1111-4222-8333-444455556666",
		"cwd": "/Users/someone/Documents/secret-startup/api",
		"message": {"role": "user", "content": "the staging password is hunter2, rotate it"},
		"toolUseResult": {"filePath": "/Users/someone/src/billing.go", "numLines": 42},
		"files": {"/Users/someone/src/billing.go": {"added": 3}},
		"model": "claude-opus-5",
		"version": "2.1.259"
	}`
	out := string(Redact([]byte(raw)))

	for _, gone := range []string{"hunter2", "rotate", "someone", "secret-startup", "billing", "Documents"} {
		if strings.Contains(out, gone) {
			t.Errorf("redacted record still contains %q:\n%s", gone, out)
		}
	}
	// What a reader branches on has to survive, or the fixture tests nothing.
	for _, kept := range []string{`"type":"user"`, `"role":"user"`, `"model":"claude-opus-5"`, `"version":"2.1.259"`, "numLines", "toolUseResult", "filePath", ".go"} {
		if !strings.Contains(out, kept) {
			t.Errorf("redacted record lost %q:\n%s", kept, out)
		}
	}
	if !json.Valid([]byte(out)) {
		t.Errorf("redacted record is not JSON: %s", out)
	}
}

func TestRedactSurvivesAnything(t *testing.T) {
	for _, src := range []string{
		``, `{`, `{}`, `[]`, `null`, `"bare"`, `{"a":[[[1]]]}`, `{"":""}`,
		`{"a":` + strings.Repeat(`{"b":`, 200) + `1` + strings.Repeat(`}`, 200) + `}`,
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Redact(%.30q) panicked: %v", src, r)
				}
			}()
			if out := Redact([]byte(src)); !json.Valid(out) {
				t.Errorf("Redact(%.30q) = %q, which is not JSON", src, out)
			}
		}()
	}
}

// Two records are the same shape when they carry the same fields, whatever is
// in them — and different shapes the moment a provider adds one.
func TestOfDistinguishesFieldsNotValues(t *testing.T) {
	a := Of("claude", "2.1.259", []byte(`{"type":"assistant","message":{"role":"assistant","content":"one"}}`))
	b := Of("claude", "2.1.259", []byte(`{"type":"assistant","message":{"role":"assistant","content":"something else entirely"}}`))
	c := Of("claude", "2.1.259", []byte(`{"type":"assistant","message":{"role":"assistant","content":"one","thinking":"hm"}}`))
	if a.Key != b.Key {
		t.Errorf("same fields gave two keys:\n%s\n%s", a.Key, b.Key)
	}
	if a.Key == c.Key {
		t.Errorf("a new field did not make a new shape: %s", c.Key)
	}
	if a.Type != "assistant" {
		t.Errorf("type = %q, want assistant", a.Type)
	}
}

func TestOfNamesNestedTypesAndFindsTheVersion(t *testing.T) {
	s := Of("codex", "", []byte(`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"command_execution"}}}`))
	if s.Type != "event_msg:item_completed:command_execution" {
		t.Errorf("type = %q, want the nested names", s.Type)
	}
	meta := Of("codex", "", []byte(`{"type":"session_meta","payload":{"cli_version":"0.153.4","id":"x"}}`))
	if meta.Version != "0.153.4" {
		t.Errorf("version = %q, want the one in the record", meta.Version)
	}
	if got := Of("codex", "0.153.4", []byte(`{"type":"turn_context","payload":{"schema_version":"1"}}`)); got.Version != "0.153.4" {
		t.Errorf("version = %q, want the one the file already established", got.Version)
	}
}

// An array is capped, so one enormous record does not become one enormous
// fixture, and the shape of "a list of these" is kept.
func TestRedactCapsArrays(t *testing.T) {
	var items []string
	for range 50 {
		items = append(items, `{"type":"text","text":"a sentence someone wrote"}`)
	}
	out := Redact([]byte(`{"content":[` + strings.Join(items, ",") + `]}`))
	var got struct {
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Content) != maxItems {
		t.Errorf("kept %d items, want %d", len(got.Content), maxItems)
	}
}

// What real records carry beyond words: times, counts that are zero, paths
// whose extension is not a plain word, and text too long to spell out. Each
// keeps only what a reader could branch on.
func TestRedactKeepsOnlyTheFormOfValues(t *testing.T) {
	raw := `{
		"type": "tool_result",
		"timestamp": "2026-11-29T19:47:03.512Z",
		"exit_code": 0,
		"duration_ms": 1830,
		"filePath": "/Users/someone/notes/draft.v-2",
		"backup": "/Users/someone/notes/archive.verylongextension",
		"output": "` + strings.Repeat("secret ", 1000) + `"
	}`
	var got map[string]any
	if err := json.Unmarshal(Redact([]byte(raw)), &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"timestamp":   "2026-01-01T00:00:00.000Z",
		"exit_code":   float64(0), // zero stays zero: success and a count of nothing read differently
		"duration_ms": float64(1),
		"filePath":    "/Users/me/project/file", // ".v-2" is not an extension a reader branches on
		"backup":      "/Users/me/project/file",
		"output":      "text-6kb",
	} {
		if got[key] != want {
			t.Errorf("%s = %#v, want %#v", key, got[key], want)
		}
	}
}

// A record's name is its type names outermost first, and side by side in
// order of where they sit, however the writer ordered the keys. A Claude tool
// result carries one type in its message and another in its result.
func TestOfNamesTypesTheSameWhateverTheKeyOrder(t *testing.T) {
	for _, raw := range []string{
		`{"type":"user","message":{"type":"message"},"toolUseResult":{"type":"text"}}`,
		`{"toolUseResult":{"type":"text"},"message":{"type":"message"},"type":"user"}`,
	} {
		if s := Of("claude", "", []byte(raw)); s.Type != "user:message:text" {
			t.Errorf("Of(%s).Type = %q, want user:message:text", raw, s.Type)
		}
	}
}
