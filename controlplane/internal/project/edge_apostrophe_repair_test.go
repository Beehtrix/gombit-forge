package project_test

import (
	"context"
	"testing"

	"github.com/gombit-dev/gombit-forge/controlplane/internal/dbtest"
	"github.com/gombit-dev/gombit-forge/controlplane/internal/project"
	"github.com/gombit-dev/gombit-forge/internal/spec"
)

// TestUpdateFieldRepairsStoredEdgeApostropheDefault covers a head saved before
// edge-apostrophe defaults were rejected: an edit that changes the default to a
// clean value must commit, and an edit that keeps the edge apostrophe must be
// rejected as an invalid spec.
func TestUpdateFieldRepairsStoredEdgeApostropheDefault(t *testing.T) {
	db := dbtest.DB(t)
	seedFKDeps(t, db)
	svc := project.NewService(db)
	ctx := context.Background()
	p, err := svc.CreateProject(ctx, 1, "Acme", "acme", 7)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if _, err := svc.AddResource(ctx, p.ID, "Order", "Orders", 7); err != nil {
		t.Fatalf("add resource: %v", err)
	}
	resID := headSpec(t, svc, p.ID).Resources[0].ID
	clean := "students"
	if _, err := svc.AddField(ctx, p.ID, resID, project.FieldInput{Label: "Status", Type: spec.TypeString, Default: &clean}, 7); err != nil {
		t.Fatalf("add field: %v", err)
	}
	fieldID := headSpec(t, svc, p.ID).Resources[0].Fields[0].ID

	// Append a head as an older release could have saved it, bypassing the
	// validation the service now applies.
	head, ok, err := svc.Head(ctx, p.ID)
	if err != nil || !ok {
		t.Fatalf("head: ok=%v err=%v", ok, err)
	}
	stored := headSpec(t, svc, p.ID)
	bad := "students'"
	stored.Resources[0].Fields[0].Default = &bad
	raw, err := spec.Marshal(stored)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	hash, err := spec.Hash(stored)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	legacy := project.Revision{
		ProjectID: p.ID, SpecVersion: stored.SpecVersion, SpecJSON: string(raw),
		SpecHash: hash, ParentRevisionID: &head.ID, CreatedBy: 7,
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatalf("insert legacy head: %v", err)
	}
	if err := db.Model(&project.Project{}).Where("id = ?", p.ID).Update("head_revision_id", legacy.ID).Error; err != nil {
		t.Fatalf("move head: %v", err)
	}
	if !spec.Validate(headSpec(t, svc, p.ID)).Has(spec.CodeInvalidDefault) {
		t.Fatal("stored head should fail on invalid_default")
	}

	res, err := svc.UpdateField(ctx, p.ID, resID, fieldID, project.FieldInput{Label: "Status", Type: spec.TypeString, Default: &bad}, 7)
	if err != nil {
		t.Fatalf("keep apostrophe: %v", err)
	}
	if res.Outcome != project.OutcomeInvalidSpec {
		t.Errorf("an edit that keeps the edge apostrophe must be rejected; got %s", res.Outcome)
	}

	res, err = svc.UpdateField(ctx, p.ID, resID, fieldID, project.FieldInput{Label: "Status", Type: spec.TypeString, Default: &clean}, 7)
	if err != nil {
		t.Fatalf("fix apostrophe: %v", err)
	}
	if res.Outcome != project.OutcomeCommitted || res.Class != "neutral" {
		t.Fatalf("fixing the default outcome=%s class=%s, want committed/neutral", res.Outcome, res.Class)
	}
	if got := headSpec(t, svc, p.ID).Resources[0].Fields[0].Default; got == nil || *got != clean {
		t.Errorf("default after repair = %v, want %q", got, clean)
	}
}
