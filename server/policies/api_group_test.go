package policies

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/gofrs/uuid"
	"github.com/meshery/meshkit/logger"
	patching "github.com/meshery/meshkit/utils/patching"
	"github.com/meshery/schemas/models/v1beta1/component"
	modelv1beta1 "github.com/meshery/schemas/models/v1beta1/model"
	"github.com/meshery/schemas/models/v1beta1/pattern"
	"github.com/meshery/schemas/models/v1beta2/relationship"
)

const asoReferenceRelationshipFile = "../../models/azure-alerts-management/azureserviceoperator_customresourcedefinitions_v2.14.0.yaml/v1.0.0/relationships/edge-non-binding-alias-fpnda.json"

// apiGroupRef is the projection path a relationship names to read the group.
var apiGroupRef = []string{"component", "apiGroup"}

func testEngine(t *testing.T) *GoEngine {
	t.Helper()
	log, err := logger.New("test", logger.Options{Format: logger.SyslogLogFormat})
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	return NewGoEngine(log)
}

// asoComponents builds the two ASO components the shipped azure reference
// relationship connects: an azure-insights resource that supplies group, kind
// and name, and an azure-alerts-management resource that receives them under
// spec.scopesReferences.
func asoComponents(t *testing.T) (*component.ComponentDefinition, *component.ComponentDefinition) {
	t.Helper()
	src := &component.ComponentDefinition{
		ID:          uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000a1")),
		DisplayName: "prg-1",
		Component: component.Component{
			Kind:    "PrometheusRuleGroup",
			Version: "alertsmanagement.azure.com/v1api20230301",
		},
		ModelReference: modelv1beta1.ModelReference{Name: "azure-insights"},
		Configuration: map[string]interface{}{
			"metadata": map[string]interface{}{"name": "prg-1"},
			"spec":     map[string]interface{}{},
		},
	}
	dst := &component.ComponentDefinition{
		ID:          uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000a2")),
		DisplayName: "sd-1",
		Component: component.Component{
			Kind:    "SmartDetectorAlertRule",
			Version: "alertsmanagement.azure.com/v1api20230301",
		},
		ModelReference: modelv1beta1.ModelReference{Name: "azure-alerts-management"},
		Configuration: map[string]interface{}{
			"metadata": map[string]interface{}{"name": "sd-1"},
			"spec": map[string]interface{}{
				"scopesReferences": []interface{}{map[string]interface{}{}},
			},
		},
	}
	return src, dst
}

// shippedReferenceRefs reads the mutator and mutated refs out of the shipped
// azure reference relationship, so the fixture below cannot drift from it.
func shippedReferenceRefs(t *testing.T) ([][]string, [][]string) {
	t.Helper()
	raw, err := os.ReadFile(asoReferenceRelationshipFile)
	if err != nil {
		t.Fatalf("read shipped relationship fixture: %v", err)
	}
	var def relationship.RelationshipDefinition
	if err := json.Unmarshal(raw, &def); err != nil {
		t.Fatalf("unmarshal shipped relationship fixture: %v", err)
	}
	if def.Selectors == nil || len(*def.Selectors) == 0 {
		t.Fatal("shipped relationship fixture has no selectors")
	}
	ss := (*def.Selectors)[0]
	if len(ss.Allow.From) == 0 || len(ss.Allow.To) == 0 {
		t.Fatal("shipped relationship fixture has no from/to selectors")
	}
	fromPatch := ss.Allow.From[0].RelationshipDefinitionSelectorsPatch
	toPatch := ss.Allow.To[0].RelationshipDefinitionSelectorsPatch
	if fromPatch == nil || fromPatch.MutatedRef == nil || toPatch == nil || toPatch.MutatorRef == nil {
		t.Fatal("shipped relationship fixture does not carry both refs")
	}
	mutated := make([][]string, len(*fromPatch.MutatedRef))
	copy(mutated, *fromPatch.MutatedRef)
	// scopesReferences is an array, so the shipped refs need the element index
	// made explicit ("_") before the field name; without it the patch path is not
	// a valid array path and nothing is written.
	for i, ref := range mutated {
		if len(ref) == 4 && ref[2] == "scopesReferences" {
			mutated[i] = []string{ref[0], ref[1], ref[2], "_", ref[3]}
		}
	}
	return *toPatch.MutatorRef, mutated
}

