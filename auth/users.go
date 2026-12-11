package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"encore.app/auth/db"
	"encore.app/authz"
	"encore.app/organizations"
	"encore.app/utils"
	"encore.app/utils/apperr"
	"encore.dev/beta/auth"
)

const (
	minPasswordLength = 12
	// OWASP's recommended work factor for PBKDF2 with SHA-256.
	passwordIterations = 600_000
)

type CreateUserParam struct {
	Email    string `json:"email"`
	Password string `json:"password" encore:"sensitive"`
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// CreateUser adds a new user to an existing organization. It is private until
// there are invitations.
//
//encore:api private method=POST path=/organizations/:organizationID/users
func CreateUser(ctx context.Context, organizationID string, params *CreateUserParam) (*User, error) {
	user, err := newUser(params.Email, params.Password)
	if err != nil {
		return nil, err
	}

	tx, err := authDB.Stdlib().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // does nothing after Commit

	if err := insertUser(ctx, queries.WithTx(tx), user); err != nil {
		return nil, err
	}
	err = organizations.AddMember(ctx, organizationID, &organizations.AddMemberParam{UserID: user.ID})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &User{ID: user.ID, Email: user.Email}, nil
}

type MeResponse struct {
	User User `json:"user"`
	// Organization is the one this session acts for, and the user's role in it.
	Organization organizations.Membership `json:"organization"`
}

// Me describes the logged-in user.
//
//encore:api auth method=GET path=/dashboard/me tag:session
func Me(ctx context.Context) (*MeResponse, error) {
	data, err := authz.SessionData()
	if err != nil {
		return nil, err
	}
	uid, _ := auth.UserID()
	resp, err := organizations.ForUser(ctx, data.UserID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(resp.Memberships, func(m organizations.Membership) bool {
		return m.OrganizationID == string(uid)
	})
	if i < 0 {
		return nil, apperr.PermissionDenied("you no longer belong to this organization")
	}
	email, err := queries.GetUserEmail(ctx, data.UserID)
	if err != nil {
		return nil, err
	}
	return &MeResponse{
		User:         User{ID: data.UserID, Email: email},
		Organization: resp.Memberships[i],
	}, nil
}

// newUser checks the email and password and hashes the password.
func newUser(email, password string) (db.CreateUserParams, error) {
	email = normalizeEmail(email)
	if !strings.Contains(email, "@") || len(password) < minPasswordLength {
		return db.CreateUserParams{}, apperr.InvalidArgument("a valid email and a password of at least 12 characters are required")
	}

	salt := make([]byte, 16)
	rand.Read(salt) // never returns an error
	passwordHash, err := hashPassword(password, salt)
	if err != nil {
		return db.CreateUserParams{}, err
	}
	return db.CreateUserParams{
		ID:           utils.NewID("user_"),
		Email:        email,
		PasswordSalt: salt,
		PasswordHash: passwordHash,
	}, nil
}

func insertUser(ctx context.Context, q *db.Queries, user db.CreateUserParams) error {
	_, err := q.CreateUser(ctx, user)
	// The insert returns no row when the email is taken.
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.AlreadyExists("email is already registered")
	}
	return err
}

// checkPassword returns the ID of the user with this email and password.
func checkPassword(ctx context.Context, email, password string) (string, error) {
	user, err := queries.GetUserByEmail(ctx, normalizeEmail(email))
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	// Hash even for an unknown email, so timing does not reveal which exist.
	passwordHash, err := hashPassword(password, user.PasswordSalt)
	if err != nil {
		return "", err
	}
	if !found || subtle.ConstantTimeCompare(passwordHash, user.PasswordHash) != 1 {
		return "", apperr.Unauthenticated("wrong email or password")
	}
	return user.ID, nil
}

func hashPassword(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, passwordIterations, sha256.Size)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
