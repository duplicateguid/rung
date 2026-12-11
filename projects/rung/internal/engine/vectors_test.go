package engine

// Parity with the Python selector. testdata/vectors.json holds its test vectors, whose expected objects may name
// only some response keys; testdata/responses.json holds its full output for the same descriptors, in the same
// order. Engine-dependent tests skip while Select returns ErrNotImplemented.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

const (
	testdataDir   = "../../testdata"
	vectorsFile   = "vectors.json"
	responsesFile = "responses.json"
	rulesFixture  = "../rules/testdata/rules.json"
	vectorCount   = 96
)

type vector struct {
	Name       string                     `json:"name"`
	Descriptor json.RawMessage            `json:"descriptor"`
	Expected   map[string]json.RawMessage `json:"expected"`
}

func readJSON(t *testing.T, path string, dst any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func loadVectors(t *testing.T) []vector {
	t.Helper()
	var vectors []vector
	readJSON(t, filepath.Join(testdataDir, vectorsFile), &vectors)
	if len(vectors) != vectorCount {
		t.Fatalf("%d vectors, want %d", len(vectors), vectorCount)
	}
	return vectors
}

func loadResponses(t *testing.T) []json.RawMessage {
	t.Helper()
	var responses []json.RawMessage
	readJSON(t, filepath.Join(testdataDir, responsesFile), &responses)
	if len(responses) != vectorCount {
		t.Fatalf("%d responses, want %d", len(responses), vectorCount)
	}
	return responses
}

// loadRules returns a fresh copy of the default rules, so a test may change it.
func loadRules(t *testing.T) *rules.Rules {
	t.Helper()
	r := &rules.Rules{}
	readJSON(t, rulesFixture, r)
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	return r
}

func decodeDescriptor(t *testing.T, raw []byte) model.Descriptor {
	t.Helper()
	d, err := model.DecodeDescriptor(raw, model.RootPath)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// descriptorOf returns the descriptor of the named vector.
func descriptorOf(t *testing.T, name string) model.Descriptor {
	t.Helper()
	for _, v := range loadVectors(t) {
		if v.Name == name {
			return decodeDescriptor(t, v.Descriptor)
		}
	}
	t.Fatalf("no vector %q", name)
	return model.Descriptor{}
}

func selectOrSkip(t *testing.T, d model.Descriptor, r *rules.Rules) model.Response {
	t.Helper()
	got, err := Select(d, r)
	if errors.Is(err, ErrNotImplemented) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatalf("Select(%s): %v", d.ID, err)
	}
	return got
}

func anyJSON(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func compactJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// checkExpected compares every key the vector names, rationale included.
func checkExpected(t *testing.T, encoded []byte, expected map[string]json.RawMessage) {
	t.Helper()
	var got map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range expected {
		have, ok := got[key]
		if !ok {
			t.Errorf("%s: missing, want %s", key, want)
			continue
		}
		if !reflect.DeepEqual(anyJSON(t, have), anyJSON(t, want)) {
			t.Errorf("%s = %s, want %s", key, have, want)
		}
	}
}

// TestFixturesAgree needs no engine: every descriptor decodes strictly, and every full response decodes into
// model.Response, re-encodes unchanged and agrees with its vector.
func TestFixturesAgree(t *testing.T) {
	responses := loadResponses(t)
	for i, v := range loadVectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			d := decodeDescriptor(t, v.Descriptor)
			var resp model.Response
			if err := model.DecodeStrict(responses[i], &resp, model.RootPath); err != nil {
				t.Fatal(err)
			}
			encoded, err := model.MarshalJSON(resp)
			if err != nil {
				t.Fatal(err)
			}
			if resp.ID != d.ID || compactJSON(t, encoded) != compactJSON(t, responses[i]) {
				t.Errorf("response %s does not round-trip for descriptor %s", resp.ID, d.ID)
			}
			checkExpected(t, encoded, v.Expected)
		})
	}
}

// TestVectors requires every key of each vector and byte parity with the Python selector's full output.
func TestVectors(t *testing.T) {
	responses := loadResponses(t)
	r := loadRules(t)
	for i, v := range loadVectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			got := selectOrSkip(t, decodeDescriptor(t, v.Descriptor), r)
			encoded, err := model.MarshalJSON(got)
			if err != nil {
				t.Fatal(err)
			}
			checkExpected(t, encoded, v.Expected)
			if compactJSON(t, encoded) != compactJSON(t, responses[i]) {
				t.Errorf("got %s\nwant %s", compactJSON(t, encoded), compactJSON(t, responses[i]))
			}
		})
	}
}
