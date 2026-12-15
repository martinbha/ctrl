package services

import (
	"net"
	"slices"
	"strconv"
	"strings"
)

// Darwin netstat reports host.port even for IPv6. Newer versions include
// a process:pid column with spaces in the name. Older releases print pid.
func mergeSockets(output string, lookup func(string) *Process) {
	for _, line := range lines(output) {
		f := strings.Fields(line)
		if len(f) < 10 || f[4] != "*.*" {
			continue
		}
		udp := strings.HasPrefix(f[0], "udp")
		if !udp && (!strings.HasPrefix(f[0], "tcp") || f[5] != "LISTEN") {
			continue
		}
		dot := strings.LastIndexByte(f[3], '.')
		if dot <= 0 {
			continue
		}
		port := f[3][dot+1:]
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			continue
		}
		// After the optional TCP state, skip the byte counters and watermarks.
		start := 9
		if !udp {
			start++
		}
		if len(f) <= start {
			continue
		}
		pid, name := f[start], ""
		if _, err := strconv.Atoi(pid); err != nil {
			pid = ""
			for i := start; i < len(f); i++ {
				if j := strings.LastIndexByte(f[i], ':'); j >= 0 {
					pid = f[i][j+1:]
					name = strings.TrimSuffix(strings.Join(f[start:i+1], " "), ":"+pid)
					break
				}
			}
		}
		if n, err := strconv.Atoi(pid); err != nil || n <= 0 {
			continue
		}
		p := lookup(pid)
		if p.Name == "" {
			p.Name = name
		}
		addr := net.JoinHostPort(f[3][:dot], port)
		list := &p.Addresses
		if udp {
			list = &p.UDP
		}
		if !slices.Contains(*list, addr) {
			*list = append(*list, addr)
		}
	}
}
