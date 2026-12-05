package dbg

import "testing"

// The script host must not open (and so empty) the app's debug log.
func TestLuaHostDoesNotOpenTheLog(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"choboterm", "--lua-host"}, true},
		{[]string{"choboterm"}, false},
		{[]string{"choboterm", "--headless", "--lua-host"}, false},
		{nil, false},
	} {
		if got := isLuaHost(c.args); got != c.want {
			t.Errorf("isLuaHost(%q) = %v", c.args, got)
		}
	}
}
