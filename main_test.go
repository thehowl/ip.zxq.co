package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/oschwald/geoip2-golang"
)

func TestStripIPPort(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"IPv4 without port", "1.2.3.4", "1.2.3.4"},
		{"IPv4 with port", "1.2.3.4:5678", "1.2.3.4"},
		{"IPv6 with port", "[::1]:5678", "::1"},
		{"IPv6 without port", "[::1]", "::1"},
		{"bare IPv6 does not lose last group", "2a01:e11:5403:71c0:194f:96e7:120d:c734",
			"2a01:e11:5403:71c0:194f:96e7:120d:c734"},
		{"IPv6 with port does not lose last group",
			"[2a01:e11:5403:71c0:194f:96e7:120d:c734]:5678",
			"2a01:e11:5403:71c0:194f:96e7:120d:c734"},
		{"compressed bare IPv6", "2a01:e11:5403:71c0::1", "2a01:e11:5403:71c0::1"},
		{"IPv4-mapped IPv6 with port", "[::ffff:1.2.3.4]:5678", "::ffff:1.2.3.4"},
		{"IPv6 with zone and port", "[fe80::1%eth0]:5678", "fe80::1%eth0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripIPPort(tt.in); got != tt.want {
				t.Errorf("StripIPPort(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestHandlerIPAddress(t *testing.T) {
	var err error
	db, err = geoip2.Open("data/2023-01.mmdb")
	if err != nil {
		t.Skipf("skipping, could not open GeoIP database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	tests := []struct {
		name       string
		path       string
		remoteAddr string
		realIP     string
		want       string
	}{
		{"IPv4 RemoteAddr", "/", "1.2.3.4:5678", "", "1.2.3.4"},
		{"IPv6 RemoteAddr", "/", "[2a01:e11:5403:71c0:194f:96e7:120d:c734]:5678", "",
			"2a01:e11:5403:71c0:194f:96e7:120d:c734"},
		{"IPv4-mapped IPv6 RemoteAddr", "/", "[::ffff:1.2.3.4]:5678", "", "1.2.3.4"},
		{"bare IPv6 X-Real-Ip", "/", "", "2a01:e11:5403:71c0:194f:96e7:120d:c734",
			"2a01:e11:5403:71c0:194f:96e7:120d:c734"},
		{"bracketed IPv6 X-Real-Ip with port", "/", "",
			"[2a01:e11:5403:71c0:194f:96e7:120d:c734]:443",
			"2a01:e11:5403:71c0:194f:96e7:120d:c734"},
		{"bracketed IPv6 X-Real-Ip", "/self", "", "[2001:4860:4860::8888]",
			"2001:4860:4860::8888"},
		{"IPv6 in path", "/2001:4860:4860::8888", "", "", "2001:4860:4860::8888"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tt.path, nil)
			r.RemoteAddr = tt.remoteAddr
			if tt.realIP != "" {
				r.Header.Set("X-Real-Ip", tt.realIP)
			}
			w := httptest.NewRecorder()

			handler(w, r)

			if w.Code != 200 {
				t.Fatalf("status = %d, want 200", w.Code)
			}
			var d dataStruct
			if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
				t.Fatalf("response is not valid JSON: %v (%q)", err, w.Body.String())
			}
			if d.IP != tt.want {
				t.Errorf("ip = %q, want %q", d.IP, tt.want)
			}
		})
	}
}

func TestHandlerInvalidIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/not-an-ip", nil)
	w := httptest.NewRecorder()

	handler(w, r)

	if got := w.Body.String(); got != string(invalidIPBytes) {
		t.Errorf("body = %q, want %q", got, invalidIPBytes)
	}
}
