package mpv

import "testing"

// TestSanitizeCookieHeader pins how cookies survive mpv's comma separated
// header list.
//
// A cookie whose value contains a comma would be split into two bogus
// cookies by mpv's parser, so it has to be dropped.
func TestSanitizeCookieHeader(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "", want: ""},
		{in: "a=1", want: "a=1"},
		{in: "a=1; b=2", want: "a=1; b=2"},
		{in: "a=1;bad; b=2", want: "a=1; b=2"},
		{in: "a=x,y", want: ""},
		{in: "a=1; b=x,y; c=3", want: "a=1; c=3"},
		{in: "  a=1  ;  b=2  ", want: "a=1; b=2"},
		{in: "=1", want: ""},
	}
	for _, tc := range cases {
		if got := sanitizeCookieHeader(tc.in); got != tc.want {
			t.Fatalf("sanitizeCookieHeader(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
