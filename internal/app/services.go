package app

import (
	"context"

	"github.com/gdamore/tcell/v2"

	"github.com/martinbhatta/ctrl/internal/probes/services"
	serviceswidget "github.com/martinbhatta/ctrl/internal/widgets/services"
)

const servicesPageName = "services"

func (d *Dashboard) showServices() {
	d.services = serviceswidget.NewPanel()
	d.pages.AddPage(servicesPageName, d.services, true, true)
	d.app.SetFocus(d.services)
	d.refreshServices()
}

func (d *Dashboard) refreshServices() {
	if d.cancelServices != nil {
		return
	}
	panel := d.services
	panel.Loading()
	ctx, cancel := context.WithCancel(context.Background())
	d.cancelServices = cancel
	go func() {
		defer cancel()
		snapshot := services.Check(ctx)
		if ctx.Err() != nil {
			return
		}
		d.app.QueueUpdateDraw(func() {
			if d.services == panel {
				d.cancelServices = nil
				panel.SetSnapshot(snapshot)
			}
		})
	}()
}

func (d *Dashboard) handleServicesKey(event *tcell.EventKey) *tcell.EventKey {
	switch {
	case event.Key() == tcell.KeyCtrlC:
		if d.cancelServices != nil {
			d.cancelServices()
		}
		d.app.Stop()
	case event.Key() == tcell.KeyEnter:
		d.services.Toggle()
	case event.Key() == tcell.KeyEscape && d.services.Back():
		return nil
	case event.Key() == tcell.KeyEscape || event.Rune() == 'q' || event.Rune() == 's':
		if d.cancelServices != nil {
			d.cancelServices()
			d.cancelServices = nil
		}
		d.pages.RemovePage(servicesPageName)
		d.services = nil
		d.app.SetFocus(d.todos.Primitive())
	case event.Rune() == 'r':
		d.refreshServices()
	case event.Key() == tcell.KeyRune:
		d.services.Handle(event.Rune())
	default:
		return event
	}
	return nil
}
