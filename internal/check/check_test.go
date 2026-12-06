package check

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTCPUpWhenSomethingListens(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	got := TCP(ln.Addr().String(), time.Second)
	if !got.Up || got.Reason != "" {
		t.Errorf("TCP = %+v, want up", got)
	}
}

func TestTCPDownWhenNothingListens(t *testing.T) {
	// Take a free port, then close it so nothing is listening there.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	got := TCP(addr, time.Second)
	if got.Up || got.Reason == "" {
		t.Errorf("TCP = %+v, want down with a reason", got)
	}
}

func TestHTTP(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ok.Close()

	cases := []struct {
		name    string
		handler http.HandlerFunc
		up      bool
		reason  string
	}{
		{"200 is up", func(w http.ResponseWriter, r *http.Request) {}, true, ""},
		{"redirect to a 200 is up", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, ok.URL, http.StatusFound)
		}, true, ""},
		{"404 is down", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}, false, "HTTP 404"},
		{"500 is down", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}, false, "HTTP 500"},
		{"slower than the timeout is down", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
		}, false, "no answer within"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()

			got := HTTP(srv.URL, 100*time.Millisecond)
			if got.Up != tc.up || !strings.Contains(got.Reason, tc.reason) {
				t.Errorf("HTTP = %+v, want up=%v with reason containing %q", got, tc.up, tc.reason)
			}
		})
	}
}

func TestCertExpiring(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		left time.Duration
		down bool
	}{
		{30 * 24 * time.Hour, false},
		{7 * 24 * time.Hour, false},
		{7*24*time.Hour - time.Minute, true},
		{2 * 24 * time.Hour, true}, // expires on Tuesday: already failing
	}
	for _, c := range cases {
		reason := certExpiring(now.Add(c.left), now)
		if (reason != "") != c.down {
			t.Errorf("expiring in %v: reason %q, want down=%v", c.left, reason, c.down)
		}
	}
	if got := certExpiring(now.Add(48*time.Hour), now); !strings.Contains(got, "2026-12-08") {
		t.Errorf("reason %q should name the expiry date", got)
	}
}

func TestHTTPSWithUntrustedCertificateIsDown(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	got := HTTP(srv.URL, time.Second)
	if got.Up || !strings.Contains(got.Reason, "certificate") {
		t.Errorf("HTTP = %+v, want down with a certificate reason", got)
	}
}
