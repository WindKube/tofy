package expiry

import (
	"errors"
	"fmt"
	"time"
)

const Day = 24 * time.Hour

// Policy is a template's expiry rule. TTLs are whole days counted from the request's creation.
type Policy struct {
	DefaultTTLDays *int `json:"default_ttl_days"`
	MaxTTLDays     *int `json:"max_ttl_days"`
	Extendable     bool `json:"extendable"`
}

var (
	ErrNeverNotAllowed = errors.New("this template requires an expiry")
	ErrInPast          = errors.New("the expiry must be in the future")
	ErrNotExtendable   = errors.New("this template does not allow extending the expiry")
)

func (p Policy) Validate() error {
	if p.DefaultTTLDays != nil && *p.DefaultTTLDays < 1 {
		return errors.New("default TTL must be at least 1 day")
	}
	if p.MaxTTLDays != nil && *p.MaxTTLDays < 1 {
		return errors.New("max TTL must be at least 1 day")
	}
	if p.DefaultTTLDays != nil && p.MaxTTLDays != nil && *p.DefaultTTLDays > *p.MaxTTLDays {
		return errors.New("default TTL cannot exceed max TTL")
	}
	if p.MaxTTLDays != nil && p.DefaultTTLDays == nil {
		return errors.New("a template with a max TTL needs a default TTL")
	}
	return nil
}

// DefaultDays is the TTL a new request starts with; nil means it never expires.
func (p Policy) DefaultDays() *int {
	return p.DefaultTTLDays
}

// ExpiresAt turns a TTL in days into an absolute time; nil days means never.
func ExpiresAt(created time.Time, days *int) *time.Time {
	if days == nil {
		return nil
	}
	t := created.Add(time.Duration(*days) * Day)
	return &t
}

// CheckInitial validates the TTL a requester picks when submitting.
func (p Policy) CheckInitial(created, now time.Time, days *int) error {
	return p.checkBounds(created, now, days)
}

// CheckChange validates moving an existing request's expiry from current to days.
func (p Policy) CheckChange(created, now time.Time, current *time.Time, days *int) error {
	if err := p.checkBounds(created, now, days); err != nil {
		return err
	}
	if p.Extendable {
		return nil
	}
	next := ExpiresAt(created, days)
	if current == nil {
		return nil
	}
	if next == nil || next.After(*current) {
		return ErrNotExtendable
	}
	return nil
}

// Latest is the furthest expiry the policy allows, or nil when unbounded.
func (p Policy) Latest(created time.Time) *time.Time {
	return ExpiresAt(created, p.MaxTTLDays)
}

func (p Policy) checkBounds(created, now time.Time, days *int) error {
	if days == nil {
		if p.MaxTTLDays != nil {
			return ErrNeverNotAllowed
		}
		return nil
	}
	if *days < 1 {
		return fmt.Errorf("the TTL must be at least 1 day")
	}
	if p.MaxTTLDays != nil && *days > *p.MaxTTLDays {
		return fmt.Errorf("the TTL cannot exceed %d days", *p.MaxTTLDays)
	}
	if !ExpiresAt(created, days).After(now) {
		return ErrInPast
	}
	return nil
}

// ReminderDue reports which reminder (7 or 1 days) should fire now, given which were already sent.
func ReminderDue(expiresAt time.Time, now time.Time, sent7, sent1 bool) int {
	left := expiresAt.Sub(now)
	if left <= 0 {
		return 0
	}
	if left <= Day && !sent1 {
		return 1
	}
	if left <= 7*Day && !sent7 && left > Day {
		return 7
	}
	return 0
}
