// Package monitor is the domain: targets, validation and the state machine.
// It knows nothing about HTTP or storage.
package monitor

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Kind string

const (
	KindHTTP Kind = "http"
	KindTCP  Kind = "tcp"
)

// Limits keep a target from making the monitor a load generator, or from being
// checked so rarely that N = 3 takes a day to notice anything.
const (
	MaxNameLength      = 100
	MinIntervalSeconds = 1
	MaxIntervalSeconds = 86400 // one day
	MinTimeoutSeconds  = 1
	// A manual check must finish within the server's 45 s write timeout.
	MaxTimeoutSeconds = 30
)

// TargetSpec is the POST /targets body.
type TargetSpec struct {
	Name            string `json:"name"`
	Type            Kind   `json:"type"`
	Address         string `json:"address"`
	IntervalSeconds int    `json:"interval_seconds"`
	TimeoutSeconds  int    `json:"timeout_seconds"`
}

// Target is an accepted spec with its id and current state.
type Target struct {
	ID int `json:"id"`
	TargetSpec
	State          State      `json:"state"`
	LastResponseMs *int64     `json:"last_response_ms"` // null until the first check
	CertExpiresAt  *time.Time `json:"cert_expires_at"`  // null unless https

	disagree int // consecutive observations that disagree with State
}

func (t Target) Interval() time.Duration {
	return time.Duration(t.IntervalSeconds) * time.Second
}

func (t Target) Timeout() time.Duration {
	return time.Duration(t.TimeoutSeconds) * time.Second
}

// ValidationError becomes a 400 "validation" in the HTTP layer.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

func invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// Normalize trims whitespace, so " api " and "api" are the same name.
func (s TargetSpec) Normalize() TargetSpec {
	s.Name = strings.TrimSpace(s.Name)
	s.Address = strings.TrimSpace(s.Address)
	return s
}

// Validate returns the first problem, in body field order, or nil.
func (s TargetSpec) Validate() error {
	if s.Name == "" {
		return invalid("name", "is required")
	}
	if len(s.Name) > MaxNameLength {
		return invalid("name", "must be at most %d characters", MaxNameLength)
	}

	switch s.Type {
	case KindHTTP:
		if err := validateHTTPAddress(s.Address); err != nil {
			return err
		}
	case KindTCP:
		if err := validateTCPAddress(s.Address); err != nil {
			return err
		}
	case "":
		return invalid("type", "is required")
	default:
		return invalid("type", "must be %q or %q, got %q", KindHTTP, KindTCP, s.Type)
	}

	if s.IntervalSeconds < MinIntervalSeconds || s.IntervalSeconds > MaxIntervalSeconds {
		return invalid("interval_seconds", "must be between %d and %d", MinIntervalSeconds, MaxIntervalSeconds)
	}
	if s.TimeoutSeconds < MinTimeoutSeconds || s.TimeoutSeconds > MaxTimeoutSeconds {
		return invalid("timeout_seconds", "must be between %d and %d", MinTimeoutSeconds, MaxTimeoutSeconds)
	}
	// A check that may run longer than the interval would overlap the next one.
	if s.TimeoutSeconds > s.IntervalSeconds {
		return invalid("timeout_seconds", "must not be longer than interval_seconds (%d)", s.IntervalSeconds)
	}
	return nil
}

// validateHTTPAddress accepts an absolute http or https URL with a host.
func validateHTTPAddress(address string) error {
	if address == "" {
		return invalid("address", "is required")
	}
	u, err := url.Parse(address)
	if err != nil {
		return invalid("address", "is not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return invalid("address", "must start with http:// or https://")
	}
	if u.Hostname() == "" {
		return invalid("address", "must include a host")
	}
	return nil
}

// validateTCPAddress accepts host:port with a port between 1 and 65535.
func validateTCPAddress(address string) error {
	if address == "" {
		return invalid("address", "is required")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return invalid("address", "must be host:port")
	}
	if host == "" {
		return invalid("address", "must include a host")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return invalid("address", "port must be a number between 1 and 65535")
	}
	return nil
}
