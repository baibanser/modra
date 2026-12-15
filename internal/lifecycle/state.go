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

	configuring  chan struct{}
	configureErr error

	booting chan struct{}
	bootErr error
	failure error

	shutting         chan struct{}
	shutdownErr      error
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

// BeginConfigure starts a Configure operation. The state stays StateNew until
// FinishConfigure publishes the result, so concurrent Boot or Shutdown calls
// cannot observe a half-configured App.
func (m *Machine) BeginConfigure() (owner bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state != StateNew || m.configuring != nil {
		return false, fmt.Errorf("%w: configure from %s", ErrInvalidState, m.state)
	}
	m.configuring = make(chan struct{})
	return true, nil
}

// FinishConfigure completes a Configure operation started by BeginConfigure.
func (m *Machine) FinishConfigure(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.configuring == nil {
		return
	}
	if err != nil {
		m.state = StateFailed
		m.failure = err
		m.configureErr = err
		m.bootErr = err
	} else {
		m.state = StateConfigured
	}
	ch := m.configuring
	m.configuring = nil
	close(ch)
}

// Configure moves the App from StateNew to StateConfigured. It may be called
// only once.
func (m *Machine) Configure() error {
	owner, err := m.BeginConfigure()
	if err != nil {
		return err
	}
	if !owner {
		return fmt.Errorf("%w: configure in progress", ErrInvalidState)
	}
	m.FinishConfigure(nil)
	return nil
}

// BeginBoot starts or joins a Boot operation.
//
// When owner is true, the caller must execute the boot work and call
// FinishBoot with its result. When owner is false, wait must be non-nil and
// the caller should read the shared result with BootResult after wait closes.
// Calling BeginBoot after the App is ready returns ErrAlreadyBooted.
func (m *Machine) BeginBoot() (wait <-chan struct{}, owner bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.configuring != nil {
		return nil, false, fmt.Errorf("%w: boot during configure", ErrInvalidState)
	}
	switch m.state {
	case StateNew:
		return nil, false, fmt.Errorf("%w: boot before configure", ErrInvalidState)
	case StateConfigured:
		if m.booting != nil {
			return m.booting, false, nil
		}
		m.booting = make(chan struct{})
		return m.booting, true, nil
	case StateReady, StateRunning:
		return nil, false, ErrAlreadyBooted
	case StateFailed:
		if m.bootErr != nil {
			return nil, false, m.bootErr
		}
		if m.configureErr != nil {
			return nil, false, m.configureErr
		}
		return nil, false, fmt.Errorf("%w: boot from failed", ErrInvalidState)
	default:
		return nil, false, fmt.Errorf("%w: boot from %s", ErrInvalidState, m.state)
	}
}

// BootResult returns the result shared by all waiters of the last Boot.
func (m *Machine) BootResult() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bootErr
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
		m.bootErr = nil
	}

	ch := m.booting
	m.booting = nil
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
// When owner is false, wait may be nil (already stopped) and callers should
// read the shared result with ShutdownResult. Shutdown during an in-flight
// Configure or Boot is rejected.
func (m *Machine) BeginShutdown() (wait <-chan struct{}, owner bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.shutdownFinished {
		return nil, false, nil
	}
	if m.shutting != nil {
		return m.shutting, false, nil
	}
	if m.configuring != nil {
		return nil, false, fmt.Errorf("%w: shutdown during configure", ErrInvalidState)
	}
	if m.booting != nil {
		return nil, false, fmt.Errorf("%w: shutdown during boot", ErrInvalidState)
	}

	switch m.state {
	case StateStopped:
		m.shutdownFinished = true
		return nil, false, nil
	case StateNew, StateConfigured, StateReady, StateRunning, StateFailed:
		m.shutting = make(chan struct{})
		if m.state != StateFailed {
			m.state = StateStopping
		}
		return m.shutting, true, nil
	default:
		return nil, false, fmt.Errorf("%w: shutdown from %s", ErrInvalidState, m.state)
	}
}

// ShutdownResult returns the result shared by all callers of the last Shutdown.
func (m *Machine) ShutdownResult() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.shutdownErr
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
	m.shutdownErr = err
	m.shutdownFinished = true

	ch := m.shutting
	m.shutting = nil
	close(ch)
}
