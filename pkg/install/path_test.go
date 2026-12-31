package install

import "testing"

func TestMergePath(t *testing.T) {
	cases := []struct{ name, current, extra, want string }{
		{"adds new entry", `C:\Windows`, `C:\Links`, `C:\Windows;C:\Links`},
		{"keeps order and skips known", `C:\Windows;C:\Go\bin`, `c:\windows\;C:\Links`, `C:\Windows;C:\Go\bin;C:\Links`},
		{"skips blanks and repeats", `C:\Windows;`, `;C:\Links;;C:\Links\`, `C:\Windows;C:\Links`},
		{"empty current", ``, `C:\Links`, `C:\Links`},
		{"empty extra", `C:\Windows`, ``, `C:\Windows`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mergePath(tc.current, tc.extra, ";"); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
