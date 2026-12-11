package rules

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Target is the model-family mapping of one agent tool. The ladder and rules stay shared by every tool; a family a
// tool cannot spawn is replaced after selection by the family it maps to. A family without an entry is unchanged.
type Target struct {
	Families map[model.Family]model.Family `json:"families" yaml:"families"`
}

// Family is the family f maps to under t: its entry in Families, else f itself.
func (t Target) Family(f model.Family) model.Family {
	if mapped, ok := t.Families[f]; ok {
		return mapped
	}
	return f
}

// TargetNamePattern is the form of a target name.
const TargetNamePattern = `^[a-z][a-z0-9-]*$`

var targetNameRE = regexp.MustCompile(TargetNamePattern)

// Target returns the target called name; ok is false when the rules define none by that name.
func (r *Rules) Target(name string) (Target, bool) {
	t, ok := r.Targets[name]
	return t, ok
}

// TargetNames lists the defined target names, sorted.
func (r *Rules) TargetNames() []string {
	return slices.Sorted(maps.Keys(r.Targets))
}

// checkTargets requires every target name to match TargetNamePattern, and every mapping to go from a known family
// to a family that rules.families defines limits for, so the mapped effort can be clamped.
func (r *Rules) checkTargets() error {
	base := rulesPath("targets")
	for _, name := range r.TargetNames() {
		path := model.FieldPath(base, name)
		if !targetNameRE.MatchString(name) {
			return model.Invalid(path, "target name %q must match %s", name, TargetNamePattern)
		}
		if err := r.checkTarget(model.FieldPath(path, segFamilies), r.Targets[name]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rules) checkTarget(path string, t Target) error {
	for _, from := range slices.Sorted(maps.Keys(t.Families)) {
		at := model.FieldPath(path, string(from))
		if err := model.CheckEnum(at, from); err != nil {
			return err
		}
		to := t.Families[from]
		if _, ok := r.Families[to]; !ok {
			return model.Invalid(at, msgNotFamilyKey, string(to))
		}
	}
	return nil
}

// msgNotFamilyKey reports a family that rules.families gives no effort limits for.
const msgNotFamilyKey = "%q is not a key of rules.families"

// joinedTargetNames is the defined target names for an error message.
func (r *Rules) joinedTargetNames() string {
	names := r.TargetNames()
	if len(names) == 0 {
		return "none defined"
	}
	return strings.Join(names, ", ")
}

// UnknownTarget is the error for a target name the rules do not define.
func (r *Rules) UnknownTarget(path, name string) error {
	return model.Invalid(path, "unknown target %q; targets: %s", name, r.joinedTargetNames())
}
