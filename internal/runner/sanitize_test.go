package runner

import "testing"

func TestSanitize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "hello", "hello"},
		{"color", "\x1b[32mok\x1b[0m", "ok"},
		{"bold", "\x1b[1mbold\x1b[0m", "bold"},
		{"progress", "50%\r80%\r100%", "100%"},
		{"osc-title", "\x1b]0;title\x07hello", "hello"},
		{"cursor-up", "\x1b[2Afoo", "foo"},
		{"trailing-space", "done   ", "done"},
		{"empty", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sanitize(tc.in); got != tc.want {
				t.Fatalf("Sanitize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
