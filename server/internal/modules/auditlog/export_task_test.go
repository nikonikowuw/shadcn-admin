package auditlog

import "testing"

func TestEscapeCSVCell(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"normal text", "normal text"},
		{"=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"+1234", "'+1234"},
		{"-cmd", "'-cmd"},
		{"@exec", "'@exec"},
		{"\tleading", "'\tleading"},
		{"\rleading", "'\rleading"},
	}
	for _, tc := range cases {
		if got := escapeCSVCell(tc.in); got != tc.want {
			t.Errorf("escapeCSVCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
