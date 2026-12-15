package services

import (
	"strings"
	"testing"
)

func TestCorrelateByPID(t *testing.T) {
	var s Snapshot
	s.combine(map[string]string{
		"listeners":   "p23\ncnode\nn*:3000\nn*:3000\nn*:3001\np42\ncnode\nn127.0.0.1:4000",
		"directories": "p42\nn/Users/me/second project\np23\nn/Users/me/first",
		"processes":   "10 1 02:00 worker\n23 10 01:23 next-server (v15)\n42 1 01:01 node server.js",
		"executables": "23 /opt/homebrew/bin/node\n42 /opt/homebrew/bin/node\n10 /Users/me/bin/worker",
		"launchctl":   "PID Status Label\n- 0 abc\n10 0 local.worker",
	}, map[string]config{
		"local.worker": {KeepAlive: true, Path: "worker.plist"},
		"other":        {KeepAlive: map[string]any{"SuccessfulExit": false}, Path: "other.plist"},
	})
	if len(s.Processes) != 3 {
		t.Fatal(s.Processes)
	}
	a, b, c := s.Processes[0], s.Processes[1], s.Processes[2]
	if a.Directory != "/Users/me/first" || a.Parent != "10" || a.Elapsed != "01:23" || len(a.Addresses) != 2 || a.Class() != "Development server" || b.Directory != "/Users/me/second project" {
		t.Fatal(a, b)
	}
	if c.Class() != "Persistent background service" || c.Job != "local.worker" || len(s.Startup) != 3 || !strings.Contains(s.Startup[1], "conditional") {
		t.Fatal(c, s.Startup)
	}
}

func TestClassification(t *testing.T) {
	for want, p := range map[string]Process{
		"Infrastructure service":          {Name: "beam.smp", Command: "beam.smp -s rabbit boot"},
		"Installed application or helper": {Executable: "/Applications/My App.app/helper"},
		"macOS system component":          {Executable: "/System/Library/example"},
		"Project-related process":         {Directory: "/Users/me/app", Executable: "/Users/me/app/bin/server"},
		"Other process":                   {Name: "python", Command: "python script.py"},
	} {
		if got := p.Class(); got != want {
			t.Errorf("%v classified as %q, want %q", p, got, want)
		}
	}
}
