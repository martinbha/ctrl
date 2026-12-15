// Package services collects a read-only snapshot of local processes and services.
package services

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"howett.net/plist"
)

type Process struct {
	PID, Parent, Elapsed, Command, Executable, Directory, Name, Job string
	Addresses, UDP                                                  []string
	Persistent                                                      bool
}

type Snapshot struct {
	Processes             []Process
	Brew, Docker, Startup []string
	Unavailable           map[string]bool
	StartupWarning        bool
}

func brewBinary() string {
	if path, err := exec.LookPath("brew"); err == nil {
		return path
	}
	for _, path := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := exec.LookPath(path); err == nil {
			return path
		}
	}
	return "brew"
}

func Check(ctx context.Context) Snapshot {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	type source struct {
		name   string
		args   []string
		output string
		failed bool
	}
	sources := []source{
		{"TCP", []string{"netstat", "-anv", "-p", "tcp"}, "", false},
		{"UDP", []string{"netstat", "-anv", "-p", "udp"}, "", false},
		{"listeners", []string{"lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fpcn"}, "", false},
		{"directories", []string{"lsof", "-nP", "-d", "cwd", "-Fpn"}, "", false},
		{"processes", []string{"ps", "-axww", "-o", "pid=,ppid=,etime=,command="}, "", false},
		{"executables", []string{"ps", "-axww", "-o", "pid=,comm="}, "", false},
		{"launchctl", []string{"launchctl", "list"}, "", false},
		{"Homebrew", []string{brewBinary(), "services", "list"}, "", false},
		{"Docker", []string{"docker", "ps", "--format", "{{.Names}}  {{.Image}}  {{.Status}}  {{.Ports}}"}, "", false},
	}
	done := make(chan struct{}, len(sources))
	for i := range sources {
		go func(s *source) {
			cmd := exec.CommandContext(ctx, s.args[0], s.args[1:]...)
			cmd.WaitDelay = time.Second
			out, err := cmd.Output()
			s.output = string(out)
			s.failed = err != nil
			// lsof also returns 1 when no sockets match.
			if exit, ok := err.(*exec.ExitError); ok && s.name == "listeners" && exit.ExitCode() == 1 && len(exit.Stderr) == 0 {
				s.failed = false
			}
			done <- struct{}{}
		}(&sources[i])
	}
	configs, skipped := startupConfigs(ctx)
	for range sources {
		<-done
	}
	snapshot := Snapshot{Unavailable: make(map[string]bool)}
	output := map[string]string{}
	for _, s := range sources {
		if s.failed {
			snapshot.Unavailable[s.name] = true
		}
		output[s.name] = s.output
	}
	snapshot.StartupWarning = skipped
	snapshot.Brew = lines(output["Homebrew"])
	snapshot.Docker = lines(output["Docker"])
	snapshot.combine(output, configs)
	return snapshot
}

func lines(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.Split(strings.TrimSpace(s), "\n")
}

type config struct {
	Label     string
	KeepAlive any
	Path      string `plist:"-"`
}

func startupConfigs(ctx context.Context) (map[string]config, bool) {
	dirs := []string{"/Library/LaunchAgents", "/Library/LaunchDaemons"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Library/LaunchAgents"))
	}
	result := map[string]config{}
	skipped := false
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			skipped = true
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return result, true
			}
			if !strings.HasSuffix(entry.Name(), ".plist") {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
				skipped = true
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				skipped = true
				continue
			}
			var c config
			if _, err := plist.Unmarshal(data, &c); err != nil || c.Label == "" {
				skipped = true
				continue
			}
			c.Path = path
			result[c.Label] = c
		}
	}
	return result, skipped
}

func (c config) description() string {
	if c.Path == "" {
		return ""
	}
	mode := "off"
	switch v := c.KeepAlive.(type) {
	case bool:
		if v {
			mode = "on"
		}
	case map[string]any:
		mode = "conditional"
	}
	return "  KeepAlive " + mode + "  " + c.Path
}

