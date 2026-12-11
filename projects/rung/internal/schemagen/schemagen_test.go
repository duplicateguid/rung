package schemagen

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

var update = flag.Bool("update", false, "rewrite the committed schemas")

const (
	schemaDir   = "../../../../schemas"
	vectorsPath = "../../testdata/vectors.json"
	rulesPath   = "../rules/testdata/rules.json"
	responses   = "../model/testdata/response_*.json"
)

func TestMain(m *testing.M) {
	flag.Parse()
	if *update {
		if err := WriteAll(schemaDir); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decode(t *testing.T, data []byte) any {
	t.Helper()
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func compile(t *testing.T, name Name) *jsonschema.Schema {
	t.Helper()
	data, err := Generate(name)
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name.FileName(), decode(t, data)); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(name.FileName())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCommittedSchemasAreCurrent(t *testing.T) {
	for _, name := range names {
		t.Run(string(name), func(t *testing.T) {
			want, err := Generate(name)
			if err != nil {
				t.Fatal(err)
			}
			got := readFile(t, filepath.Join(schemaDir, name.FileName()))
			if !bytes.Equal(got, want) {
				t.Errorf("%s is stale; run: go test ./internal/schemagen -update", name.FileName())
			}
		})
	}
}

func TestGenerateUnknownName(t *testing.T) {
	if _, err := Generate("nope"); err == nil {
		t.Fatal("want error")
	}
	if got := len(Name("").EnumValues()); got != len(names) {
		t.Fatalf("EnumValues = %d, want %d", got, len(names))
	}
}

func TestWriteAll(t *testing.T) {
	dir := t.TempDir()
	if err := WriteAll(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		readFile(t, filepath.Join(dir, name.FileName()))
	}
	if err := WriteAll(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("want error for a missing directory")
	}
}

type vector struct {
	Name       string         `json:"name"`
	Descriptor map[string]any `json:"descriptor"`
	Expected   map[string]any `json:"expected"`
}

func vectors(t *testing.T) []vector {
	t.Helper()
	var out []vector
	if err := json.Unmarshal(readFile(t, vectorsPath), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("no vectors")
	}
	return out
}

func validate(t *testing.T, s *jsonschema.Schema, doc any) error {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return s.Validate(decode(t, data))
}

func TestVectorDescriptorsMatchRequestSchema(t *testing.T) {
	s := compile(t, Request)
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			if err := validate(t, s, v.Descriptor); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestVectorResponsesMatchResponseSchema fills the base fields a vector leaves out with null, as the selector
// emits them.
func TestVectorResponsesMatchResponseSchema(t *testing.T) {
	s := compile(t, Response)
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			doc := map[string]any{"unit": nil, "pr_target": nil, "execution_location": nil}
			for k, value := range v.Expected {
				doc[k] = value
			}
			if err := validate(t, s, doc); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestResponseSchema(t *testing.T) {
	s := compile(t, Response)
	paths, err := filepath.Glob(responses)
	if err != nil || len(paths) == 0 {
		t.Fatalf("no response fixtures: %v", err)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			if err := s.Validate(decode(t, readFile(t, path))); err != nil {
				t.Error(err)
			}
		})
	}
	t.Run("all nullable fields null", func(t *testing.T) {
		if err := validate(t, s, model.Response{ID: "a", Pattern: model.PatternHuman}); err != nil {
			t.Error(err)
		}
	})
	t.Run("non-null model_id", func(t *testing.T) {
		doc := model.Response{ID: "a", Pattern: model.PatternHuman, ModelID: model.Ptr("x")}
		if validate(t, s, doc) == nil {
			t.Error("want rejection")
		}
	})
}
