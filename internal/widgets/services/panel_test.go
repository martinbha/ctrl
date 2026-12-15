package services

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/martinbhatta/ctrl/internal/probes/services"
)

func TestServiceTabs(t *testing.T) {
	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(52, 16)
	p := NewPanel()
	p.SetRect(0, 0, 52, 16)
	p.SetSnapshot(services.Snapshot{
		Unavailable: map[string]bool{"Homebrew": true},
		Processes: []services.Process{
			{Name: "node", PID: "11", Directory: "/Users/me/demo", Addresses: []string{"*:3000"}, Command: "node private.js"},
			{Name: "worker", PID: "2", Job: "local.worker"},
			{Name: "agent", PID: "3", UDP: []string{"*:5353"}},
		},
		StartupIssues: []string{"test.plist — missing Label"},
		Brew:          []string{"redis started"}, Startup: []string{"local.job"}, Docker: []string{"web container"},
	})
	p.Draw(screen)
	screenText := func() string {
		p.Draw(screen)
		var b strings.Builder
		for y := 0; y < 16; y++ {
			for x := 0; x < 52; x++ {
				r, _, _, _ := screen.GetContent(x, y)
				b.WriteRune(r)
			}
			b.WriteByte('\n')
		}
		return b.String()
	}
	text := screenText()

	for _, want := range []string{"PORTS · 2", "demo · node", "3000", "5353", "6 Jobs"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	for _, hidden := range []string{"Homebrew", "worker", "private.js", "missing Label"} {
		if strings.Contains(text, hidden) {
			t.Fatal(text)
		}
	}
	p.Toggle()
	if text := screenText(); !strings.Contains(text, "*:3000") || strings.Contains(text, "private.js") {
		t.Fatal(text)
	}
	p.Handle('c')
	if !strings.Contains(screenText(), "private.js") || !p.Back() {
		t.Fatal("command or back failed")
	}
	p.Toggle()
	if strings.Contains(screenText(), "private.js") {
		t.Fatal("command still visible")
	}
	p.Back()
	app := tview.NewApplication()
	app.SetFocus(p)
	p.InputHandler()(tcell.NewEventKey(tcell.KeyDown, 0, 0), func(x tview.Primitive) { app.SetFocus(x) })
	p.Toggle()
	if text := screenText(); !strings.Contains(text, "*:5353") {
		t.Fatal(text)
	}
	for _, step := range []struct {
		key  rune
		want string
	}{
		{'2', "worker"}, {'3', "Homebrew unavailable"}, {'3', "redis started"}, {'4', "local.job"}, {'4', "missing Label"}, {'5', "web container"}, {'6', "local.worker"},
	} {
		p.Handle(step.key)
		if text := screenText(); !strings.Contains(text, step.want) {
			t.Fatalf("missing %q on %c\n%s", step.want, step.key, text)
		}
	}
}
