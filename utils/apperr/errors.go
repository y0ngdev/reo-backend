// Package apperr builds the errors that endpoints return to callers. Encore maps
// each code to an HTTP status.
package apperr

import "encore.dev/beta/errs"

// InvalidArgument is a 400: the request is wrong.
func InvalidArgument(message string) error { return newError(errs.InvalidArgument, message) }

// FailedPrecondition is a 400: the resource is not in a state that allows this.
func FailedPrecondition(message string) error { return newError(errs.FailedPrecondition, message) }

// Unauthenticated is a 401: the credentials are missing or wrong.
func Unauthenticated(message string) error { return newError(errs.Unauthenticated, message) }

// PermissionDenied is a 403: the caller is known but not allowed.
func PermissionDenied(message string) error { return newError(errs.PermissionDenied, message) }

// NotFound is a 404.
func NotFound(message string) error { return newError(errs.NotFound, message) }

// AlreadyExists is a 409: something with the same identity is already there.
func AlreadyExists(message string) error { return newError(errs.AlreadyExists, message) }

// Aborted is a 409: a concurrent change got in the way, so the caller may retry.
func Aborted(message string) error { return newError(errs.Aborted, message) }

func newError(code errs.ErrCode, message string) error {
	return &errs.Error{Code: code, Message: message}
}
