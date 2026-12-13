package lifecycle

import (
	"testing"
	"time"
)

func TestTransitions(t *testing.T) {
	allowed := [][2]State{
		{Pending, PROpen}, {PROpen, Active}, {PROpen, Cancelled}, {Active, RemovalPROpen},
		{Active, Removed}, {RemovalPROpen, Removed}, {RemovalPROpen, Active}, {Pending, Failed},
	}
	for _, p := range allowed {
		if err := Transition(p[0], p[1]); err != nil {
			t.Errorf("%s -> %s: %v", p[0], p[1], err)
		}
	}
	denied := [][2]State{{Removed, Active}, {Cancelled, PROpen}, {PROpen, Removed}, {Active, Cancelled}, {PROpen, RemovalPROpen}}
	for _, p := range denied {
		if err := Transition(p[0], p[1]); err == nil {
			t.Errorf("%s -> %s should be denied", p[0], p[1])
		}
	}
}

func TestPRClosed(t *testing.T) {
	cases := []struct {
		state           State
		removal, merged bool
		want            State
		wantErr         bool
	}{
		{PROpen, false, true, Active, false},
		{PROpen, false, false, Cancelled, false},
		{RemovalPROpen, true, true, Removed, false},
		{RemovalPROpen, true, false, Active, false},
		{Active, false, true, Active, true},
		{Removed, true, true, Removed, true},
	}
	for _, c := range cases {
		got, err := PRClosed(c.state, c.removal, c.merged)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%+v: got %s, %v", c, got, err)
		}
	}
}

func TestOnExpiry(t *testing.T) {
	if OnExpiry(PROpen) != CloseCreationPR || OnExpiry(Active) != OpenRemovalPR || OnExpiry(RemovalPROpen) != NoAction || OnExpiry(Removed) != NoAction {
		t.Fatal("unexpected expiry actions")
	}
}

func TestRemovalOverdue(t *testing.T) {
	now := time.Now()
	old := now.Add(-4 * 24 * time.Hour)
	fresh := now.Add(-time.Hour)
	if !RemovalOverdue(RemovalPROpen, &old, now) || RemovalOverdue(RemovalPROpen, &fresh, now) || RemovalOverdue(Active, &old, now) {
		t.Fatal("unexpected overdue result")
	}
}
