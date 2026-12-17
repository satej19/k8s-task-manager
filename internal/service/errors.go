package service

import "errors"

var (
	// ErrInvalidCredentials indicates wrong email or password.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrInvalidToken indicates a missing, malformed, or expired JWT.
	ErrInvalidToken = errors.New("invalid or expired token")
)

// ValidationError represents an input validation failure.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
