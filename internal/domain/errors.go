package domain

import "errors"

var (
	ErrNotFound           = errors.New("company not found")
	ErrConflict           = errors.New("company already exists")
	ErrValidation         = errors.New("validation error")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrInvalidCredentials = errors.New("invalid credentials")
)
