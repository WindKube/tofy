// Package notify delivers request events to people outside Tofy. Slack is the first
// channel; email or webhooks can implement Notifier later.
package notify

import "context"

type Message struct {
	// Email identifies the requester; the channel resolves it to its own user.
	Email string
	// Channel is an optional shared channel, such as a template owner's team channel.
	Channel string
	Text    string
}

type Delivery struct {
	Target string
	Err    error
}

type Notifier interface {
	Enabled() bool
	// Send returns one delivery per target it tried.
	Send(ctx context.Context, msg Message) []Delivery
}

type Disabled struct{}

func (Disabled) Enabled() bool                            { return false }
func (Disabled) Send(context.Context, Message) []Delivery { return nil }
