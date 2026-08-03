package kql

import "testing"

func TestKqlStringLiteral_EscapesQuotesAndBackslashes(t *testing.T) {
	cases := []struct{ in, want string }{
		{`plain`, `'plain'`},
		{`O'Brien`, `'O\'Brien'`},
		{`back\slash`, `'back\\slash'`},
	}
	for _, c := range cases {
		got := kqlStringLiteral(c.in)
		if got != c.want {
			t.Errorf("kqlStringLiteral(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
