package model

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func baseDescriptor() Descriptor {
	return Descriptor{
		ID: "B1", WorkKind: WorkImplement, WritesCode: true, Verifier: VerifierUnitTests, SpecPrecision: SpecClear,
		Novelty: NoveltyAdaptPattern, RiskDomains: []RiskDomain{RiskAuth}, IndependentSeams: 1,
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Descriptor)
		want   string
	}{
		{"valid", func(*Descriptor) {}, ""},
		{"valid plan", func(d *Descriptor) { d.WorkKind, d.WritesCode = WorkPlan, false }, ""},
		{"valid single override", func(d *Descriptor) {
			d.UserOverride = &UserOverride{Pattern: PatternSingle, Profile: ProfileP2, Effort: EffortHigh}
		}, ""},
		{"work kind", func(d *Descriptor) { d.WorkKind = "build" }, `$.work_kind: "build" is not one of`},
		{"verifier", func(d *Descriptor) { d.Verifier = "" }, `$.verifier: "" is not one of`},
		{"spec", func(d *Descriptor) { d.SpecPrecision = "vague" }, "$.spec_precision:"},
		{"novelty", func(d *Descriptor) { d.Novelty = "new" }, "$.novelty:"},
		{"prior failure", func(d *Descriptor) { d.PriorFailure = "crash" }, "$.prior_failure:"},
		{"risk domain", func(d *Descriptor) { d.RiskDomains = []RiskDomain{RiskAuth, "weather"} },
			"$.risk_domains[1]:"},
		{"duplicate risk", func(d *Descriptor) { d.RiskDomains = []RiskDomain{RiskAuth, RiskAuth} },
			`$.risk_domains: items must be unique ("auth" repeats)`},
		{"seams", func(d *Descriptor) { d.IndependentSeams = 0 }, "$.independent_seams: 0 is below minimum 1"},
		{"context", func(d *Descriptor) { d.EstContextTokens = -1 }, "$.est_context_tokens: -1 is below minimum 0"},
		{"depth low", func(d *Descriptor) { d.Depth = -1 }, "$.depth: -1 is below minimum 0"},
		{"depth high", func(d *Descriptor) { d.Depth = 2 }, "$.depth: 2 is above maximum 1"},
		{"attempt", func(d *Descriptor) { d.Attempt = -1 }, "$.attempt: -1 is below minimum 0"},
		{"override pattern", func(d *Descriptor) { d.UserOverride = &UserOverride{Pattern: PatternReviewLoop} },
			`$.user_override.pattern: "review_loop" is not one of: single, decompose`},
		{"override profile", func(d *Descriptor) { d.UserOverride = &UserOverride{Profile: "P9"} },
			"$.user_override.profile:"},
		{"override effort", func(d *Descriptor) { d.UserOverride = &UserOverride{Effort: "huge"} },
			"$.user_override.effort:"},
		{"decompose profile", func(d *Descriptor) {
			d.UserOverride = &UserOverride{Pattern: PatternDecompose, Profile: ProfileP2}
		}, "$.user_override: " + MsgDecomposeCombined},
		{"decompose effort", func(d *Descriptor) {
			d.UserOverride = &UserOverride{Pattern: PatternDecompose, Effort: EffortLow}
		}, "$.user_override: " + MsgDecomposeCombined},
		{"plan writes code", func(d *Descriptor) { d.WorkKind = WorkPlan }, "$.writes_code: " + MsgPlanWritesCode},
		{"plan decompose", func(d *Descriptor) {
			d.WorkKind, d.WritesCode = WorkPlan, false
			d.UserOverride = &UserOverride{Pattern: PatternDecompose}
		}, "$.user_override: " + MsgPlanDecompose},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := baseDescriptor()
			tt.mutate(&d)
			err := d.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || !strings.HasPrefix(err.Error(), tt.want) {
				t.Fatalf("error = %v, want prefix %q", err, tt.want)
			}
		})
	}
}

func TestValidateAtUsesPath(t *testing.T) {
	d := baseDescriptor()
	d.Depth = 5
	err := d.ValidateAt(IndexPath(RootPath, 3))
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Path != "$[3].depth" {
		t.Fatalf("error = %#v", err)
	}
}

