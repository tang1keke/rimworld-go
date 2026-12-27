// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"maps"
	"slices"
)

// Clone is f with every slice and map copied, so a provider may keep or edit
// its copy without touching the one the host holds. The host's memo hands out
// one per read, so it is written out field by field instead of walked with
// reflection; TestPawnFactsCloneCopiesEveryReferenceField pins the list of
// fields that hold references.
func (f PawnFacts) Clone() PawnFacts {
	f.TraitKeys = slices.Clone(f.TraitKeys)
	f.Job.Path = slices.Clone(f.Job.Path)
	f.Job.Route = slices.Clone(f.Job.Route)
	f.Job.Pickups = slices.Clone(f.Job.Pickups)
	f.Work = slices.Clone(f.Work)
	f.Skills = slices.Clone(f.Skills)
	f.Thoughts = slices.Clone(f.Thoughts)
	f.Health.Missing = slices.Clone(f.Health.Missing)
	f.Health.Replaceable = slices.Clone(f.Health.Replaceable)
	f.Diet.AllowedFoods = slices.Clone(f.Diet.AllowedFoods)
	f.Diet.Allows = maps.Clone(f.Diet.Allows)
	f.Diet.DesperateAllows = maps.Clone(f.Diet.DesperateAllows)
	f.Pack.Items = slices.Clone(f.Pack.Items)
	f.Social.Interactions = slices.Clone(f.Social.Interactions)
	f.Social.Opinions = ClonePawnOpinions(f.Social.Opinions)
	f.SpeechNeedBands = slices.Clone(f.SpeechNeedBands)
	f.Drugs.Effects = slices.Clone(f.Drugs.Effects)
	f.Reservations = slices.Clone(f.Reservations)
	return f
}

// ClonePawnOpinions detaches rows and nested relation slices, preserving nilness.
func ClonePawnOpinions(rows []PawnOpinion) []PawnOpinion {
	rows = slices.Clone(rows)
	// The rows' relation lists share one new backing array; each is capped,
	// so a provider appending to one never writes into the next.
	total := 0
	for i := range rows {
		total += len(rows[i].Relations)
	}
	labels := make([]string, 0, total)
	for i := range rows {
		rel := rows[i].Relations
		if rel == nil {
			continue
		}
		start := len(labels)
		labels = append(labels, rel...)
		rows[i].Relations = labels[start:len(labels):len(labels)]
	}
	return rows
}
