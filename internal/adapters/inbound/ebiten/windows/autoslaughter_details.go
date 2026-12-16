// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"math"
	"strconv"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/herd"
	"rimworld-go/internal/domain/sim/command"
)

const AutoSlaughterDetailModalID = "colony.autoslaughter.details"
const AutoSlaughterApplyID = "autoslaughter.details.apply"
const AutoSlaughterResetID = "autoslaughter.details.reset"

func AutoSlaughterDetailsID(species string) string {
	return "autoslaughter." + species + ".details"
}

func AutoSlaughterDetailStepID(species string, field int, up bool) string {
	d := "dec"
	if up {
		d = "inc"
	}
	return "autoslaughter.detail." + species + "." + strconv.Itoa(field) + "." + d
}

func autoDetailedCaps(c game.AutoSlaughterView) [5]int {
	return [5]int{c.MaxTotal, c.MaxMales, c.MaxFemales, c.MaxYoungMales, c.MaxYoungFemales}
}

// original tuning: saturate at the command's integer bounds, with -1
// denoting an unlimited cap. Reuse the shared modifier step sizes.
func stepDetailedCap(v int, up bool, step int) (int, bool) {
	if up {
		if v >= math.MaxInt {
			return v, false
		}
		if v < 0 {
			return 0, true
		}
		return v + min(step, math.MaxInt-v), true
	}
	if v <= -1 {
		return v, false
	}
	return max(-1, v-step), true
}

func autoCapText(sh interface{ T(string) string }, v int) string {
	if v < 0 {
		return sh.T("none")
	}
	return strconv.Itoa(v)
}

// original tuning: reuse the five indexed caps and mode-1 command encoding.
func autoDetailedCommand(species string, c game.AutoSlaughterView, viewedMap game.MapID) command.Command {
	limits := autoDetailedCaps(c)
	return command.Command{
		Kind: command.SetAutoSlaughter, Name: species, Mode: 1, Map: uint32(viewedMap), MapSet: true,
		Count: limits[0], X: limits[1], Y: limits[2], X2: limits[3], Y2: limits[4],
		Enabled: c.AllowPregnant, Queue: c.AllowBonded,
	}
}

func autoPopulation(animals []game.AnimalView, species string, c game.AutoSlaughterView) herd.Population {
	var p herd.Population
	for _, a := range animals {
		if a.Species != species || a.CullCategory == 0 {
			continue
		}
		p.Add(int(a.CullCategory), (!a.Pregnant || c.AllowPregnant) && (a.BondID == 0 || c.AllowBonded), a.Designated)
	}
	return p
}

// A conversion starts with the old adult caps and a total equal to the
// current herd. For a combined young cap, the suggested split preserves
// its sum, allowing room for protected animals before assigning the rest.
// The player can review the split and all other limits before applying one command.
// original tuning: conversion defaults, not simulation rules.
func autoDraft(row autoRow, animals []game.AnimalView) game.AutoSlaughterView {
	if row.detailed {
		return row.settings
	}
	c := game.AutoSlaughterView{Species: row.species, Detailed: true, MaxMales: row.caps[0], MaxFemales: row.caps[1], MaxYoung: -1, MaxYoungMales: -1, MaxYoungFemales: -1}
	p := autoPopulation(animals, row.species, c)
	c.MaxTotal = p.Counts[0] + p.Marked
	if row.caps[2] >= 0 {
		protectedMales := p.Counts[3] - p.Eligible[3]
		protectedFemales := p.Counts[4] - p.Eligible[4]
		c.MaxYoungMales = min(row.caps[2], max(protectedMales, min(p.Counts[3], row.caps[2]-protectedFemales)))
		c.MaxYoungFemales = row.caps[2] - c.MaxYoungMales
	}
	return c
}

func (w Animals) autoOpenDetails(species string) {
	animals := w.tame()
	for _, row := range AutoRows(animals, w.sh.World().AutoSlaughter) {
		if row.species != species {
			continue
		}
		draft := autoDraft(row, animals)
		viewedMap := w.sh.Env().ViewedMap
		legacyYoung := -1
		if !row.detailed {
			legacyYoung = row.caps[2]
		}
		w.OpenKit(uikit.Modal{
			ID: AutoSlaughterDetailModalID, Title: w.sh.T("Detailed herd limits"),
			W: autoW, H: 460, Anchor: w.Anchor, // original tuning
			Draw: func(body gfx.Rect) { w.autoDetailBody(body, row.label, &draft, legacyYoung, viewedMap) },
		})
		return
	}
}

