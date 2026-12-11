package model

import (
	"encoding"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// enumCase exercises one enum type through fresh values from newValue.
type enumCase struct {
	name     string
	values   []string
	newValue func() (encoding.TextUnmarshaler, func() string, func() bool)
}

func enumCaseFor[T interface {
	~string
	Enum
	Valid() bool
}, P interface {
	*T
	encoding.TextUnmarshaler
}](name string) enumCase {
	var zero T
	return enumCase{
		name:   name,
		values: zero.EnumValues(),
		newValue: func() (encoding.TextUnmarshaler, func() string, func() bool) {
			v := new(T)
			return P(v), func() string { return string(*v) }, func() bool { return (*v).Valid() }
		},
	}
}

func allEnumCases() []enumCase {
	return []enumCase{
		enumCaseFor[WorkKind]("WorkKind"),
		enumCaseFor[Verifier]("Verifier"),
		enumCaseFor[SpecPrecision]("SpecPrecision"),
		enumCaseFor[Novelty]("Novelty"),
		enumCaseFor[RiskDomain]("RiskDomain"),
		enumCaseFor[Profile]("Profile"),
		enumCaseFor[Family]("Family"),
		enumCaseFor[Effort]("Effort"),
		enumCaseFor[Pattern]("Pattern"),
		enumCaseFor[PriorFailure]("PriorFailure"),
		enumCaseFor[Unit]("Unit"),
		enumCaseFor[Location]("Location"),
		enumCaseFor[StepKind]("StepKind"),
		enumCaseFor[Next]("Next"),
	}
}

func TestEnumsAcceptTheirValues(t *testing.T) {
	for _, tc := range allEnumCases() {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.values) == 0 {
				t.Fatal("no values")
			}
			for _, want := range tc.values {
				u, get, valid := tc.newValue()
				if err := u.UnmarshalText([]byte(want)); err != nil {
					t.Fatalf("UnmarshalText(%q): %v", want, err)
				}
				if get() != want || !valid() {
					t.Fatalf("got %q valid=%v, want %q", get(), valid(), want)
				}
			}
		})
	}
}

func TestEnumsRejectUnknownValues(t *testing.T) {
	for _, tc := range allEnumCases() {
		for _, bad := range []string{"", "bogus", strings.ToUpper(tc.values[0]) + "x"} {
			t.Run(tc.name+"/"+bad, func(t *testing.T) {
				u, get, valid := tc.newValue()
				err := u.UnmarshalText([]byte(bad))
				var enumErr *EnumError
				if !errors.As(err, &enumErr) {
					t.Fatalf("UnmarshalText(%q) error = %v, want *EnumError", bad, err)
				}
				if !slices.Equal(enumErr.Allowed, tc.values) || enumErr.Value != bad {
					t.Fatalf("EnumError = %+v", enumErr)
				}
				if !strings.Contains(err.Error(), tc.values[0]) {
					t.Fatalf("message %q does not list allowed values", err)
				}
				if get() != "" || valid() {
					t.Fatalf("value changed to %q on error", get())
				}
			})
		}
	}
}

func TestEnumJSONRoundTrip(t *testing.T) {
	var e Effort
	if err := json.Unmarshal([]byte(`"xhigh"`), &e); err != nil || e != EffortXHigh {
		t.Fatalf("Unmarshal = %q, %v", e, err)
	}
	if err := json.Unmarshal([]byte(`"extreme"`), &e); err == nil {
		t.Fatal("unknown effort accepted")
	}
	out, err := json.Marshal(map[Profile]Effort{ProfileP3b: EffortLow})
	if err != nil || string(out) != `{"P3b":"low"}` {
		t.Fatalf("Marshal = %s, %v", out, err)
	}
}

func TestPatternHasProfile(t *testing.T) {
	tests := []struct {
		pattern Pattern
		want    bool
	}{
		{PatternSingle, true},
		{PatternDecompose, true},
		{PatternReviewLoop, false},
		{PatternRefineSpec, false},
		{PatternHuman, false},
		{Pattern("bogus"), false},
	}
	for _, tt := range tests {
		if got := tt.pattern.HasProfile(); got != tt.want {
			t.Errorf("%q.HasProfile() = %v, want %v", tt.pattern, got, tt.want)
		}
	}
}

func TestNext(t *testing.T) {
	if p, ok := NextProfile(ProfileP4M).Profile(); !ok || p != ProfileP4M {
		t.Fatalf("NextProfile(P4M).Profile() = %q, %v", p, ok)
	}
	for _, n := range []Next{NextHuman, NextReviewLoop} {
		if _, ok := n.Profile(); ok {
			t.Errorf("%q names a profile", n)
		}
		if !n.Valid() {
			t.Errorf("%q not valid", n)
		}
	}
	values := Next("").EnumValues()
	if len(values) != len(profiles)+2 || values[len(values)-1] != string(PatternHuman) {
		t.Fatalf("EnumValues = %v", values)
	}
}

func TestParseEnum(t *testing.T) {
	got, err := ParseEnum("unit", units, "task_agent")
	if err != nil || got != UnitTaskAgent {
		t.Fatalf("ParseEnum = %q, %v", got, err)
	}
	if _, err := ParseEnum("unit", units, "thread"); err == nil {
		t.Fatal("unknown unit accepted")
	}
}
