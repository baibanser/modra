package lifecycle

import (
	"errors"
	"fmt"
	"sync"
)

// State is the lifecycle state of an App.
type State int

const (
	StateNew State = iota
	StateConfigured
	StateReady
	StateRunning
	StateStopping
	StateStopped
	StateFailed
)

// String returns a human-readable state name.
func (s State) String() string {
	switch s {
	case StateNew:
		return "new"
	case StateConfigured:
		return "configured"
	case StateReady:
		return "ready"
	case StateRunning:
		return "running"
	case StateStopping:
		return "stopping"
	case StateStopped:
		return "stopped"
	case StateFailed:
		return "failed"
	default:
		return fmt.Sprintf("state(%d)", int(s))
	}
}

var (
	// ErrInvalidState is returned when a lifecycle transition is not allowed.
	ErrInvalidState = errors.New("modra: invalid state")
	// ErrAlreadyBooted is returned when Boot is called after the App is ready.
	ErrAlreadyBooted = errors.New("modra: already booted")
)

// Machine guards App lifecycle transitions and coordinates concurrent Boot and
// Shutdown calls. It is intentionally unaware of modules, HTTP servers, or
// concrete resources.
type Machine struct {
	mu sync.Mutex

	state State

	booting chan error
	bootErr error
	failure error

	shutting         chan error
	shutdownFinished bool
}

// New creates a Machine in StateNew.
func New() *Machine {
	return &Machine{state: StateNew}
}

// State returns the current state.
func (m *Machine) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Configure moves the App from StateNew to StateConfigured. It may be called
// only once.
func (m *Machine) Configure() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state != StateNew {
		return fmt.Errorf("%w: configure from %s", ErrInvalidState, m.state)
	}
	m.state = StateConfigured
	return nil
}

// BeginBoot starts or joins a Boot operation.
//
// When owner is true, the caller must execute the boot work and call
// FinishBoot with its result. When owner is false, wait must be non-nil and
// the caller should receive the shared result from it. Calling BeginBoot after
// the App is ready returns ErrAlreadyBooted.
func (m *Machine) BeginBoot() (wait <-chan error, owner bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch m.state {
	case StateNew:
		return nil, false, fmt.Errorf("%w: boot before configure", ErrInvalidState)
	case StateConfigured:
		if m.booting != nil {
			return m.booting, false, nil
		}
		m.booting = make(chan error, 1)
		return m.booting, true, nil
	case StateReady, StateRunning:
		return nil, false, ErrAlreadyBooted
	case StateFailed:
		if m.bootErr != nil {
			return nil, false, m.bootErr
		}
		return nil, false, fmt.Errorf("%w: boot from failed", ErrInvalidState)
	default:
		return nil, false, fmt.Errorf("%w: boot from %s", ErrInvalidState, m.state)
	}
}

// FinishBoot completes a Boot operation started by BeginBoot. It is safe to
// call only from the owner returned by BeginBoot.
func (m *Machine) FinishBoot(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.booting == nil {
		return
	}

	if err != nil {
		m.state = StateFailed
		m.bootErr = err
		m.failure = err
	} else {
		m.state = StateReady
	}

	ch := m.booting
	m.booting = nil
	ch <- err
	close(ch)
}

// BeginRun moves the App from StateReady to StateRunning.
func (m *Machine) BeginRun() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state != StateReady {
		return fmt.Errorf("%w: run from %s", ErrInvalidState, m.state)
	}
	m.state = StateRunning
	return nil
}

// Fail marks the App as failed. It is used for server errors and configure
// errors. Failed is terminal until Shutdown performs best-effort cleanup.
func (m *Machine) Fail(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state == StateStopped || m.state == StateFailed {
		return
	}
	m.state = StateFailed
	m.failure = err
	if m.bootErr == nil {
		m.bootErr = err
	}
}

// BeginShutdown starts or joins a Shutdown operation.
//
// When owner is true, the caller must execute cleanup and call FinishShutdown.
// When owner is false, wait may be nil (already stopped) or a channel carrying
// the shared result. Shutdown during an in-flight Boot is rejected.
func (m *Machine) BeginShutdown() (wait <-chan error, owner bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.shutdownFinished {
		return nil, false, nil
	}
	if m.shutting != nil {
		return m.shutting, false, nil
	}
	if m.booting != nil {
		return nil, false, fmt.Errorf("%w: shutdown during boot", ErrInvalidState)
	}

	switch m.state {
	case StateStopped:
		m.shutdownFinished = true
		return nil, false, nil
	case StateNew, StateConfigured, StateReady, StateRunning, StateFailed:
		m.shutting = make(chan error, 1)
		if m.state != StateFailed {
			m.state = StateStopping
		}
		return m.shutting, true, nil
	default:
		return nil, false, fmt.Errorf("%w: shutdown from %s", ErrInvalidState, m.state)
	}
}

// FinishShutdown completes a Shutdown operation started by BeginShutdown. A
// failed App remains failed; other states move to Stopped.
func (m *Machine) FinishShutdown(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.shutting == nil {
		return
	}

	wasFailed := m.state == StateFailed
	if !wasFailed {
		m.state = StateStopped
	}
	m.shutdownFinished = true

	ch := m.shutting
	m.shutting = nil
	ch <- err
	close(ch)
}