// referenceRelationship binds the shipped azure reference relationship to the
// two components. useProjection switches the group and kind sources from the
// shipped configuration paths to the component envelope, which is the after
// state; false is the shipped behaviour.
func referenceRelationship(t *testing.T, src, dst *component.ComponentDefinition, useProjection bool) *relationship.RelationshipDefinition {
	t.Helper()
	mutatorRefs, mutatedRefs := shippedReferenceRefs(t)
	if useProjection {
		projected := make([][]string, len(mutatorRefs))
		copy(projected, mutatorRefs)
		for i, ref := range projected {
			if len(ref) != 2 || ref[0] != "configuration" {
				continue
			}
			switch ref[1] {
			case "group":
				projected[i] = apiGroupRef
			case "kind":
				projected[i] = []string{"component", "kind"}
			}
		}
		mutatorRefs = projected
	}

	srcID, dstID := src.ID, dst.ID
	srcKind, dstKind := src.Component.Kind, dst.Component.Kind
	status := relationship.RelationshipDefinitionStatus("approved")
	selectors := relationship.SelectorSet{
		relationship.SelectorSetItem{
			Allow: relationship.Selector{
				From: []relationship.SelectorItem{{
					ID:    &dstID,
					Kind:  &dstKind,
					Model: &modelv1beta1.ModelReference{Name: "azure-alerts-management"},
					RelationshipDefinitionSelectorsPatch: &relationship.RelationshipDefinitionSelectorsPatch{
						MutatedRef: &mutatedRefs,
					},
				}},
				To: []relationship.SelectorItem{{
					ID:    &srcID,
					Kind:  &srcKind,
					Model: &modelv1beta1.ModelReference{Name: "azure-insights"},
					RelationshipDefinitionSelectorsPatch: &relationship.RelationshipDefinitionSelectorsPatch{
						MutatorRef: &mutatorRefs,
					},
				}},
			},
		},
	}
	rel := &relationship.RelationshipDefinition{
		Kind:             relationship.Edge,
		RelationshipType: "non-binding",
		SubType:          "reference",
		Status:           &status,
		Model:            modelv1beta1.ModelReference{Name: "azure-alerts-management"},
		Selectors:        &selectors,
	}
	rel.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000b1"))
	return rel
}

func referenceValues(t *testing.T, comp *component.ComponentDefinition) map[string]interface{} {
	t.Helper()
	if comp.Configuration == nil {
		t.Fatal("component configuration is nil")
	}
	spec, ok := comp.Configuration["spec"].(map[string]interface{})
	if !ok {
		t.Fatalf("component spec is %T, want map", comp.Configuration["spec"])
	}
	refs, ok := spec["scopesReferences"].([]interface{})
	if !ok || len(refs) == 0 {
		t.Fatalf("component scopesReferences is %T, want one entry", spec["scopesReferences"])
	}
	entry, ok := refs[0].(map[string]interface{})
	if !ok {
		t.Fatalf("scopesReferences[0] is %T, want map", refs[0])
	}
	return entry
}

func evaluatedComponent(t *testing.T, design pattern.PatternFile, id uuid.UUID) *component.ComponentDefinition {
	t.Helper()
	for _, comp := range design.Components {
		if comp.ID == id {
			return comp
		}
	}
	t.Fatalf("component %s missing from evaluated design", id)
	return nil
}

// The reference relationship writes group, kind and name onto the target. The
// group has no source path in a component's configuration, so it is dropped
// unless the relationship reads the component.apiGroup projection
// (meshery/meshery#26177).
func TestReferenceRelationshipWritesGroupFromAPIGroupProjection(t *testing.T) {
	src, dst := asoComponents(t)
	rel := referenceRelationship(t, src, dst, true)
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-api-group",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{rel},
	}

	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}

	entry := referenceValues(t, evaluatedComponent(t, resp.Design, dst.ID))
	if entry["group"] != "alertsmanagement.azure.com" {
		t.Errorf("scopesReferences[0].group = %v, want alertsmanagement.azure.com (projection from component.version)", entry["group"])
	}
	if entry["kind"] != "PrometheusRuleGroup" {
		t.Errorf("scopesReferences[0].kind = %v, want PrometheusRuleGroup", entry["kind"])
	}
	if entry["name"] != "prg-1" {
		t.Errorf("scopesReferences[0].name = %v, want prg-1", entry["name"])
	}
}

