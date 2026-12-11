// Package organizations holds organizations, their members and their API keys.
package organizations

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"encore.app/organizations/db"
	"encore.app/utils"
	"encore.app/utils/apperr"
	"encore.dev/storage/sqldb"
)

const apiKeyPrefix = "sk_"

var organizationsDB = sqldb.NewDatabase("organizations", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})
var queries = db.New(organizationsDB.Stdlib())

type CreateParam struct {
	Name string `json:"name"`
	// OwnerID is the user who owns the organization. Without one, it can only be
	// used through its API key until a member is added.
	OwnerID string `json:"owner_id,omitempty"`
}

type CreateResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	// APIKey is returned only here: just its hash is stored.
	APIKey string `json:"api_key" encore:"sensitive"`
}

// Create registers an organization and issues its API key. It is private: the
// public way to create one is auth.SignUp.
//
//encore:api private method=POST path=/organizations
func Create(ctx context.Context, params *CreateParam) (*CreateResponse, error) {
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, apperr.InvalidArgument("name is required")
	}

	tx, err := organizationsDB.Stdlib().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // does nothing after Commit
	txQueries := queries.WithTx(tx)

	apiKey := newAPIKey()
	row, err := txQueries.CreateOrganization(ctx, db.CreateOrganizationParams{
		ID:         utils.NewID("org_"),
		Name:       name,
		ApiKeyHash: utils.HashSecret(apiKey),
	})
	if err != nil {
		return nil, err
	}
	if params.OwnerID != "" {
		err := txQueries.AddMember(ctx, db.AddMemberParams{OrganizationID: row.ID, UserID: params.OwnerID, Role: RoleOwner})
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &CreateResponse{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt, APIKey: apiKey}, nil
}

type Organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Get returns an organization.
//
//encore:api private method=GET path=/organizations/:organizationID
func Get(ctx context.Context, organizationID string) (*Organization, error) {
	row, err := queries.GetOrganization(ctx, organizationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("organization not found")
	}
	if err != nil {
		return nil, err
	}
	return &Organization{ID: row.ID, Name: row.Name}, nil
}

type IdentifyKeyParam struct {
	APIKey string `json:"api_key" encore:"sensitive"`
}

type IdentifyKeyResponse struct {
	OrganizationID string `json:"organization_id"`
}

// IdentifyKey returns the organization that an API key belongs to.
//
//encore:api private method=POST path=/api_keys/identify
func IdentifyKey(ctx context.Context, params *IdentifyKeyParam) (*IdentifyKeyResponse, error) {
	organizationID, err := queries.GetOrganizationIDByKeyHash(ctx, utils.HashSecret(params.APIKey))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("unknown API key")
	}
	if err != nil {
		return nil, err
	}
	return &IdentifyKeyResponse{OrganizationID: organizationID}, nil
}

func newAPIKey() string {
	return apiKeyPrefix + rand.Text()
}
