package orm

import "errors"

var (
	// ErrInvalidModel is returned when T cannot be mapped to a table.
	ErrInvalidModel = errors.New("orm: invalid model")

	// ErrMissingPrimaryKey is returned when Save/Delete has no primary key value.
	ErrMissingPrimaryKey = errors.New("orm: missing primary key")

	// ErrUnknownRelation is returned for an unknown With name.
	ErrUnknownRelation = errors.New("orm: unknown relation")

	// ErrUnsupported is returned for unsupported field/key types.
	ErrUnsupported = errors.New("orm: unsupported")
)