// A patched design saved and reloaded must evaluate to itself: the derived group
// is stable across a real serialization boundary, not only across two in-memory
// passes (meshery/meshery#26177).
func TestAPIGroupProjectionConvergesAcrossSaveAndReload(t *testing.T) {
	src, dst := asoComponents(t)
	rel := referenceRelationship(t, src, dst, true)
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-api-group-converge",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{rel},
	}
	engine := testEngine(t)

	first, err := engine.EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
	if err != nil {
		t.Fatalf("first EvaluateDesign failed: %v", err)
	}
	raw, err := json.Marshal(first.Design)
	if err != nil {
		t.Fatalf("marshal evaluated design: %v", err)
	}
	var reloaded pattern.PatternFile
	if err := json.Unmarshal(raw, &reloaded); err != nil {
		t.Fatalf("unmarshal evaluated design: %v", err)
	}

	second, err := engine.EvaluateDesign(context.Background(), reloaded, []*relationship.RelationshipDefinition{rel})
	if err != nil {
		t.Fatalf("second EvaluateDesign failed: %v", err)
	}

	entry := referenceValues(t, evaluatedComponent(t, second.Design, dst.ID))
	if entry["group"] != "alertsmanagement.azure.com" {
		t.Errorf("group after reload = %v, want it stable at alertsmanagement.azure.com", entry["group"])
	}
	for _, action := range second.Actions {
		if action.Op != UpdateComponentConfigurationOp {
			continue
		}
		if id, _ := action.Value["id"].(string); id == dst.ID.String() {
			t.Errorf("reloaded design re-emitted a configuration patch on the target: %+v", action)
		}
	}
}

// The projection is opt-in. The shipped configuration.group ref keeps resolving
// to nothing, and because writes stay per-field, the fields that do have sources
// are still written (meshery/meshery#26177).
func TestConfigurationGroupHasNoFallbackToProjection(t *testing.T) {
	src, dst := asoComponents(t)
	rel := referenceRelationship(t, src, dst, false)
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-no-fallback",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{rel},
	}

	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}

	entry := referenceValues(t, evaluatedComponent(t, resp.Design, dst.ID))
	if _, written := entry["group"]; written {
		t.Errorf("scopesReferences[0].group = %v, want nothing: configuration.group has no source path and the projection is not a fallback", entry["group"])
	}
	if entry["name"] != "prg-1" {
		t.Errorf("scopesReferences[0].name = %v, want prg-1: writes stay per-field", entry["name"])
	}
}

// Matching reaches the projection through a real selector match, including
// wildcard expansion, rather than by calling the read getters directly: a
// binding selector compares component.apiGroup against an array element path on
// the other component (meshery/meshery#26177).
func TestAPIGroupProjectionMatchesThroughBindingSelector(t *testing.T) {
	src, dst := asoComponents(t)
	dst.Configuration["spec"] = map[string]interface{}{
		"scopesReferences": []interface{}{
			map[string]interface{}{"group": "alertsmanagement.azure.com"},
		},
	}

	srcID, dstID := src.ID, dst.ID
	mutatorRef := [][]string{apiGroupRef}
	mutatedRef := [][]string{{"configuration", "spec", "scopesReferences", "_", "group"}}
	srcKind, dstKind := src.Component.Kind, dst.Component.Kind
	match := &relationship.MatchSelector{
		From: &[]relationship.MatchSelectorItem{{ID: &srcID, Kind: srcKind, MutatorRef: &mutatorRef}},
		To:   &[]relationship.MatchSelectorItem{{ID: &dstID, Kind: dstKind, MutatedRef: &mutatedRef}},
	}
	sel := relationship.SelectorItem{Kind: &srcKind, Match: match}
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-binding-match",
		Components:    []*component.ComponentDefinition{src, dst},
	}

	if !isValidBinding(src, dst, sel, &design, componentMapCache{}) {
		t.Error("binding selector did not match the projected group against the array element path")
	}

	dst.Configuration["spec"] = map[string]interface{}{
		"scopesReferences": []interface{}{
			map[string]interface{}{"group": "compute.azure.com"},
		},
	}
	if isValidBinding(src, dst, sel, &design, componentMapCache{}) {
		t.Error("binding selector matched a different group")
	}
}

