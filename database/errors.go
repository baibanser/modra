package database

import (
	"database/sql"
	"errors"
)

var (
	// ErrNoRows is returned when a query expected one row but found none.
	// It is the standard sql.ErrNoRows so HTTP layers can map it without
	// importing database.
	ErrNoRows = sql.ErrNoRows

	// ErrNoWhere is returned when Update or Delete has no WHERE condition.
	ErrNoWhere = errors.New("database: update/delete without where")

	// ErrEmptyIn is returned for an empty WhereIn/WhereNotIn list.
	ErrEmptyIn = errors.New("database: empty IN list")

	// ErrInvalidIdentifier is returned for an unsafe table or column name.
	ErrInvalidIdentifier = errors.New("database: invalid identifier")

	// ErrInvalidPagination is returned for invalid page/size/limit/offset.
	ErrInvalidPagination = errors.New("database: invalid pagination")
)
