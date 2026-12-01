package main

import (
	"gioui.org/layout"

	"github.com/kairos-io/sengu/pkg/guikit"
	"github.com/kairos-io/sengu/pkg/i18n"
)

// The BOOT MENU section of the Updates page: GRUB's menu, where the previous
// system and the recovery system are chosen, is hidden at start (the daemon's
// BootMenuStatus); an administrator can show it at every start. It is on this
// page because the menu is how the previous system starts.

// bootMenuInput is what the section is drawn from.
type bootMenuInput struct {
	Admin, Loaded bool
	Err           string
	Menu          BootMenu
}

// bootMenuView is the section: hidden when the daemon says nothing (an old
// daemon, or none), else the row's line, its button and a hint.
type bootMenuView struct {
	Hidden            bool
	Sub, Toggle, Hint string
	Enabled           bool
}

func bootMenuViewOf(in bootMenuInput) bootMenuView {
	switch {
	case !in.Loaded:
		return bootMenuView{Hidden: true}
	case in.Err != "":
		return bootMenuView{Sub: in.Err}
	case !in.Menu.Available && in.Menu.Reason == "":
		return bootMenuView{Hidden: true}
	case !in.Menu.Available:
		return bootMenuView{Sub: in.Menu.Reason}
	}
	v := bootMenuView{Enabled: in.Admin}
	if in.Menu.Show {
		v.Sub = i18n.T("Shown. The boot menu shows at every start, for a few seconds, before the system starts.")
		v.Toggle = i18n.T("Hide")
	} else {
		v.Sub = i18n.T("Hidden. The computer starts the system at once. To see the menu once, hold Shift or press Esc while the computer starts. After an update that does not start, the menu shows by itself.")
		v.Toggle = i18n.T("Show")
	}
	if !in.Admin {
		v.Hint = i18n.T("Only an administrator can change the boot menu.")
	}
	return v
}

// loadBootMenu reads the setting. Anyone may read it.
func (p *updatesPage) loadBootMenu() {
	u, d := p.u, p.u.hooks.Daemon
	if d == nil {
		return
	}
	u.async(func() {
		m, err := d.BootMenuStatus()
		u.mu.Lock()
		defer u.mu.Unlock()
		p.boot.Loaded = true
		p.boot.Err = ""
		if err != nil {
			p.boot.Err = i18n.Tf("Could not read the boot menu setting: %s", Describe(err))
			return
		}
		p.boot.Menu = m
	})
}

func (p *updatesPage) bootMenuInputLocked() bootMenuInput {
	in := p.boot
	in.Admin = p.u.sys.Admin
	return in
}

// setBootMenu shows or hides the menu and reads the setting again.
func (p *updatesPage) setBootMenu(show bool) {
	u, d := p.u, p.u.hooks.Daemon
	if d == nil || !u.sys.Admin {
		return
	}
	u.mu.Lock()
	p.bootWorking = true
	u.mu.Unlock()
	u.async(func() {
		err := d.SetBootMenu(show)
		u.mu.Lock()
		p.bootWorking = false
		u.mu.Unlock()
		if err != nil {
			u.tell(i18n.T("Boot menu"), Describe(err))
		}
		p.loadBootMenu()
	})
}

// updateBootMenuClicks handles the section's button.
func (p *updatesPage) updateBootMenuClicks(gtx layout.Context) {
	u := p.u
	u.mu.Lock()
	v, show, working := bootMenuViewOf(p.bootMenuInputLocked()), p.boot.Menu.Show, p.bootWorking
	u.mu.Unlock()
	if p.bootToggle.Clicked(gtx) && v.Enabled && v.Toggle != "" && !working {
		p.setBootMenu(!show)
	}
}

// bootMenuSection is the BOOT MENU heading and its row, or nil.
func (p *updatesPage) bootMenuSection() layout.Widget {
	u := p.u
	u.mu.Lock()
	v, working := bootMenuViewOf(p.bootMenuInputLocked()), p.bootWorking
	u.mu.Unlock()
	if v.Hidden {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		var c col
		c.add(u.caps(i18n.T("Boot menu")))
		c.gap(10)
		var as []guikit.Action
		if v.Toggle != "" {
			as = append(as, guikit.Action{Click: &p.bootToggle, Kind: guikit.ButtonSecondary, Label: v.Toggle,
				Disabled: !v.Enabled || working})
		}
		c.add(u.group(u.actionRow("bootmenu", i18n.T("Show the boot menu at start"), v.Sub, nil, as...)))
		if v.Hint != "" {
			c.gap(8)
			c.add(u.dim(v.Hint))
		}
		return c.layout(gtx)
	}
}
