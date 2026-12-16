// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"image/color"
	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/hud"
	"rimworld-go/internal/adapters/inbound/ebiten/hudlayout"
	"rimworld-go/internal/adapters/inbound/ebiten/inspector"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	wizardpkg "rimworld-go/internal/adapters/inbound/ebiten/wizard"
	"strconv"
	"strings"

	ebiten "github.com/hajimehoshi/ebiten/v2"

	"rimworld-go/internal/adapters/inbound/ebiten/ids"
	"rimworld-go/internal/adapters/inbound/ebiten/windows"
	"rimworld-go/internal/adapters/inbound/ebiten/worldview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/look"
	"rimworld-go/internal/domain/pawn/medcare"
)

// windows.Set owns the colony's main-tab windows (ARCH-005 wave 5.3);
// windowsHost is the root's side of windows.Host and windows.Labels, and
// newWindows builds the feature for NewApp. The aliases and one-line
// wrappers below keep the root's other call sites unchanged until the
// sweep (SOLID_GO.md §11).

type windowsHost struct{ a *App }

var (
	_ windows.Host   = windowsHost{}
	_ windows.Labels = windowsHost{}
	_ windows.Shell  = windowsShell{}
)

// windowsShell is the feature's view of the App: the ports roles plus its Host.
type windowsShell struct {
	shell
	windowsHost
}

func newWindows(a *App) *windows.Set {
	return windows.New(windowsShell{a.shell, windowsHost{a}})
}

// ---- windows.Host

func (h windowsHost) Env() windows.Env {
	a := h.a
	e := windows.Env{Items: a.cfg.Content.Items, SourceOf: a.cfg.Content.SourceOf, Picks: a.sel}
	if r := a.renderer; r != nil {
		e.Game, e.ViewedMap = r.game, r.game.ViewedMap()
	}
	return e
}

func (h windowsHost) WindowRect() gfx.Rect { return h.a.hud().Window }

func (h windowsHost) CenterOnMap(wx, wy float64) {
	if h.a.renderer != nil {
		h.a.centerOnMap(wx, wy)
	}
}

func (h windowsHost) AreaDropdown(id string, r gfx.Rect, ref int, pick func(ref int)) {
	h.a.arch.Areas.Dropdown(id, r, ref, pick)
}

func (h windowsHost) ManageAreas() { h.a.arch.Areas.OpenManager() }

func (h windowsHost) Float(x, y float32, opts []game.OrderOption) {
	if opts == nil {
		h.a.ord.CloseFloat()
		return
	}
	h.a.ord.OpenPick(x, y, false, opts, func(i int) { h.a.shell.Enqueue(opts[i].Cmd) })
}

// ---- worldview.Host: the full-screen world view (MAP-2)

// worldHost is the root's side of worldview.Host.
type worldHost struct{ a *App }

var _ worldview.Shell = worldShell{}

// worldShell is the view's view of the App: the ports roles plus its Host.
type worldShell struct {
	shell
	worldHost
}

func newWorldView(a *App) *worldview.View {
	return worldview.New(worldShell{a.shell, worldHost{a}})
}

func (h worldHost) Env() worldview.Env {
	a := h.a
	e := worldview.Env{Art: a.art}
	if r := a.renderer; r != nil {
		e.Game = r.game
	}
	if a.ng != nil {
		e.Planet = a.ng.Planet
	}
	return e
}

func (h worldHost) Layout() hudlayout.Layout { return h.a.hud() }

func (h worldHost) ChromeHit(mx, my int) bool {
	sw, sh := h.a.size()
	return h.a.colonyChromeHit(mx, my, sw, sh)
}

func (h worldHost) FormCaravan(globePick func() int) { h.a.deal.OpenFormCaravan(globePick) }

// SettleReason asks the live game (a free function: Game is over its method
// budget, so a stub simulation has no answer).
func (h worldHost) SettleReason(id uint64) (string, bool) {
	if r := h.a.renderer; r != nil {
		if g, ok := r.game.(*game.Game); ok {
			return game.SettleReason(g, id), true
		}
	}
	return "", false
}

// ---- windows.Labels

func (h windowsHost) PawnLabel(p game.PawnView) string {
	return hud.PawnLabelIn(&h.a.shell.shellTexts, p)
}
func (h windowsHost) AnimalLabel(an game.AnimalView) string  { return inspector.AnimalLabel(an) }
func (h windowsHost) AnimalHealth(an game.AnimalView) string { return inspector.AnimalHealthCell(an) }
func (h windowsHost) CareShort(p medcare.Policy) string      { return inspector.CareShort(p) }

// FactionName is faction ref's name (ref 1 + its index; "" for none).
func (h windowsHost) FactionName(ref int) string {
	if r := h.a.renderer; r != nil {
		if fs := r.game.Factions(); ref >= 1 && ref <= len(fs) {
			return fs[ref-1].Name
		}
	}
	return ""
}

func (h windowsHost) Factions() []windows.Faction {
	rows := h.colonyRows()
	tr := &h.a.shell.shellTexts
	out := make([]windows.Faction, len(rows))
	for i, r := range rows {
		out[i] = windows.Faction{
			Name: r.Name, TypeLabel: r.TypeLabel, Tech: r.Tech, Goodwill: r.Goodwill, Relation: r.Relation,
			Standing: wizardpkg.RelationLabelIn(tr, r.Relation), Color: wizardpkg.RelationColor(r.Relation), Tip: wizardpkg.GoodwillTipIn(tr, r.FacRow),
			History: r.History, Events: r.Events, Enemies: r.Enemies, Leader: r.Leader, Settlements: r.Settlements,
		}
	}
	return out
}