// The projection is read-only. A relationship that names it as a mutation target
// is rejected before evaluation, so nothing is written and the raw component
// envelope is untouched (meshery/meshery#26177).
func TestRelationshipWritingProjectionIsRejected(t *testing.T) {
	src, dst := asoComponents(t)
	rel := referenceRelationship(t, src, dst, true)

	// Move the projection from the mutator side to the mutated side: the
	// relationship now tries to write component.apiGroup onto the target.
	ss := (*rel.Selectors)[0]
	mutatorRefs := [][]string{{"configuration", "metadata", "name"}}
	projectedWrite := [][]string{apiGroupRef}
	ss.Allow.From[0].RelationshipDefinitionSelectorsPatch.MutatedRef = &projectedWrite
	ss.Allow.To[0].RelationshipDefinitionSelectorsPatch.MutatorRef = &mutatorRefs
	(*rel.Selectors)[0] = ss

	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-read-only",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{rel},
	}
	before, err := json.Marshal(design)
	if err != nil {
		t.Fatalf("marshal design: %v", err)
	}

	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}
	if len(resp.Actions) != 0 {
		t.Errorf("rejected relationship still produced %d actions: %+v", len(resp.Actions), resp.Actions)
	}
	after, err := json.Marshal(resp.Design)
	if err != nil {
		t.Fatalf("marshal evaluated design: %v", err)
	}
	if string(before) != string(after) {
		t.Errorf("rejected relationship changed the design:\nbefore %s\nafter  %s", before, after)
	}
}

// A saved relationship that writes the projection and also a normal field must
// apply neither: rejecting it for the projection cannot leave its sibling write
// in place (meshery/meshery#26177).
func TestSavedRelationshipWritingProjectionAppliesNothing(t *testing.T) {
	src, dst := asoComponents(t)
	rel := referenceRelationship(t, src, dst, true)

	// Two mutation targets: the projection, and a writable field beside it.
	ss := (*rel.Selectors)[0]
	mutatorRefs := [][]string{{"configuration", "metadata", "name"}, {"configuration", "metadata", "name"}}
	mutatedRefs := [][]string{apiGroupRef, {"configuration", "spec", "sibling"}}
	ss.Allow.From[0].RelationshipDefinitionSelectorsPatch.MutatedRef = &mutatedRefs
	ss.Allow.To[0].RelationshipDefinitionSelectorsPatch.MutatorRef = &mutatorRefs
	(*rel.Selectors)[0] = ss

	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-saved-write",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{rel},
	}

	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}
	if len(resp.Actions) != 0 {
		t.Errorf("rejected relationship produced %d actions: %+v", len(resp.Actions), resp.Actions)
	}
	spec, _ := evaluatedComponent(t, resp.Design, dst.ID).Configuration["spec"].(map[string]interface{})
	if _, written := spec["sibling"]; written {
		t.Errorf("rejected relationship still wrote the sibling field: %v", spec["sibling"])
	}
	if len(resp.Design.Relationships) != 1 {
		t.Errorf("rejected relationship was dropped from the design: %d relationships", len(resp.Design.Relationships))
	}
}

// Evaluation must not reorder a design's saved relationships: a rejected one
// keeps its original position relative to the ones that were evaluated
// (meshery/meshery#26177).
func TestRejectedRelationshipKeepsItsPosition(t *testing.T) {
	src, dst := asoComponents(t)

	rejectedRel := referenceRelationship(t, src, dst, true)
	ss := (*rejectedRel.Selectors)[0]
	mutatorRefs := [][]string{{"configuration", "metadata", "name"}}
	projectedWrite := [][]string{apiGroupRef}
	ss.Allow.From[0].RelationshipDefinitionSelectorsPatch.MutatedRef = &projectedWrite
	ss.Allow.To[0].RelationshipDefinitionSelectorsPatch.MutatorRef = &mutatorRefs
	(*rejectedRel.Selectors)[0] = ss
	rejectedRel.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000c1"))

	keptRel := referenceRelationship(t, src, dst, true)
	keptRel.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000c2"))

	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-order",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{rejectedRel, keptRel},
	}

	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rejectedRel, keptRel})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}
	if len(resp.Design.Relationships) != 2 {
		t.Fatalf("got %d relationships, want 2", len(resp.Design.Relationships))
	}
	if resp.Design.Relationships[0].ID != rejectedRel.ID || resp.Design.Relationships[1].ID != keptRel.ID {
		t.Errorf("relationship order changed: got [%s %s], want [%s %s]",
			resp.Design.Relationships[0].ID, resp.Design.Relationships[1].ID, rejectedRel.ID, keptRel.ID)
	}
}

