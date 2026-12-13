package expiry

import (
	"errors"
	"testing"
	"time"
)

func days(n int) *int { return &n }

var created = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func TestValidatePolicy(t *testing.T) {
	cases := []struct {
		name string
		p    Policy
		ok   bool
	}{
		{"no expiry", Policy{}, true},
		{"default only", Policy{DefaultTTLDays: days(30)}, true},
		{"default and max", Policy{DefaultTTLDays: days(30), MaxTTLDays: days(90)}, true},
		{"default above max", Policy{DefaultTTLDays: days(100), MaxTTLDays: days(90)}, false},
		{"max without default", Policy{MaxTTLDays: days(90)}, false},
		{"zero default", Policy{DefaultTTLDays: days(0)}, false},
	}
	for _, c := range cases {
		if err := c.p.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

func TestCheckInitial(t *testing.T) {
	p := Policy{DefaultTTLDays: days(30), MaxTTLDays: days(90)}
	now := created
	if err := p.CheckInitial(created, now, days(90)); err != nil {
		t.Fatalf("max allowed: %v", err)
	}
	if err := p.CheckInitial(created, now, days(91)); err == nil {
		t.Fatal("expected error above max")
	}
	if err := p.CheckInitial(created, now, nil); !errors.Is(err, ErrNeverNotAllowed) {
		t.Fatalf("never with max: %v", err)
	}
	if err := (Policy{}).CheckInitial(created, now, nil); err != nil {
		t.Fatalf("never without max: %v", err)
	}
	if err := p.CheckInitial(created, now, days(0)); err == nil {
		t.Fatal("expected error for zero days")
	}
}

func TestCheckChange(t *testing.T) {
	now := created.Add(10 * Day)
	current := ExpiresAt(created, days(30))

	fixed := Policy{DefaultTTLDays: days(30), MaxTTLDays: days(90)}
	if err := fixed.CheckChange(created, now, current, days(60)); !errors.Is(err, ErrNotExtendable) {
		t.Fatalf("extend non-extendable: %v", err)
	}
	if err := fixed.CheckChange(created, now, current, days(20)); err != nil {
		t.Fatalf("shorten: %v", err)
	}
	if err := fixed.CheckChange(created, now, current, days(5)); !errors.Is(err, ErrInPast) {
		t.Fatalf("shorten into the past: %v", err)
	}

	ext := Policy{DefaultTTLDays: days(30), MaxTTLDays: days(90), Extendable: true}
	if err := ext.CheckChange(created, now, current, days(90)); err != nil {
		t.Fatalf("extend to max: %v", err)
	}
	if err := ext.CheckChange(created, now, current, days(91)); err == nil {
		t.Fatal("extend beyond max from creation must fail")
	}

	open := Policy{DefaultTTLDays: days(30)}
	if err := open.CheckChange(created, now, current, nil); !errors.Is(err, ErrNotExtendable) {
		t.Fatalf("never on non-extendable: %v", err)
	}
	if err := open.CheckChange(created, now, nil, days(20)); err != nil {
		t.Fatalf("set expiry on a never-expiring request: %v", err)
	}
}

func TestReminderDue(t *testing.T) {
	exp := created.Add(30 * Day)
	cases := []struct {
		now          time.Time
		sent7, sent1 bool
		want         int
	}{
		{created, false, false, 0},
		{exp.Add(-7 * Day), false, false, 7},
		{exp.Add(-3 * Day), true, false, 0},
		{exp.Add(-12 * time.Hour), true, false, 1},
		{exp.Add(-12 * time.Hour), false, false, 1},
		{exp.Add(-12 * time.Hour), true, true, 0},
		{exp.Add(time.Hour), false, false, 0},
	}
	for i, c := range cases {
		if got := ReminderDue(exp, c.now, c.sent7, c.sent1); got != c.want {
			t.Errorf("case %d: got %d want %d", i, got, c.want)
		}
	}
}
