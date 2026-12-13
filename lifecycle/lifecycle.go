package lifecycle

import (
	"fmt"
	"slices"
	"time"
)

type State string

const (
	Pending       State = "pending"
	PROpen        State = "pr_open"
	Active        State = "active"
	RemovalPROpen State = "removal_pr_open"
	Removed       State = "removed"
	Cancelled     State = "cancelled"
	Failed        State = "failed"
)

var transitions = map[State][]State{
	Pending:       {PROpen, Failed, Cancelled},
	PROpen:        {Active, Cancelled},
	Active:        {RemovalPROpen, Removed},
	RemovalPROpen: {Removed, Active},
	Failed:        {Pending, Cancelled},
}

// RemovalOverdueAfter is how long a removal PR may stay open before the UI flags it.
const RemovalOverdueAfter = 72 * time.Hour

func (s State) Terminal() bool {
	return s == Removed || s == Cancelled
}

func (s State) Live() bool {
	return s == Active || s == RemovalPROpen
}

func Transition(from, to State) error {
	if !slices.Contains(transitions[from], to) {
		return fmt.Errorf("a request cannot move from %s to %s", from, to)
	}
	return nil
}

// PRClosed is the state a request moves to when one of its PRs closes.
func PRClosed(current State, removal, merged bool) (State, error) {
	var next State
	switch {
	case !removal && merged:
		next = Active
	case !removal:
		next = Cancelled
	case merged:
		next = Removed
	default:
		next = Active
	}
	expected := PROpen
	if removal {
		expected = RemovalPROpen
	}
	if current != expected {
		return current, fmt.Errorf("a %s PR closed while the request is %s", map[bool]string{false: "creation", true: "removal"}[removal], current)
	}
	return next, Transition(current, next)
}

// ExpiryAction says what reaching expiry does in a given state.
type ExpiryAction int

const (
	NoAction ExpiryAction = iota
	CloseCreationPR
	OpenRemovalPR
)

func OnExpiry(s State) ExpiryAction {
	switch s {
	case PROpen, Pending, Failed:
		return CloseCreationPR
	case Active:
		return OpenRemovalPR
	}
	return NoAction
}

func RemovalOverdue(s State, removalOpenedAt *time.Time, now time.Time) bool {
	return s == RemovalPROpen && removalOpenedAt != nil && now.Sub(*removalOpenedAt) > RemovalOverdueAfter
}