// Two rejected relationships that share an ID are both saved entries: neither
// may be dropped while the others keep their positions (meshery/meshery#26177).
func TestRejectedRelationshipsWithDuplicateIDsAreBothKept(t *testing.T) {
	src, dst := asoComponents(t)

	makeRejected := func() *relationship.RelationshipDefinition {
		rel := referenceRelationship(t, src, dst, true)
		ss := (*rel.Selectors)[0]
		mutatorRefs := [][]string{{"configuration", "metadata", "name"}}
		projectedWrite := [][]string{apiGroupRef}
		ss.Allow.From[0].RelationshipDefinitionSelectorsPatch.MutatedRef = &projectedWrite
		ss.Allow.To[0].RelationshipDefinitionSelectorsPatch.MutatorRef = &mutatorRefs
		(*rel.Selectors)[0] = ss
		rel.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000d1"))
		return rel
	}
	first, second := makeRejected(), makeRejected()
	// Distinct names so a double-restore of the first entry cannot pass on IDs
	// alone.
	first.Version, second.Version = "rejected-first", "rejected-second"
	keptRel := referenceRelationship(t, src, dst, true)
	keptRel.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000d2"))

	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-duplicate-ids",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{first, keptRel, second},
	}

	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{first, keptRel, second})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}
	if len(resp.Design.Relationships) != 3 {
		t.Fatalf("got %d relationships, want 3 (no saved entry may be dropped)", len(resp.Design.Relationships))
	}
	want := []struct {
		id   uuid.UUID
		name string
	}{{first.ID, "rejected-first"}, {keptRel.ID, keptRel.Version}, {second.ID, "rejected-second"}}
	for i, w := range want {
		got := resp.Design.Relationships[i]
		if got.ID != w.id {
			t.Errorf("position %d is %s, want %s", i, got.ID, w.id)
		}
		if got.Version != w.name {
			t.Errorf("position %d is %q, want %q", i, got.Version, w.name)
		}
	}
}

// A relationship that names the projection as a destination must still be
// deletable and still be cleaned up when an endpoint is missing. It is kept in
// the design for exactly that reason: only its patches are skipped
// (meshery/meshery#26177).
func TestRelationshipWritingProjectionCanStillBeDeleted(t *testing.T) {
	t.Run("status deleted", func(t *testing.T) {
		src, dst := asoComponents(t)
		rel := rejectedProjectionRelationship(t, src, dst)
		deleted := relationship.RelationshipDefinitionStatus(StatusDeleted)
		rel.Status = &deleted

		design := pattern.PatternFile{
			SchemaVersion: "designs.meshery.io/v1beta1",
			Name:          "aso-delete-by-status",
			Components:    []*component.ComponentDefinition{src, dst},
			Relationships: []*relationship.RelationshipDefinition{rel},
		}
		resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
		if err != nil {
			t.Fatalf("EvaluateDesign failed: %v", err)
		}
		if len(resp.Design.Relationships) != 0 {
			t.Errorf("relationship that writes the projection was not deleted: %d remain", len(resp.Design.Relationships))
		}
		found := false
		for _, action := range resp.Actions {
			if action.Op == DeleteRelationshipOp {
				found = true
			}
		}
		if !found {
			t.Errorf("no delete_relationship action was emitted for a deleted relationship that writes the projection")
		}
	})

	t.Run("missing endpoint", func(t *testing.T) {
		src, dst := asoComponents(t)
		rel := rejectedProjectionRelationship(t, src, dst)
		missing := uuid.Must(uuid.FromString("00000000-0000-0000-0000-00000000dead"))
		ss := (*rel.Selectors)[0]
		ss.Allow.To[0].ID = &missing
		(*rel.Selectors)[0] = ss

		design := pattern.PatternFile{
			SchemaVersion: "designs.meshery.io/v1beta1",
			Name:          "aso-missing-endpoint",
			Components:    []*component.ComponentDefinition{src, dst},
			Relationships: []*relationship.RelationshipDefinition{rel},
		}
		resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
		if err != nil {
			t.Fatalf("EvaluateDesign failed: %v", err)
		}
		if len(resp.Design.Relationships) != 0 {
			t.Errorf("relationship with a missing endpoint was not cleaned up: %d remain", len(resp.Design.Relationships))
		}
	})
}

