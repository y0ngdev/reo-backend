package organizations

import (
	"slices"
	"testing"

	"encore.app/authz"
	"encore.app/utils"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
)

func newOrganization(t *testing.T, ownerID string) *CreateResponse {
	t.Helper()
	organization, err := Create(t.Context(), &CreateParam{Name: "Acme", OwnerID: ownerID})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return organization
}

func TestIdentifyKey(t *testing.T) {
	for _, organization := range []*CreateResponse{newOrganization(t, ""), newOrganization(t, "")} {
		key, err := IdentifyKey(t.Context(), &IdentifyKeyParam{APIKey: organization.APIKey})
		if err != nil || key.OrganizationID != organization.ID {
			t.Errorf("IdentifyKey = %+v, %v; want %q", key, err, organization.ID)
		}
	}
	if _, err := IdentifyKey(t.Context(), &IdentifyKeyParam{APIKey: "sk_unknown"}); errs.Code(err) != errs.NotFound {
		t.Errorf("unknown key error = %v, want not_found", err)
	}
}

func TestMemberships(t *testing.T) {
	owner, member := utils.NewID("user_"), utils.NewID("user_")
	first := newOrganization(t, owner)
	second := newOrganization(t, member)
	// Adding twice is harmless.
	for range 2 {
		if err := AddMember(t.Context(), first.ID, &AddMemberParam{UserID: member}); err != nil {
			t.Fatalf("AddMember: %v", err)
		}
	}

	for userID, want := range map[string][]Membership{
		owner: {{OrganizationID: first.ID, Name: "Acme", Role: RoleOwner}},
		member: {
			{OrganizationID: second.ID, Name: "Acme", Role: RoleOwner},
			{OrganizationID: first.ID, Name: "Acme", Role: RoleMember},
		},
	} {
		resp, err := ForUser(t.Context(), userID)
		if err != nil || !slices.Equal(resp.Memberships, want) {
			t.Errorf("ForUser = %+v, %v; want %+v", resp, err, want)
		}
	}

	err := AddMember(t.Context(), "org_missing", &AddMemberParam{UserID: member})
	if errs.Code(err) != errs.NotFound {
		t.Errorf("unknown organization error = %v, want not_found", err)
	}
}

func TestRotateAPIKey(t *testing.T) {
	organization := newOrganization(t, "")
	ctx := auth.WithContext(t.Context(), auth.UID(organization.ID), &authz.Data{Method: authz.Session})

	rotated, err := RotateAPIKey(ctx)
	if err != nil {
		t.Fatalf("RotateAPIKey: %v", err)
	}
	if _, err := IdentifyKey(t.Context(), &IdentifyKeyParam{APIKey: organization.APIKey}); errs.Code(err) != errs.NotFound {
		t.Errorf("old key error = %v, want not_found", err)
	}
	if _, err := IdentifyKey(t.Context(), &IdentifyKeyParam{APIKey: rotated.APIKey}); err != nil {
		t.Errorf("new key: %v", err)
	}
}

func TestRotateAPIKeyRequiresSession(t *testing.T) {
	ctx := auth.WithContext(t.Context(), auth.UID(newOrganization(t, "").ID), &authz.Data{Method: authz.APIKey})
	if _, err := RotateAPIKey(ctx); errs.Code(err) != errs.Unauthenticated {
		t.Errorf("RotateAPIKey error = %v, want unauthenticated", err)
	}
}
