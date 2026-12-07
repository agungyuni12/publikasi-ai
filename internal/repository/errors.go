package repository

import "errors"

var (
	// ErrNotFound is returned when a requested row does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrDuplicate is returned when a unique constraint is violated.
	ErrDuplicate = errors.New("resource already exists")
)
