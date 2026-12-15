package services

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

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
			{Name: "node", PID: "1", Directory: "/Users/me/demo", Addresses: []string{"*:3000"}, Command: "node private.js"},
			{Name: "worker", PID: "2"},
		},
		Brew: []string{"redis started"}, Startup: []string{"local.job"}, Docker: []string{"web container"},
	})
	p.Draw(screen)
	text := p.body.GetText(true)
	if strings.Contains(text, "Homebrew") || !strings.Contains(text, "demo · node") || !strings.Contains(text, "*:3000") || strings.Contains(text, "worker") || strings.Contains(text, "private.js") {
		t.Fatal(text)
	}
	for _, step := range []struct {
		key  rune
		want string
	}{{'c', "private.js"}, {'2', "worker"}, {'3', "Homebrew unavailable"}, {'3', "redis started"}, {'4', "local.job"}, {'5', "web container"}} {
		p.Handle(step.key)
		p.Draw(screen)
		if !strings.Contains(p.body.GetText(true), step.want) {
			t.Fatalf("missing %q on %c", step.want, step.key)
		}
	}
}
