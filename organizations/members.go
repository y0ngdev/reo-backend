package organizations

import (
	"context"

	"encore.app/organizations/db"
)

// What a member may be.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

type AddMemberParam struct {
	UserID string `json:"user_id"`
}

// AddMember adds a user to an organization. Adding a member again changes
// nothing.
//
//encore:api private method=POST path=/organizations/:organizationID/members
func AddMember(ctx context.Context, organizationID string, params *AddMemberParam) error {
	if _, err := Get(ctx, organizationID); err != nil {
		return err
	}
	return queries.AddMember(ctx, db.AddMemberParams{OrganizationID: organizationID, UserID: params.UserID, Role: RoleMember})
}

type Membership struct {
	OrganizationID string `json:"organization_id"`
	Name           string `json:"name"`
	Role           string `json:"role"`
}

type ForUserResponse struct {
	Memberships []Membership `json:"memberships"`
}

// ForUser lists the organizations a user belongs to, oldest membership first.
//
//encore:api private method=GET path=/users/:userID/organizations
func ForUser(ctx context.Context, userID string) (*ForUserResponse, error) {
	rows, err := queries.ListUserOrganizations(ctx, userID)
	if err != nil {
		return nil, err
	}
	resp := &ForUserResponse{}
	for _, row := range rows {
		resp.Memberships = append(resp.Memberships, Membership{OrganizationID: row.ID, Name: row.Name, Role: row.Role})
	}
	return resp, nil
}
