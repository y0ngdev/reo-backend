package merchants

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"strings"

	"encore.app/merchants/db"
	"encore.app/utils"
	"encore.app/utils/apperr"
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
	ID         string `json:"id"`
	MerchantID string `json:"merchant_id"`
	Email      string `json:"email"`
}

// CreateUser adds a dashboard login to an existing merchant. It is private:
// the public SignUp only creates new merchants.
//
//encore:api private method=POST path=/merchants/:merchantID/users
func CreateUser(ctx context.Context, merchantID string, params *CreateUserParam) (*User, error) {
	user, err := newUser(params.Email, params.Password)
	if err != nil {
		return nil, err
	}
	if _, err := queries.GetMerchant(ctx, merchantID); errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("merchant not found")
	} else if err != nil {
		return nil, err
	}

	user.MerchantID = merchantID
	if err := insertUser(ctx, queries, user); err != nil {
		return nil, err
	}
	return &User{ID: user.ID, MerchantID: merchantID, Email: user.Email}, nil
}

// newUser checks the email and password and hashes the password. The caller
// sets MerchantID.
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
