// Package dbg is the debug log (debug.log next to the program), written only
// when it is turned on.
package dbg

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"choboterm/internal/version"
)

// Debug log: set CHOBOTERM_DEBUG=1, or put a file named debug.on next to the exe, to write
// frontend and backend diagnostics to debug.log next to the exe (overwritten on each start).
var debugLog struct {
	mu sync.Mutex
	f  *os.File
}

func init() {
	// Not in the Lua host (choboterm started again as "--lua-host" for each
	// script, with the same folder and environment): os.Create there emptied
	// the log the app itself was writing.
	if isLuaHost(os.Args) {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, "debug.on")); err != nil && os.Getenv("CHOBOTERM_DEBUG") == "" {
		return
	}
	debugLog.f, _ = os.Create(filepath.Join(dir, "debug.log"))
	Printf("debug log started, version %s", version.Version)
}

// isLuaHost reports whether the command line is that of the script host
// (see luahost.Run and app.Main).
func isLuaHost(args []string) bool {
	return len(args) > 1 && args[1] == "--lua-host"
}

func Printf(format string, args ...interface{}) {
	debugLog.mu.Lock()
	defer debugLog.mu.Unlock()
	if debugLog.f == nil {
		return
	}
	fmt.Fprintf(debugLog.f, "%s [go] %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}

// Enabled reports whether the debug log is being written.
func Enabled() bool {
	debugLog.mu.Lock()
	defer debugLog.mu.Unlock()
	return debugLog.f != nil
}

// PrintJS writes a line of the page's diagnostics.
func PrintJS(msg string) {
	debugLog.mu.Lock()
	defer debugLog.mu.Unlock()
	if debugLog.f == nil {
		return
	}
	fmt.Fprintf(debugLog.f, "%s [js] %s\n", time.Now().Format("15:04:05.000"), msg)
}