// rejectedProjectionRelationship is a reference relationship that patches the
// read-only projection onto the target.
func rejectedProjectionRelationship(t *testing.T, src, dst *component.ComponentDefinition) *relationship.RelationshipDefinition {
	t.Helper()
	rel := referenceRelationship(t, src, dst, true)
	ss := (*rel.Selectors)[0]
	mutatorRefs := [][]string{{"configuration", "metadata", "name"}}
	projectedWrite := [][]string{apiGroupRef}
	ss.Allow.From[0].RelationshipDefinitionSelectorsPatch.MutatedRef = &projectedWrite
	ss.Allow.To[0].RelationshipDefinitionSelectorsPatch.MutatorRef = &mutatorRefs
	(*rel.Selectors)[0] = ss
	rel.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000e1"))
	return rel
}

// A component whose version projects nothing must not satisfy a binding that
// names the projection, even though every other path keeps the existing nil
// semantics (meshery/meshery#26177).
func TestAPIGroupProjectionNilDoesNotSatisfyBinding(t *testing.T) {
	src, dst := asoComponents(t)
	src.Component.Version = "" // projects nothing
	dst.Configuration["spec"] = map[string]interface{}{
		"scopesReferences": []interface{}{
			map[string]interface{}{"group": "alertsmanagement.azure.com"},
		},
	}

	srcID, dstID := src.ID, dst.ID
	mutatorRef := [][]string{apiGroupRef}
	mutatedRef := [][]string{{"configuration", "spec", "scopesReferences", "_", "group"}}
	srcKind, dstKind := src.Component.Kind, dst.Component.Kind
	match := &relationship.MatchSelector{
		From: &[]relationship.MatchSelectorItem{{ID: &srcID, Kind: srcKind, MutatorRef: &mutatorRef}},
		To:   &[]relationship.MatchSelectorItem{{ID: &dstID, Kind: dstKind, MutatedRef: &mutatedRef}},
	}
	sel := relationship.SelectorItem{Kind: &srcKind, Match: match}
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-nil-projection",
		Components:    []*component.ComponentDefinition{src, dst},
	}

	if isValidBinding(src, dst, sel, &design, componentMapCache{}) {
		t.Error("a component whose version projects no group satisfied a binding that names component.apiGroup")
	}
}

// A binding with no outer patch writes through its match selectors, and that
// route must be caught too: a relationship that names the projection there is
// skipped entirely, so its other writes do not land either
// (meshery/meshery#26177).
func TestBindingMatchWritingProjectionIsRejected(t *testing.T) {
	src, dst := asoComponents(t)
	srcID, dstID := src.ID, dst.ID
	srcKind, dstKind := src.Component.Kind, dst.Component.Kind
	nameRef := [][]string{{"configuration", "metadata", "name"}}
	siblingRef := [][]string{{"configuration", "spec", "sibling"}}
	projectedWrite := [][]string{apiGroupRef}
	status := relationship.RelationshipDefinitionStatus("approved")

	match := &relationship.MatchSelector{
		From: &[]relationship.MatchSelectorItem{{ID: &srcID, Kind: srcKind, MutatorRef: &nameRef}},
		To: &[]relationship.MatchSelectorItem{
			{ID: &dstID, Kind: dstKind, MutatedRef: &siblingRef},
			{ID: &dstID, Kind: dstKind, MutatedRef: &projectedWrite},
		},
	}
	selectors := relationship.SelectorSet{
		relationship.SelectorSetItem{
			Allow: relationship.Selector{
				From: []relationship.SelectorItem{{ID: &srcID, Kind: &srcKind, Match: match}},
				To:   []relationship.SelectorItem{{ID: &dstID, Kind: &dstKind, Match: match}},
			},
		},
	}
	rel := &relationship.RelationshipDefinition{
		Kind:             relationship.Edge,
		RelationshipType: "binding",
		SubType:          "permission",
		Status:           &status,
		Model:            modelv1beta1.ModelReference{Name: "azure-alerts-management"},
		Selectors:        &selectors,
	}
	rel.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000f1"))

	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-binding-match-write",
		Components:    []*component.ComponentDefinition{src, dst},
		Relationships: []*relationship.RelationshipDefinition{rel},
	}
	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{rel})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}
	spec, _ := evaluatedComponent(t, resp.Design, dst.ID).Configuration["spec"].(map[string]interface{})
	if value, written := spec["sibling"]; written {
		t.Errorf("relationship that writes the projection through a match selector still wrote its sibling field: %v", value)
	}
	for _, action := range resp.Actions {
		if path, ok := action.Value["path"].([]string); ok && isAPIGroupPath(path) {
			t.Errorf("response carried an operation at the projection: %+v", action)
		}
	}
}

