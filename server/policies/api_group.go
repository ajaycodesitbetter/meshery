package policies

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/meshery/schemas/models/v1beta1/component"
	"github.com/meshery/schemas/models/v1beta1/pattern"
	"github.com/meshery/schemas/models/v1beta2/relationship"
)

// apiGroupPath is the one path a relationship can name to read a component's
// API group. It is a projection, not a field: nothing in the design holds it,
// and nothing may write it.
var apiGroupPath = []string{"component", "apiGroup"}

// componentAPIGroup derives a component's API group from component.version.
//
// One shape projects a group: "<group>/<version>" where the first segment is a
// valid Kubernetes API group and the second is a version. Everything else
// resolves nothing (ok=false) rather than a guess:
//   - a bare "v1" is not proof that a component is Kubernetes core. Models
//     version themselves as "v1" or "1.0", so a slashless spelling would project
//     a confident and false group, and an empty group is not something the
//     version string can establish on its own.
//   - a malformed version ("apps/", "/v1", "apps/v1/extra") is rejected instead
//     of yielding a partial group, and so is any version carrying whitespace,
//     which is never part of a group or a version.
//   - a group segment that is not a lowercase DNS subdomain is rejected, so a
//     version like "apps!/v1" cannot write "apps!" into a reference.
//   - a version-first spelling is rejected where the two segments cannot be told
//     apart: a first segment that starts with a digit or with "v<digit>"
//     ("1.0.0/beta", "v1/beta") is a version, not a group. The cost is that a
//     real group of that shape would not project; no shipped component has one.
func componentAPIGroup(comp *component.ComponentDefinition) (string, bool) {
	if comp == nil {
		return "", false
	}
	version := comp.Component.Version
	if version == "" {
		return "", false
	}
	// Whitespace is never part of an API group or version, so a version that
	// carries any is malformed: "apps/ " must not project "apps".
	if strings.IndexFunc(version, unicode.IsSpace) >= 0 {
		return "", false
	}
	parts := strings.Split(version, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	group, apiVersion := parts[0], parts[1]
	if !isAPIGroupSegment(group) || !isAPIVersionSegment(apiVersion) {
		return "", false
	}
	return group, true
}

// isAPIGroupSegment reports whether segment can be a Kubernetes API group: a
// lowercase DNS subdomain (RFC 1123), which is what the API server requires of
// a group name.
func isAPIGroupSegment(segment string) bool {
	if len(segment) > 253 || !dnsSubdomainPattern.MatchString(segment) {
		return false
	}
	// A first segment that starts with a digit, or with "v" followed by a digit,
	// is a version written before the group ("1.0.0/beta", "v1/beta"). Rejecting
	// it keeps a version-first spelling from projecting its version as a group.
	if segment[0] >= '0' && segment[0] <= '9' {
		return false
	}
	if len(segment) > 1 && segment[0] == 'v' && segment[1] >= '0' && segment[1] <= '9' {
		return false
	}
	return true
}

// isAPIVersionSegment reports whether segment can be an API version: lowercase
// alphanumerics only, which covers "v1", "v1beta1" and the ASO spellings such
// as "v1api20210101".
func isAPIVersionSegment(segment string) bool {
	if segment == "" {
		return false
	}
	for _, r := range segment {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// dnsSubdomainPattern is RFC 1123 subdomain syntax: lowercase alphanumerics,
// '-' and '.', with every label starting and ending alphanumeric.
var dnsSubdomainPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

// isAPIGroupPath reports whether path names the API group projection exactly.
// Only the exact path resolves: not a prefix of it, not configuration.apiGroup,
// not a wildcard. A relationship opts in by naming it, so every other path still
// resolves only to what the object literally holds (meshery/meshery#26177).
func isAPIGroupPath(path []string) bool {
	if len(path) != len(apiGroupPath) {
		return false
	}
	for i := range apiGroupPath {
		if path[i] != apiGroupPath[i] {
			return false
		}
	}
	return true
}

// guardProjectionWrite rejects a write that targets the projection. The
// projection is derived on read, so a value written at its path is not stored:
// the write would report a change that never happened and be re-emitted on every
// pass. checkEnvelopeHolds cannot catch that on its own, because the trial patch
// reads back through the same projection and agrees with itself.
func guardProjectionWrite(path []string) error {
	if isAPIGroupPath(path) {
		return fmt.Errorf("%v is a read-only projection and cannot be written", path)
	}
	return nil
}

// relationshipWritesProjection reports the first selector patch in rel that
// writes the projection, or nil when the relationship only reads it.
func relationshipWritesProjection(rel *relationship.RelationshipDefinition) error {
	if rel == nil || rel.Selectors == nil {
		return nil
	}
	for _, ss := range *rel.Selectors {
		sides := append(append([]relationship.SelectorItem{}, ss.Allow.From...), ss.Allow.To...)
		for _, sel := range sides {
			// Every write syntax the engine supports: the selector's own patch,
			// and the match-level refs a binding falls back to in
			// patchBindingMatchFields. Missing either one lets a relationship reach
			// the projection by a route the prefilter never saw.
			if patch := sel.RelationshipDefinitionSelectorsPatch; patch != nil && patch.MutatedRef != nil {
				for _, ref := range *patch.MutatedRef {
					if isAPIGroupPath(ref) {
						return fmt.Errorf("relationship %s patches %v, which is a read-only projection derived from component.version", rel.ID, ref)
					}
				}
			}
			if sel.Match == nil {
				continue
			}
			for _, items := range []*[]relationship.MatchSelectorItem{sel.Match.From, sel.Match.To} {
				if items == nil {
					continue
				}
				for _, item := range *items {
					if item.MutatedRef == nil {
						continue
					}
					for _, ref := range *item.MutatedRef {
						if isAPIGroupPath(ref) {
							return fmt.Errorf("relationship %s patches %v through a match selector, which is a read-only projection derived from component.version", rel.ID, ref)
						}
					}
				}
			}
		}
	}
	return nil
}

// rejectRelationshipsWritingProjection filters the relationship definitions a
// design is evaluated against, returning one error per relationship that patches
// the projection. Identification never runs on those definitions, so a
// relationship cannot be identified from one; a relationship already saved in
// the design stays there and is skipped only when its patches would be applied.
func rejectRelationshipsWritingProjection(rels []*relationship.RelationshipDefinition) ([]*relationship.RelationshipDefinition, []error) {
	kept := make([]*relationship.RelationshipDefinition, 0, len(rels))
	var errs []error
	for _, rel := range rels {
		if err := relationshipWritesProjection(rel); err != nil {
			errs = append(errs, err)
			continue
		}
		kept = append(kept, rel)
	}
	return kept, errs
}

// splitRelationshipsWritingProjection partitions relationships into those that
// may be evaluated and those that write the read-only projection. The rejected
// ones are left out of every evaluation pass, not only identification:
// validation and side effects iterate design.Relationships, so a saved
// relationship that also writes a normal field would otherwise still apply that
// field after being rejected for the projection.
func splitRelationshipsWritingProjection(rels []*relationship.RelationshipDefinition) (kept, rejected []*relationship.RelationshipDefinition) {
	kept = make([]*relationship.RelationshipDefinition, 0, len(rels))
	for _, rel := range rels {
		if err := relationshipWritesProjection(rel); err != nil {
			rejected = append(rejected, rel)
			continue
		}
		kept = append(kept, rel)
	}
	return kept, rejected
}

// componentValueAtPath is the single read path for a component value. Matching
// (isValidBinding, matchingMutators) and patching (patchMutatorsAction,
// selectMutatorValue) both resolve paths through it, so a value visible to one
// is visible to the other. Previously matching read the pass cache
// (valueForComponentAtPath) while patching read the component directly
// (configurationForComponentAtPath); a projection added to one of them alone
// would have let a match succeed on a group the patch could not read.
//
// maps may be nil, which disables memoization but not the lookup itself.
//
// The projection is resolved before alias resolution and deliberately does not
// follow an alias: an alias component projects its own component.version, never
// its parent's, because the group it is used for is the group of the component
// the relationship names. An alias whose own version carries no group therefore
// projects nothing, even when its parent has one. That is a decision, not an
// oversight; changing it would make the same path mean two different groups
// depending on which component instance a relationship happened to bind to.
func componentValueAtPath(path []string, comp *component.ComponentDefinition, design *pattern.PatternFile, maps componentMapCache) interface{} {
	if len(path) == 0 || comp == nil {
		return nil
	}
	if isAPIGroupPath(path) {
		if group, ok := componentAPIGroup(comp); ok {
			return group
		}
		return nil
	}
	if path[0] == "configuration" {
		if parent, refPath := resolveComponentAlias(comp.ID.String(), design); parent != nil {
			return objectGetNested(objectGetNested(maps.get(parent), refPath, nil), popFirst(path), nil)
		}
		return objectGetNested(getComponentConfiguration(comp, design), popFirst(path), nil)
	}
	return objectGetNested(maps.get(comp), path, nil)
}
