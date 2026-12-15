package services

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rivo/tview"

	"github.com/martinbhatta/ctrl/internal/probes/services"
	"github.com/martinbhatta/ctrl/internal/theme"
)

type Panel struct {
	*tview.Flex
	body, keys *tview.TextView
	pages      *tview.Pages
	table      *tview.Table
	selected   *services.Process
	snapshot   services.Snapshot
	tab        int
	commands   bool
	loading    bool
}

func NewPanel() *Panel {
	p := &Panel{Flex: tview.NewFlex().SetDirection(tview.FlexRow), body: tview.NewTextView().SetDynamicColors(true).SetWordWrap(true)}
	tabs := tview.NewTextView().SetText("1 Ports  2 Proc  3 Brew  4 Startup  5 Docker  6 Jobs").SetTextAlign(tview.AlignCenter)
	p.keys = tview.NewTextView().SetTextAlign(tview.AlignCenter)
	p.keys.SetTextColor(theme.ColorMuted)
	p.table = tview.NewTable().SetSelectable(true, false).SetFixed(1, 0)
	p.pages = tview.NewPages().AddPage("text", p.body, true, true).AddPage("table", p.table, true, false)
	p.AddItem(tabs, 1, 0, false).AddItem(p.pages, 0, 1, true).AddItem(p.keys, 1, 0, false)
	return p
}

func (p *Panel) Loading() {
	p.loading = true
	p.render()
}

func (p *Panel) SetSnapshot(s services.Snapshot) {
	p.snapshot = s
	p.loading = false
	p.render()
}

func (p *Panel) Handle(key rune) {
	switch {
	case key >= '1' && key <= '6':
		p.tab = int(key - '1')
		p.render()
	case key == 'c' && !p.loading:
		p.details(true)
	}
}

func (p *Panel) Back() bool {
	if p.selected == nil {
		return false
	}
	p.selected = nil
	p.commands = false
	p.showTable()
	return true
}

func (p *Panel) Toggle() {
	if !p.Back() && !p.loading {
		p.details(false)
	}
}

func (p *Panel) details(toggleCommand bool) {
	if p.selected == nil {
		if page, _ := p.pages.GetFrontPage(); page != "table" {
			return
		}
		row, _ := p.table.GetSelection()
		proc, ok := p.table.GetCell(row, 0).GetReference().(*services.Process)
		if !ok {
			return
		}
		p.selected = proc
	}
	if toggleCommand {
		p.commands = !p.commands
	}
	var b strings.Builder
	writeProcess(&b, *p.selected, p.commands)
	theme.Box(p.body.Box, "SERVICE DETAILS")
	p.body.SetText(b.String()).ScrollToBeginning()
	p.keys.SetText("↑↓ scroll   c command   Enter/Esc back")
	p.pages.SwitchToPage("text")
}

func (p *Panel) render() {
	p.selected = nil
	p.commands = false
	title := []string{"PORTS", "PROCESSES", "HOMEBREW SERVICES", "LAUNCH AGENTS & DAEMONS", "DOCKER CONTAINERS", "RUNNING LAUNCH JOBS"}[p.tab]
	p.pages.SwitchToPage("text")
	p.keys.SetText("↑↓ scroll   r refresh   Esc back")
	theme.Box(p.body.Box, "SERVICES / "+title)
	p.body.ScrollToBeginning()
	if p.loading {
		p.body.SetText("[gray]Checking local services…[-]")
		return
	}
	sources := []string{"TCP", "UDP", "listeners", "directories", "processes", "executables", "launchctl"}
	if p.tab >= 2 && p.tab <= 4 {
		sources = []string{[]string{"Homebrew", "launchctl", "Docker"}[p.tab-2]}
	}
	var b strings.Builder
	for _, source := range sources {
		if p.snapshot.Unavailable[source] {
			fmt.Fprintf(&b, "[yellow]%s unavailable[-]\n", source)
		}
	}
	if p.tab < 2 || p.tab == 5 {
		p.inventory(title, b.String())
		return
	}
	if p.tab == 3 && len(p.snapshot.StartupIssues) > 0 {
		fmt.Fprintf(&b, "[yellow]Skipped startup entries (%d)[-]\n", len(p.snapshot.StartupIssues))
		for _, issue := range p.snapshot.StartupIssues {
			b.WriteString(tview.Escape(issue) + "\n")
		}
		b.WriteByte('\n')
	}
	rows := [][]string{p.snapshot.Brew, p.snapshot.Startup, p.snapshot.Docker}[p.tab-2]
	count := len(rows)
	if p.tab == 2 && count > 0 && strings.HasPrefix(rows[0], "Name ") {
		count--
	}
	theme.Box(p.body.Box, fmt.Sprintf("%s · %d", title, count))
	if len(rows) == 0 {
		b.WriteString("No entries reported.")
	}
	for _, row := range rows {
		b.WriteString(tview.Escape(row) + "\n")
	}
	p.body.SetText(b.String())
}