// A rejected removal must not survive the common action filter and reach the
// response (meshery/meshery#26177).
func TestRejectedRemovalIsDroppedByActionFilter(t *testing.T) {
	src, _ := asoComponents(t)
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-remove-filter",
		Components:    []*component.ComponentDefinition{src},
	}
	actions := []PolicyAction{
		{Op: RemoveComponentConfigurationOp, ID: src.ID.String(), UpdatePath: apiGroupRef},
	}
	kept, errs := dropUnholdableEnvelopeUpdates(&design, actions)
	if len(kept) != 0 {
		t.Errorf("rejected removal survived the filter: %+v", kept)
	}
	if len(errs) == 0 {
		t.Error("dropping the removal reported no error")
	}
}

// One rejected envelope operation must not take a legitimate operation on the
// same component down with it (meshery/meshery#26177).
func TestGoodUpdateSurvivesRejectedRemoval(t *testing.T) {
	src, _ := asoComponents(t)
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-batch",
		Components:    []*component.ComponentDefinition{src},
	}
	actions := []PolicyAction{
		{Op: UpdateComponentOp, ID: src.ID.String(), UpdatePath: []string{"component", "kind"}, UpdateValue: "RenamedKind"},
		{Op: RemoveComponentConfigurationOp, ID: src.ID.String(), UpdatePath: apiGroupRef},
	}
	result, errs := applyActionsToDesign(&design, actions)
	if len(errs) == 0 {
		t.Log("no error reported for the rejected removal")
	}
	got := evaluatedComponent(t, *result, src.ID)
	if got.Component.Kind != "RenamedKind" {
		t.Errorf("legitimate update was lost because a removal was rejected: kind = %q", got.Component.Kind)
	}
}

// A registered relationship definition that writes the projection must be
// refused before identification runs, not only when it is already saved in the
// design: identification is how such a relationship would enter a design in the
// first place (meshery/meshery#26177).
func TestRegisteredDefinitionWritingProjectionIsNotIdentified(t *testing.T) {
	src, dst := asoComponents(t)
	// The mutator value equals the target's projected group, so identification
	// would succeed if the definition were allowed through.
	src.Configuration["metadata"] = map[string]interface{}{"name": "alertsmanagement.azure.com"}
	forbidden := rejectedProjectionRelationship(t, src, dst)

	// Positive control: a valid definition over the same components that must
	// still be identified, so the test proves the refusal is selective rather
	// than proving identification does nothing.
	valid := referenceRelationship(t, src, dst, false)
	nameRef := [][]string{{"configuration", "metadata", "name"}}
	validMutated := [][]string{{"configuration", "metadata", "name"}}
	ss := (*valid.Selectors)[0]
	ss.Allow.From[0].RelationshipDefinitionSelectorsPatch.MutatedRef = &validMutated
	ss.Allow.To[0].RelationshipDefinitionSelectorsPatch.MutatorRef = &nameRef
	(*valid.Selectors)[0] = ss
	valid.ID = uuid.Must(uuid.FromString("00000000-0000-0000-0000-0000000000f2"))
	dst.Configuration["metadata"] = map[string]interface{}{"name": "alertsmanagement.azure.com"}

	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-registered-definition",
		Components:    []*component.ComponentDefinition{src, dst},
	}
	resp, err := testEngine(t).EvaluateDesign(context.Background(), design, []*relationship.RelationshipDefinition{forbidden, valid})
	if err != nil {
		t.Fatalf("EvaluateDesign failed: %v", err)
	}
	if len(resp.Design.Relationships) != 1 {
		t.Fatalf("got %d relationships, want exactly 1: the forbidden definition refused and the valid one identified", len(resp.Design.Relationships))
	}
	// Identification assigns the new relationship its own ID, so the identified
	// one is told apart by its refs: it must carry the name path and never the
	// projection.
	identified := resp.Design.Relationships[0]
	sawName, sawProjection := false, false
	for _, sel := range *identified.Selectors {
		sides := append(append([]relationship.SelectorItem{}, sel.Allow.From...), sel.Allow.To...)
		for _, item := range sides {
			if item.RelationshipDefinitionSelectorsPatch == nil || item.RelationshipDefinitionSelectorsPatch.MutatedRef == nil {
				continue
			}
			for _, ref := range *item.RelationshipDefinitionSelectorsPatch.MutatedRef {
				if isAPIGroupPath(ref) {
					sawProjection = true
				}
				if len(ref) == 3 && ref[0] == "configuration" && ref[1] == "metadata" && ref[2] == "name" {
					sawName = true
				}
			}
		}
	}
	if sawProjection {
		t.Error("the identified relationship carries the projection: the forbidden definition was identified")
	}
	if !sawName {
		t.Error("the identified relationship does not carry the valid definition's name path: the positive control was not identified")
	}
}

