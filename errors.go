package modra

import (
	"errors"

	"github.com/modra-framework/modra/internal/lifecycle"
)

// State is the App lifecycle state.
type State = lifecycle.State

const (
	StateNew        = lifecycle.StateNew
	StateConfigured = lifecycle.StateConfigured
	StateReady      = lifecycle.StateReady
	StateRunning    = lifecycle.StateRunning
	StateStopping   = lifecycle.StateStopping
	StateStopped    = lifecycle.StateStopped
	StateFailed     = lifecycle.StateFailed
)

var (
	// ErrAlreadyBooted is returned when Boot is called after the App is ready.
	ErrAlreadyBooted = lifecycle.ErrAlreadyBooted
	// ErrInvalidState is returned when a lifecycle transition is not allowed.
	ErrInvalidState = lifecycle.ErrInvalidState
	// ErrUnknownDB is returned by NamedDB for an unregistered name.
	ErrUnknownDB = errors.New("modra: database not registered")
)