func (s *Snapshot) combine(output map[string]string, configs map[string]config) {
	processes := map[string]*Process{}
	lookup := func(pid string) *Process {
		if processes[pid] == nil {
			processes[pid] = &Process{PID: pid}
		}
		return processes[pid]
	}
	for _, line := range lines(output["processes"]) {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		p := lookup(fields[0])
		p.Parent, p.Elapsed, p.Command = fields[1], fields[2], strings.Join(fields[3:], " ")
		p.Name = filepath.Base(fields[3])
	}
	for _, line := range lines(output["executables"]) {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		p := processes[fields[0]]
		if p != nil {
			p.Executable = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), p.PID))
			p.Name = filepath.Base(p.Executable)
		}
	}
	mergeSockets(output["TCP"], lookup)
	mergeSockets(output["UDP"], lookup)
	for _, key := range []string{"listeners", "directories"} {
		var p *Process
		for _, line := range lines(output[key]) {
			if len(line) < 2 {
				continue
			}
			value := line[1:]
			if line[0] == 'p' {
				p = processes[value]
				if key == "listeners" {
					p = lookup(value)
				}
			} else if p != nil {
				switch line[0] {
				case 'c':
					if p.Name == "" {
						p.Name = value
					}
				case 'n':
					if key == "directories" {
						p.Directory = value
					} else if !slices.Contains(p.Addresses, value) {
						p.Addresses = append(p.Addresses, value)
					}
				}
			}
		}
	}
	var unconfigured []string
	for _, line := range lines(output["launchctl"]) {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] == "PID" {
			continue
		}
		label := fields[2]
		c := configs[label]
		row := fmt.Sprintf("%s  PID %s  exit %s%s", label, fields[0], fields[1], c.description())
		if c.Path != "" {
			s.Startup = append(s.Startup, row)
		} else {
			unconfigured = append(unconfigured, row)
		}
		if pid, err := strconv.Atoi(fields[0]); err == nil && pid > 0 {
			p := lookup(fields[0])
			if p.Name == "" {
				p.Name = label
			}
			p.Job = label
			p.Persistent = c.KeepAlive == true
		}
		delete(configs, label)
	}
	for label, c := range configs {
		s.Startup = append(s.Startup, label+"  unlisted"+c.description())
	}
	slices.Sort(s.Startup)
	slices.Sort(unconfigured)
	s.Startup = append(s.Startup, unconfigured...)
	for _, p := range processes {
		s.Processes = append(s.Processes, *p)
	}
	slices.SortFunc(s.Processes, func(a, b Process) int {
		if (len(a.Addresses) > 0) != (len(b.Addresses) > 0) {
			if len(a.Addresses) > 0 {
				return -1
			}
			return 1
		}
		x, _ := strconv.Atoi(a.PID)
		y, _ := strconv.Atoi(b.PID)
		return x - y
	})
}

func (p Process) Class() string {
	name := strings.ToLower(p.Name)
	cmd := strings.ToLower(p.Command)
	switch {
	case name == "postgres" || name == "postmaster" || name == "redis-server" || strings.HasPrefix(name, "rabbitmq") || (name == "beam.smp" && strings.Contains(cmd, "rabbit")):
		return "Infrastructure service"
	case p.Persistent:
		return "Persistent background service"
	case strings.HasPrefix(p.Executable, "/System/"), strings.HasPrefix(p.Executable, "/usr/libexec/"), strings.HasPrefix(p.Executable, "/usr/sbin/"), strings.HasPrefix(p.Job, "com.apple."), p.PID == "1":
		return "macOS system component"
	case strings.HasPrefix(p.Executable, "/Applications/"):
		return "Installed application or helper"
	case strings.HasPrefix(name, "next-server") || (name == "node" || strings.HasPrefix(name, "python") || name == "bun" || name == "deno") && (len(p.Addresses) > 0 || strings.Contains(cmd, "next dev") || strings.Contains(cmd, "http.server") || strings.Contains(cmd, "runserver") || strings.Contains(cmd, "/vite")):
		return "Development server"
	case strings.HasPrefix(p.Executable, "/Users/") && strings.HasPrefix(p.Executable, strings.TrimSuffix(p.Directory, "/")+"/") && p.Directory != "" && p.Directory != "/":
		return "Project-related process"
	}
	if p.Job != "" {
		return "Background service"
	}
	return "Other process"
}
