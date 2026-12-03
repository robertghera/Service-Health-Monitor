package monitor

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// valid returns a spec that passes validation; each test case changes one thing.
func valid() TargetSpec {
	return TargetSpec{
		Name:            "ghost",
		Type:            KindTCP,
		Address:         "127.0.0.1:9",
		IntervalSeconds: 60,
		TimeoutSeconds:  2,
	}
}

func TestValidateAccepts(t *testing.T) {
	cases := map[string]func(*TargetSpec){
		"the project's own example": func(s *TargetSpec) {},
		"http url":                  func(s *TargetSpec) { s.Type, s.Address = KindHTTP, "http://example.com/health" },
		"https url with port":       func(s *TargetSpec) { s.Type, s.Address = KindHTTP, "https://example.com:8443" },
		"tcp with hostname":         func(s *TargetSpec) { s.Address = "db.internal:5432" },
		"tcp with ipv6":             func(s *TargetSpec) { s.Address = "[::1]:80" },
		"timeout equal to interval": func(s *TargetSpec) { s.IntervalSeconds, s.TimeoutSeconds = 5, 5 },
		"longest interval":          func(s *TargetSpec) { s.IntervalSeconds = MaxIntervalSeconds },
		"longest timeout":           func(s *TargetSpec) { s.TimeoutSeconds = MaxTimeoutSeconds },
		"longest name":              func(s *TargetSpec) { s.Name = strings.Repeat("a", MaxNameLength) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s := valid()
			change(&s)
			if err := s.Validate(); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []struct {
		name   string
		change func(*TargetSpec)
		field  string
	}{
		{"missing name", func(s *TargetSpec) { s.Name = "" }, "name"},
		{"name too long", func(s *TargetSpec) { s.Name = strings.Repeat("a", MaxNameLength+1) }, "name"},
		{"missing type", func(s *TargetSpec) { s.Type = "" }, "type"},
		{"unknown type", func(s *TargetSpec) { s.Type = "icmp" }, "type"},
		{"missing address", func(s *TargetSpec) { s.Address = "" }, "address"},
		{"tcp without port", func(s *TargetSpec) { s.Address = "127.0.0.1" }, "address"},
		{"tcp without host", func(s *TargetSpec) { s.Address = ":80" }, "address"},
		{"tcp port zero", func(s *TargetSpec) { s.Address = "127.0.0.1:0" }, "address"},
		{"tcp port too high", func(s *TargetSpec) { s.Address = "127.0.0.1:65536" }, "address"},
		{"tcp port not a number", func(s *TargetSpec) { s.Address = "127.0.0.1:http" }, "address"},
		{"http without scheme", func(s *TargetSpec) { s.Type, s.Address = KindHTTP, "example.com" }, "address"},
		{"http with ftp scheme", func(s *TargetSpec) { s.Type, s.Address = KindHTTP, "ftp://example.com" }, "address"},
		{"http without host", func(s *TargetSpec) { s.Type, s.Address = KindHTTP, "http://" }, "address"},
		{"tcp address on http target", func(s *TargetSpec) { s.Type = KindHTTP }, "address"},
		{"zero interval", func(s *TargetSpec) { s.IntervalSeconds = 0 }, "interval_seconds"},
		{"negative interval", func(s *TargetSpec) { s.IntervalSeconds = -1 }, "interval_seconds"},
		{"interval over a day", func(s *TargetSpec) { s.IntervalSeconds = MaxIntervalSeconds + 1 }, "interval_seconds"},
		{"zero timeout", func(s *TargetSpec) { s.TimeoutSeconds = 0 }, "timeout_seconds"},
		{"timeout over the maximum", func(s *TargetSpec) { s.TimeoutSeconds = MaxTimeoutSeconds + 1 }, "timeout_seconds"},
		{"timeout longer than interval", func(s *TargetSpec) { s.IntervalSeconds, s.TimeoutSeconds = 5, 6 }, "timeout_seconds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := valid()
			tc.change(&s)
			err := s.Validate()

			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("Validate() = %v, want a *ValidationError", err)
			}
			if verr.Field != tc.field {
				t.Errorf("field = %q, want %q (message: %s)", verr.Field, tc.field, verr.Message)
			}
			if verr.Message == "" {
				t.Error("message is empty")
			}
		})
	}
}

func TestNormalizeTrimsTextFields(t *testing.T) {
	s := TargetSpec{Name: "  api  ", Address: "\t127.0.0.1:80 \n"}.Normalize()
	if s.Name != "api" || s.Address != "127.0.0.1:80" {
		t.Errorf("Normalize() = %q / %q, want %q / %q", s.Name, s.Address, "api", "127.0.0.1:80")
	}
}

func TestWhitespaceOnlyNameIsMissing(t *testing.T) {
	s := valid()
	s.Name = "   "
	if err := s.Normalize().Validate(); err == nil {
		t.Error("a name of only spaces was accepted")
	}
}

func TestDurations(t *testing.T) {
	tg := Target{ID: 1, TargetSpec: valid()}
	if tg.Interval() != 60*time.Second {
		t.Errorf("Interval() = %v, want 60s", tg.Interval())
	}
	if tg.Timeout() != 2*time.Second {
		t.Errorf("Timeout() = %v, want 2s", tg.Timeout())
	}
}