func (h windowsHost) DrawAnimalIcon(dst *ebiten.Image, an game.AnimalView, x, y, size float64) {
	if r := h.a.renderer; r != nil {
		inspector.DrawAnimalIcon(dst, r.art, an, x, y, size)
	}
}

func (h windowsHost) DrawPassion(dst *ebiten.Image, p int, x, y, size float64, st gfx.TextStyle, ty float64) {
	h.a.insp.Tabs().DrawPassion(dst, p, x, y, size, st, ty)
}

func (h windowsHost) DrawWorkStatus(dst *ebiten.Image, p game.PawnView, x, y, size float32) {
	h.a.chrome.Bar().DrawStatusMark(dst, p, x, y, size)
}

func (h windowsHost) DrawPortrait(dst *ebiten.Image, l look.Look, x, y, w, ht float64) bool {
	return drawLookPortrait(dst, h.a.art, l, x, y, w, ht)
}

// colonyRows are the live Factions table rows (none off the colony).
func (h windowsHost) colonyRows() []colFacRow {
	if h.a.renderer == nil {
		return nil
	}
	return colonyFactionRows(h.a.renderer.game.Factions())
}

// ---- the Factions table's rows: the wizard's table over the live read
// model. This glue joins two features, so it stays at the root.

// colFacRow is one table row and the faction's detail.
type colFacRow struct {
	wizardpkg.FacRow
	History []int
	Events  []string
	Enemies []string // EAI-015
}

// relationOfView maps the read model's relation word to the domain value.
func relationOfView(s string) faction.Relation {
	switch s {
	case "hostile":
		return faction.Hostile
	case "friendly":
		return faction.Friendly
	}
	return faction.Neutral
}

// accentOfView parses a "#rrggbb" accent; a bad value gives the neutral
// text colour.
func accentOfView(hex string) color.NRGBA {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) == 6 {
		if v, err := strconv.ParseUint(hex, 16, 32); err == nil {
			return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xFF}
		}
	}
	return color.NRGBA{R: uikit.TextDim.R, G: uikit.TextDim.G, B: uikit.TextDim.B, A: 0xFF}
}

// colonyFactionRows turns the read model into table rows: the visible
// factions in world order, then the always-present Swarm, as in the setup
// dialog. Hidden factions (the colony itself) are left out.
func colonyFactionRows(views []game.FactionView) []colFacRow {
	rows := make([]colFacRow, 0, len(views)+1)
	for _, v := range views {
		if v.Hidden {
			continue
		}
		r := wizardpkg.FacRow{
			ID: v.ID, Name: v.Name, TypeLabel: v.Type, Goodwill: v.Goodwill,
			Relation: relationOfView(v.Relation), Settlements: v.Settlements, Tech: v.Tech,
			Emblem: v.Emblem, Accent: accentOfView(v.Accent), Capital: -1,
		}
		if v.Leader != "" {
			r.Leader = strings.TrimSpace(v.LeaderTitle + " " + v.Leader)
		}
		hist := make([]int, len(v.History))
		for i, h := range v.History {
			hist[i] = int(h)
		}
		rows = append(rows, colFacRow{FacRow: r, History: hist, Events: v.Events, Enemies: v.Enemies})
	}
	for _, s := range wizardpkg.FactionRows(nil) { // the Swarm
		rows = append(rows, colFacRow{FacRow: s})
	}
	return rows
}

// ---- the HUD's tab buttons for the windows (the HUD draws them; these
// widgets answer their clicks)

// tabWidget declares the widget of the HUD tab id (when enabled) that runs
// click; tip carries the button's hover card over.
func (a *App) tabWidget(sw, sh int, id string, tip bool, click func()) {
	for _, b := range a.chrome.Tabs().Buttons(sw, sh) {
		if b.ID != id || b.Disabled {
			continue
		}
		w := uikit.Widget{ID: b.ID, Label: b.Label, R: gfx.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}, Click: click}
		if tip {
			w.Tip = b.Tip
		}
		a.uiSt().Add(w)
	}
}

func (a *App) assignTabUI(sw, sh int) {
	a.tabWidget(sw, sh, ids.TabAssign, false, a.win.Assign().Toggle)
}
func (a *App) historyTabUI(sw, sh int) {
	a.tabWidget(sw, sh, ids.TabHistory, false, a.win.History().Toggle)
}
func (a *App) factionsTabUI(sw, sh int) {
	a.tabWidget(sw, sh, ids.TabFactions, false, a.win.Factions().Toggle)
	a.tabWidget(sw, sh, ids.TabQuests, false, a.win.Quests().Toggle) // QST-138
	a.tabWidget(sw, sh, ids.TabPlugins, false, a.win.PluginPanels().Toggle)
}
func (a *App) worldTabUI(sw, sh int) { a.tabWidget(sw, sh, ids.TabWorld, false, a.world.Toggle) }

// mainWindowUI declares the Animals tab button's toggle (the app's toggle
// does not know Wildlife) and the open window's kit parts.
func (a *App) mainWindowUI(sw, sh int) {
	if a.renderer == nil {
		return
	}
	a.tabWidget(sw, sh, ids.TabAnimals, true, a.win.ToggleAnimals)
	a.win.Declare()
}

// ---- window wrappers

// ---- aliases