// original tuning: editor row, column and action-button geometry.
func (w Animals) autoDetailBody(body gfx.Rect, label string, c *game.AutoSlaughterView, legacyYoung int, viewedMap game.MapID) {
	if w.sh.Env().ViewedMap != viewedMap {
		w.OpenAutoSlaughter()
		return
	}
	k := w.kit()
	if k.Button("autoslaughter.details.back", gfx.Rect{X: body.Right() - 85, Y: body.Y - 2, W: 85, H: 24}, w.sh.T("Cancel"), uikit.BtnOpts{}) {
		w.OpenAutoSlaughter()
		return
	}
	k.Label(body.X, body.Y+5, uikit.FitText(label, gfx.Label, body.W-95), gfx.Label)
	// original tuning: keep the action row visible even when the game UI
	// is scaled up; the existing kit form clips and scrolls the editor.
	area := gfx.Rect{X: body.X, Y: body.Y + 28, W: body.W, H: max(0, body.H-66)}
	contentH := float32(272)
	if legacyYoung >= 0 {
		contentH += 26
	}
	form := uikit.NewForm(k.ScrollArea("autoslaughter.details.form", area, contentH, uikit.ScrollOpts{Focusable: true}))
	if legacyYoung >= 0 {
		if row, ok := form.Row(26); ok {
			note := w.sh.Tf("Previous combined young limit: %d. Review the split.", legacyYoung)
			k.Label(row.X, row.Y+4, uikit.FitText(note, gfx.Body, row.W), uikit.DimText())
			k.Tip("autoslaughter.details.split", row, note)
		}
	}
	animals := w.sh.World().Animals
	p := autoPopulation(animals, c.Species, *c)
	limits := autoDetailedCaps(*c)
	if row, ok := form.Row(22); ok {
		k.Label(row.X+row.W*.38, row.Y, w.sh.T("Unmarked"), uikit.DimText())
		k.Label(row.X+row.W*.72, row.Y, w.sh.T("Limit"), uikit.DimText())
	}
	labels := [5]string{w.sh.T("Total"), w.sh.T("Males"), w.sh.T("Females"), w.sh.T("Young males"), w.sh.T("Young females")}
	input := k.Host().Frame()
	step := uikit.QtyStep(input.Ctrl(), input.Shift())
	for field, label := range labels {
		row, ok := form.Row(30)
		if !ok {
			continue
		}
		k.Label(row.X, row.Y+5, uikit.FitText(label, gfx.Body, row.W*.36), gfx.Body)
		k.Label(row.X+row.W*.38, row.Y+5, strconv.Itoa(p.Counts[field]), gfx.Body)
		for j, up := range []bool{false, true} {
			next, ok := stepDetailedCap(limits[field], up, step)
			buttonLabel := "-"
			if up {
				buttonLabel = "+"
			}
			if k.Button(AutoSlaughterDetailStepID(c.Species, field, up), gfx.Rect{X: row.X + row.W*.54 + float32(j)*34, Y: row.Y, W: 28, H: 24}, buttonLabel,
				uikit.BtnOpts{Disabled: !ok, Reason: w.sh.T("limit"), Tip: w.sh.T("Ctrl: 10, Shift: 100, both: 1000")}) {
				limits[field] = next
			}
		}
		value := autoCapText(w.sh, limits[field])
		x := max(row.X+row.W*.72, row.X+row.W*.54+68)
		k.Label(x, row.Y+5, uikit.FitText(value, gfx.Body, row.Right()-x), gfx.Body)
		k.Tip(AutoSlaughterDetailStepID(c.Species, field, true)+".value", gfx.Rect{X: x, Y: row.Y, W: row.Right() - x, H: row.H}, value)
	}
	c.MaxTotal, c.MaxMales, c.MaxFemales, c.MaxYoungMales, c.MaxYoungFemales = limits[0], limits[1], limits[2], limits[3], limits[4]
	for _, choice := range []struct {
		id, label string
		value     *bool
	}{
		{"pregnant", w.sh.T("Allow pregnant"), &c.AllowPregnant},
		{"bonded", w.sh.T("Allow bonded"), &c.AllowBonded},
	} {
		row, ok := form.Row(30)
		if !ok {
			continue
		}
		value := w.sh.T("Off")
		if *choice.value {
			value = w.sh.T("On")
		}
		if k.Button("autoslaughter.detail."+c.Species+"."+choice.id, gfx.Rect{X: row.X + row.W*.54, Y: row.Y, W: 94, H: 26}, value, uikit.BtnOpts{Selected: *choice.value, Tip: choice.label}) {
			*choice.value = !*choice.value
			p = autoPopulation(animals, c.Species, *c)
		}
		k.Label(row.X, row.Y+5, choice.label, gfx.Body)
	}
	if row, ok := form.Row(20); ok {
		k.Label(row.X, row.Y+2, w.sh.Tf("Already marked: %d    Protected: %d", p.Marked, p.Counts[0]-p.Eligible[0]), uikit.DimText())
	}
	if row, ok := form.Row(20); ok {
		additional := 0
		for _, n := range p.Plan(limits) {
			additional += n
		}
		k.Label(row.X, row.Y+2, w.sh.Tf("Additional marks at next check: %d", additional), gfx.Body)
	}
	y := body.Bottom() - 28
	if k.Button(AutoSlaughterResetID, gfx.Rect{X: body.X, Y: y, W: 140, H: 28}, w.sh.T("Remove policy"), uikit.BtnOpts{Tip: w.sh.T("Remove this species' auto-slaughter policy.")}) {
		w.sh.Enqueue(command.Command{Kind: command.SetAutoSlaughter, Name: c.Species, Map: uint32(viewedMap), MapSet: true, X: -1, Y: -1, X2: -1})
		w.OpenAutoSlaughter()
		return
	}
	if k.Button(AutoSlaughterApplyID, gfx.Rect{X: body.Right() - 110, Y: y, W: 110, H: 28}, w.sh.T("Apply"), uikit.BtnOpts{}) {
		w.sh.Enqueue(autoDetailedCommand(c.Species, *c, viewedMap))
		w.OpenAutoSlaughter()
	}
}