func TestWithDefaultsAndAccessors(t *testing.T) {
	d := baseDescriptor()
	if !d.NeedsCode() || !d.IsLocalOnly() || d.Failure() != FailureNone || !d.Override().IsZero() {
		t.Fatal("absent fields do not read as their defaults")
	}
	def := Defaults{NeedsCodeUnderstanding: false, PriorFailure: FailureNone,
		UserOverride: UserOverride{Effort: EffortLow}}
	got := d.WithDefaults(def)
	if got.NeedsCode() || got.Failure() != FailureNone || got.Override().Effort != EffortLow {
		t.Fatalf("defaults not applied: %+v", got)
	}
	got.RiskDomains[0] = RiskBilling
	if d.RiskDomains[0] != RiskAuth {
		t.Fatal("WithDefaults shares the risk_domains slice")
	}

	d.NeedsCodeUnderstanding = Ptr(true)
	d.LocalOnly = Ptr(false)
	d.PriorFailure = FailureLoopCapHit
	d.UserOverride = &UserOverride{}
	got = d.WithDefaults(def)
	if !got.NeedsCode() || got.IsLocalOnly() || got.Failure() != FailureLoopCapHit || !got.Override().IsZero() {
		t.Fatalf("present fields overwritten: %+v", got)
	}
}

func TestErrorHelpers(t *testing.T) {
	if got := FieldPath(IndexPath(RootPath, 2), "id"); got != "$[2].id" {
		t.Fatalf("path = %q", got)
	}
	if err := CheckEnum("$.x", EffortLow); err != nil {
		t.Fatal(err)
	}
	if err := Invalid("$.x", "bad %d", 1); err.Error() != "$.x: bad 1" {
		t.Fatalf("Invalid = %q", err)
	}
}

func TestMarshalJSONMatchesPython(t *testing.T) {
	for _, name := range []string{"single", "review_loop", "review_policy", "no_profile"} {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata", "response_"+name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var resp Response
			if err := DecodeStrict(want, &resp, RootPath); err != nil {
				t.Fatalf("Python output does not decode strictly: %v", err)
			}
			got, err := MarshalJSON(resp)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != strings.TrimSuffix(string(want), "\n") {
				t.Fatalf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestMarshalJSONEscaping(t *testing.T) {
	// json.dumps({"id": "café <a&b> 😀", "n": []}, indent=2)
	want := "{\n  \"id\": \"caf\\u00e9 <a&b> \\ud83d\\ude00\",\n  \"n\": []\n}"
	got, err := MarshalJSON(struct {
		ID string   `json:"id"`
		N  []string `json:"n"`
	}{"café <a&b> 😀", []string{}})
	if err != nil || string(got) != want {
		t.Fatalf("got %s, %v\nwant %s", got, err, want)
	}
	got, err = MarshalJSONUnicode(map[string]string{"id": "café <a>"})
	if err != nil || string(got) != "{\n  \"id\": \"café <a>\"\n}" {
		t.Fatalf("MarshalJSONUnicode = %s, %v", got, err)
	}
	// json.dumps("a\x7fb\n") is "a\u007fb\n".
	got, err = MarshalJSON("a\x7fb\n")
	if err != nil || string(got) != `"a\u007fb\n"` {
		t.Fatalf("DEL: %s, %v", got, err)
	}
	if _, err := MarshalJSON(func() {}); err == nil {
		t.Fatal("unsupported value marshalled")
	}
}

// TestRequestRejections ports the Python selector's request validation cases, from JSON input to error path.
func TestRequestRejections(t *testing.T) {
	planBlock := func(extra string, writes bool) string {
		fields := descriptorFields()
		fields["work_kind"] = json.RawMessage(`"plan"`)
		fields["writes_code"] = json.RawMessage(strconv.FormatBool(writes))
		if extra != "" {
			fields["user_override"] = json.RawMessage(extra)
		}
		return encodeFields(fields)
	}
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"missing field", withoutField("verifier"), "$: missing required field 'verifier'"},
		{"empty object", `{}`, "$: missing required field 'id'"},
		{"bad json", `{not json`, "$: invalid JSON"},
		{"bad enum", withField("work_kind", `"nope"`), "$.work_kind:"},
		{"depth string", withField("depth", `"0"`), "$.depth:"},
		{"writes_code integer", withField("writes_code", "1"), "$.writes_code:"},
		{"no seams", withField("independent_seams", "0"), "$.independent_seams:"},
		{"unknown override key", withField("user_override", `{"bogus": 1}`), "$.user_override:"},
		{"repeated risk", withField("risk_domains", `["auth", "auth"]`), "$.risk_domains:"},
		{"integration branch type", withField("integration_branch", "3"), "$.integration_branch:"},
		{"plan writes code", planBlock("", true), "$.writes_code: work_kind=plan"},
		{"plan decompose", planBlock(`{"pattern": "decompose"}`, false), "$.user_override: work_kind=plan"},
		{"plan single", planBlock(`{"pattern": "single"}`, false), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, isList, err := DecodeDescriptors([]byte(tt.input))
			if isList {
				t.Fatal("an object decoded as a list")
			}
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || !strings.HasPrefix(err.Error(), tt.want) {
				t.Fatalf("error = %v, want prefix %q", err, tt.want)
			}
		})
	}
}
