package services

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rivo/tview"

	"github.com/martinbhatta/ctrl/internal/probes/services"
	"github.com/martinbhatta/ctrl/internal/theme"
)

type Panel struct {
	*tview.Flex
	body     *tview.TextView
	snapshot services.Snapshot
	tab      int
	commands bool
	loading  bool
}

func NewPanel() *Panel {
	p := &Panel{Flex: tview.NewFlex().SetDirection(tview.FlexRow), body: tview.NewTextView().SetDynamicColors(true).SetWordWrap(true)}
	tabs := tview.NewTextView().SetText("1 Ports  2 Processes  3 Brew  4 Startup  5 Docker").SetTextAlign(tview.AlignCenter)
	keys := tview.NewTextView().SetText("↑↓ scroll   c commands   r refresh   Esc back").SetTextAlign(tview.AlignCenter)
	keys.SetTextColor(theme.ColorMuted)
	p.AddItem(tabs, 1, 0, false).AddItem(p.body, 0, 1, true).AddItem(keys, 1, 0, false)
	return p
}

func (p *Panel) Loading() {
	p.loading = true
	p.commands = false
	p.render()
}

func (p *Panel) SetSnapshot(s services.Snapshot) {
	p.snapshot = s
	p.loading = false
	p.render()
}

func (p *Panel) Handle(key rune) {
	switch {
	case key >= '1' && key <= '5':
		p.tab = int(key - '1')
	case key == 'c' && p.tab < 2 && !p.loading:
		p.commands = !p.commands
	default:
		return
	}
	p.render()
}

func (p *Panel) render() {
	title := []string{"TCP LISTENERS", "PROCESSES", "HOMEBREW SERVICES", "LAUNCH AGENTS & DAEMONS", "DOCKER CONTAINERS"}[p.tab]
	theme.Box(p.body.Box, "SERVICES / "+title)
	p.body.ScrollToBeginning()
	if p.loading {
		p.body.SetText("[gray]Checking local services…[-]")
		return
	}
	var b strings.Builder
	sources := [][]string{
		{"listeners", "directories", "processes", "executables", "launchctl"},
		{"processes", "directories", "executables", "listeners", "launchctl"},
		{"Homebrew"}, {"launchctl"}, {"Docker"},
	}
	for _, source := range sources[p.tab] {
		if p.snapshot.Unavailable[source] {
			fmt.Fprintf(&b, "[yellow]%s unavailable[-]\n", source)
		}
	}
	if p.tab == 3 && len(p.snapshot.StartupIssues) > 0 {
		fmt.Fprintf(&b, "[yellow]Skipped startup entries (%d)[-]\n", len(p.snapshot.StartupIssues))
		for _, issue := range p.snapshot.StartupIssues {
			b.WriteString(tview.Escape(issue) + "\n")
		}
		b.WriteByte('\n')
	}
	if p.tab < 2 {
		count := 0
		for _, proc := range p.snapshot.Processes {
			if p.tab == 0 && len(proc.Addresses) == 0 {
				continue
			}
			writeProcess(&b, proc, p.commands)
			count++
		}
		if count == 0 {
			b.WriteString("No matching processes reported.")
		}
	} else {
		rows := [][]string{p.snapshot.Brew, p.snapshot.Startup, p.snapshot.Docker}[p.tab-2]
		if len(rows) == 0 {
			b.WriteString("No entries reported.")
		}
		for _, row := range rows {
			b.WriteString(tview.Escape(row) + "\n")
		}
	}
	p.body.SetText(b.String())
}

func writeProcess(b *strings.Builder, p services.Process, commands bool) {
	name := p.Name
	if p.Directory != "" && p.Directory != "/" && (len(p.Addresses) > 0 || p.Class() == "Project-related process") {
		name = filepath.Base(p.Directory) + " · " + name
	}
	fmt.Fprintf(b, "[green::b]%s[::-]  [aqua]%s[-]  PID %s\n", tview.Escape(name), tview.Escape(strings.Join(p.Addresses, ", ")), tview.Escape(p.PID))
	fmt.Fprintf(b, "  %s", p.Class())
	if p.Parent != "" {
		fmt.Fprintf(b, "  ·  PPID %s  ·  up %s", tview.Escape(p.Parent), tview.Escape(p.Elapsed))
	}
	b.WriteByte('\n')
	detail := func(label, value string) {
		if value != "" {
			fmt.Fprintf(b, "  [gray]%-5s[-] %s\n", label, tview.Escape(value))
		}
	}
	detail("cwd", p.Directory)
	detail("exec", p.Executable)
	detail("job", p.Job)
	if commands {
		detail("cmd", p.Command)
	}
	b.WriteByte('\n')
}
