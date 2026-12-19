package notification

import "testing"

func TestIsSafeActionURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"", true},
		{"/", true},
		{"/system/tasks", true},
		{"/settings/sessions?tab=active", true},
		{"//evil.example/phish", false},
		{"https://evil.example", false},
		{"javascript:alert(1)", false},
		{"/ok\r\nSet-Cookie: a=b", false},
		{`/ok\evil`, false},
		{"relative/path", false},
	}

	for _, tc := range cases {
		if got := isSafeActionURL(tc.url); got != tc.want {
			t.Errorf("isSafeActionURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}