// The envelope-level guard stops a direct write at the projected path even when
// it bypasses the action boundary, which is what checkEnvelopeHolds alone cannot
// do because the trial patch reads back through the same projection.
func TestEnvelopeGuardRejectsProjectionWrite(t *testing.T) {
	src, _ := asoComponents(t)
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-guard",
		Components:    []*component.ComponentDefinition{src},
	}
	action := PolicyAction{
		Op:          UpdateComponentOp,
		ID:          src.ID.String(),
		UpdatePath:  apiGroupRef,
		UpdateValue: "alertsmanagement.azure.com",
	}
	if err := checkEnvelopeHolds(&design, action); err == nil {
		t.Error("checkEnvelopeHolds accepted a write at the read-only projection")
	}
	trial := *src
	if err := patchComponentEnvelope(&trial, []patching.Patch{{Path: apiGroupRef, Value: "x"}}, nil); err == nil {
		t.Error("patchComponentEnvelope accepted a patch at the read-only projection")
	}
	if trial.Component.Version != src.Component.Version || trial.Component.Kind != src.Component.Kind {
		t.Error("rejected envelope patch still modified the component")
	}
}

// The projection must be visible on both read paths. A version without a slash
// projects nothing, "v1" included: a bare spelling is not proof that a component
// is a Kubernetes core resource.
func TestAPIGroupProjectionIsOnBothReadPaths(t *testing.T) {
	src, _ := asoComponents(t)
	design := pattern.PatternFile{
		SchemaVersion: "designs.meshery.io/v1beta1",
		Name:          "aso-read-paths",
		Components:    []*component.ComponentDefinition{src},
	}

	patching := configurationForComponentAtPath(apiGroupRef, src, &design)
	matching := valueForComponentAtPath(apiGroupRef, src, &design, componentMapCache{})
	if patching != "alertsmanagement.azure.com" {
		t.Errorf("patching read path returned %v, want alertsmanagement.azure.com", patching)
	}
	if matching != patching {
		t.Errorf("matching read path returned %v but patching returned %v", matching, patching)
	}

	cases := []struct {
		version string
		want    interface{}
		why     string
	}{
		{version: "v1", want: nil, why: "a bare v1 is not proof of Kubernetes core, so nothing is projected"},
		{version: "", want: nil, why: "no version proves nothing"},
		{version: "1.0", want: nil, why: "a model version without a slash is not a core resource"},
		{version: "apps/", want: nil, why: "malformed version"},
		{version: "/v1", want: nil, why: "malformed version"},
		{version: "apps/v1/extra", want: nil, why: "malformed version"},
		{version: "apps/ ", want: nil, why: "malformed version: whitespace is never part of a group or version"},
		{version: " apps/v1", want: nil, why: "malformed version: whitespace is never part of a group or version"},
		{version: "apps/\v", want: nil, why: "malformed version: vertical tab is whitespace"},
		{version: "apps/\u00a0", want: nil, why: "malformed version: a non-breaking space is whitespace"},
		{version: "apps/v1", want: "apps", why: "group/version"},
		{version: "apps!/v1", want: nil, why: "the group segment is not a valid Kubernetes API group"},
		{version: "Apps/v1", want: nil, why: "API groups are lowercase DNS subdomains"},
		{version: "1.0.0/beta", want: nil, why: "version-first shape: 1.0.0 is a version, not a group"},
		{version: "v1/beta", want: nil, why: "version-first shape: v1 is a version, not a group"},
		{version: "batch.azure.com/v1api20210101", want: "batch.azure.com", why: "the shipped ASO shape"},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("version=%q", tc.version), func(t *testing.T) {
			comp := &component.ComponentDefinition{Component: component.Component{Kind: "K", Version: tc.version}}
			got := configurationForComponentAtPath(apiGroupRef, comp, &design)
			if got != tc.want {
				t.Errorf("projected %v, want %v (%s)", got, tc.want, tc.why)
			}
		})
	}
	if got := configurationForComponentAtPath([]string{"configuration", "apiGroup"}, src, &design); got != nil {
		t.Errorf("configuration.apiGroup returned %v, want nil: only the exact path resolves", got)
	}
}
