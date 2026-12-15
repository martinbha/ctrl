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

func TestSocketAndJobInventory(t *testing.T) {
	var s Snapshot
	s.combine(map[string]string{
		"listeners": "p5\ncnode\nn*:3000",
		"TCP": `tcp4 0 0 *.3000 *.* LISTEN 0 0 1 1 node:5 0
tcp6 0 0 ::1.8021 *.* LISTEN 0 0 1 1 launchd:1 0
tcp4 0 0 *.80 *.* LISTEN 0 0 1 1 89 0
tcp4 0 0 *.443 10.1.1.1.123 ESTABLISHED 0 0 1 1 client:9`,
		"UDP": `udp4 0 0 *.3000 *.* 0 0 1 1 node:5 0
udp6 0 0 *.3000 *.* 0 0 1 1 node:5 0
udp4 0 0 *.5353 *.* 0 0 1 1 My App:6 0
udp4 0 0 *.* *.* 0 0 1 1 invalid:7
udp4 0 0 *.55123 1.1.1.1.53 0 0 1 1 client:8`,
		"launchctl": "42 0 local.worker\n- 0 stopped",
	}, nil)
	byPID := map[string]Process{}
	for _, p := range s.Processes {
		byPID[p.PID] = p
	}
	if len(byPID) != 5 || len(byPID["5"].Addresses) != 1 || len(byPID["5"].UDP) != 1 || byPID["6"].Name != "My App" || byPID["1"].Addresses[0] != "[::1]:8021" || byPID["42"].Job != "local.worker" || byPID["89"].Addresses[0] != "*:80" {
		t.Fatal(byPID)
	}
}