func (p *Panel) showTable() {
	p.keys.SetText("↑↓ move  Enter details  c cmd  r refresh  Esc back")
	p.pages.SwitchToPage("table")
}

func (p *Panel) inventory(title, warnings string) {
	groups := map[string][]*services.Process{}
	count := 0
	for i := range p.snapshot.Processes {
		proc := &p.snapshot.Processes[i]
		if (p.tab == 0 && len(proc.Addresses)+len(proc.UDP) == 0) || (p.tab == 5 && proc.Job == "") {
			continue
		}
		class := proc.Class()
		groups[class] = append(groups[class], proc)
		count++
	}
	if count == 0 {
		theme.Box(p.body.Box, title+" · 0")
		p.body.SetText(warnings + "No matching processes reported.")
		return
	}
	theme.Box(p.table.Box, fmt.Sprintf("%s · %d", title, count))
	p.table.Clear()
	row := 0
	label := func(text string) {
		p.table.SetCell(row, 0, tview.NewTableCell(text).SetSelectable(false).SetMaxWidth(23))
		row++
	}
	header := "Process / project"
	if p.tab == 5 {
		header = "Launch job"
	}
	for col, text := range []string{header, "PID", "TCP", "UDP"} {
		p.table.SetCell(0, col, tview.NewTableCell(text).SetSelectable(false).SetTextColor(theme.ColorMuted))
	}
	row++
	for _, warning := range strings.Split(warnings, "\n") {
		if warning != "" {
			label(warning)
		}
	}
	first := row + 1
	for _, group := range []struct{ class, label string }{
		{"Development server", "Development"},
		{"Project-related process", "Projects"},
		{"Infrastructure service", "Infrastructure"},
		{"Persistent background service", "Persistent"},
		{"Background service", "Background"},
		{"Installed application or helper", "Applications"},
		{"macOS system component", "macOS"},
		{"Other process", "Other"},
	} {
		items := groups[group.class]
		if len(items) == 0 {
			continue
		}
		label(fmt.Sprintf("[green::b]%s · %d[::-]", group.label, len(items)))
		for _, proc := range items {
			name := processName(*proc)
			if p.tab == 5 {
				name = proc.Job
			}
			p.table.SetCell(row, 0, tview.NewTableCell(tview.Escape(name)).SetMaxWidth(21).SetExpansion(2).SetReference(proc))
			p.table.SetCell(row, 1, tview.NewTableCell(tview.Escape(proc.PID)).SetAlign(tview.AlignRight))
			for i, addrs := range [][]string{proc.Addresses, proc.UDP} {
				p.table.SetCell(row, i+2, tview.NewTableCell(ports(addrs)).SetMaxWidth(10).SetExpansion(1))
			}
			row++
		}
	}
	p.table.Select(first, 0).SetOffset(0, 0)
	p.showTable()
}

func ports(addrs []string) string {
	var ports []string
	for _, addr := range addrs {
		port := addr[strings.LastIndexByte(addr, ':')+1:]
		if !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	if len(ports) == 0 {
		return "[gray]–[-]"
	}
	return tview.Escape(strings.Join(ports, ", "))
}

func processName(p services.Process) string {
	if p.Name == "" {
		return "Unknown"
	}
	if p.Directory != "" && p.Directory != "/" && (p.Class() == "Development server" || p.Class() == "Project-related process") {
		return filepath.Base(p.Directory) + " · " + p.Name
	}
	return p.Name
}

func writeProcess(b *strings.Builder, p services.Process, commands bool) {
	fmt.Fprintf(b, "[green::b]%s[::-]  PID %s\n", tview.Escape(processName(p)), tview.Escape(p.PID))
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
	detail("TCP", strings.Join(p.Addresses, ", "))
	detail("UDP", strings.Join(p.UDP, ", "))
	detail("cwd", p.Directory)
	detail("exec", p.Executable)
	detail("job", p.Job)
	if commands {
		detail("cmd", p.Command)
	}
	b.WriteByte('\n')
}
