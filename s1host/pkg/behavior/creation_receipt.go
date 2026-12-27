// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

type Creation struct {
	NextEntity entity.EntityID
	Zones      map[zone.ID]bool
	Count      int
}

type CreationObjects interface {
	Next() entity.EntityID
	Frame(entity.EntityID) (construction.Frame, bool)
	Building(entity.EntityID) (construction.Building, bool)
	Stack(entity.EntityID) bool
	Caravan(entity.EntityID) bool
	ZoneIDs() []zone.ID
}

type CreationPolicies interface {
	PolicyCount(command.Kind) int
	LastPolicyID(command.Kind) uint64
	AreaCount() int
	LastAreaID() uint64
}

type CreationSource interface {
	CreationObjects
	CreationPolicies
}

// BeforeCommand remembers the native object identities for a provider
// receipt. A zone extension is accepted without inventing a new zone ID.
func BeforeCommand(c command.Command, providerResults bool, h CreationSource) Creation {
	var before Creation
	switch c.Kind {
	case command.DesignateBuild, command.DesignateWall, command.DesignateBed, command.BehaviorInfrastructure:
		before.NextEntity = h.Next()
	case command.DesignateStockpile, command.DesignateGrowZone, command.DesignatePen,
		command.BehaviorStorage, command.BehaviorCrops:
		if c.Provider != "" && c.Provider != "script" && providerResults {
			before.Zones = make(map[zone.ID]bool)
			for _, id := range h.ZoneIDs() {
				before.Zones[id] = true
			}
		}
	case command.ScriptSpawn, command.FormCaravan:
		before.NextEntity = h.Next()
	case command.EditFoodPolicy:
		if c.Mode == command.FoodPolicyCreate {
			before.Count = h.PolicyCount(c.Kind)
		}
	case command.EditApparelPolicy:
		if c.Mode == command.ApparelPolicyCreate {
			before.Count = h.PolicyCount(c.Kind)
		}
	case command.CreateArea:
		before.Count = h.AreaCount()
	}
	return before
}

// CreatedByCommand reads what actually exists after native application.
// All source traversal preserves real frame, stack and zone ordering.
func CreatedByCommand(c command.Command, before Creation, h CreationSource) uint64 {
	switch c.Kind {
	case command.DesignateBuild, command.DesignateWall, command.DesignateBed, command.BehaviorInfrastructure:
		for id := before.NextEntity; id != 0 && id < h.Next(); id++ {
			if f, ok := h.Frame(id); ok && (c.Kind == command.BehaviorInfrastructure || f.X == c.X && f.Y == c.Y) {
				return uint64(id)
			}
			if b, ok := h.Building(id); ok && (c.Kind == command.BehaviorInfrastructure || b.X == c.X && b.Y == c.Y) {
				return uint64(id)
			}
		}
	case command.DesignateStockpile, command.DesignateGrowZone, command.DesignatePen,
		command.BehaviorStorage, command.BehaviorCrops:
		if before.Zones != nil {
			for _, id := range h.ZoneIDs() {
				if !before.Zones[id] {
					return uint64(id)
				}
			}
		}
	case command.FormCaravan:
		for id := before.NextEntity; id != 0 && id < h.Next(); id++ {
			if h.Caravan(id) {
				return uint64(id)
			}
		}
	case command.ScriptSpawn:
		for id := before.NextEntity; id != 0 && id < h.Next(); id++ {
			if h.Stack(id) {
				return uint64(id)
			}
		}
	case command.EditFoodPolicy:
		if c.Mode == command.FoodPolicyCreate && h.PolicyCount(c.Kind) > before.Count {
			return h.LastPolicyID(c.Kind)
		}
	case command.EditApparelPolicy:
		if c.Mode == command.ApparelPolicyCreate && h.PolicyCount(c.Kind) > before.Count {
			return h.LastPolicyID(c.Kind)
		}
	case command.CreateArea:
		if h.AreaCount() > before.Count {
			return h.LastAreaID()
		}
	}
	return 0
}

// CreationRefused is the legacy command receipt's stable rejection code.
func CreationRefused(c command.Command, created uint64) string {
	if created != 0 {
		return ""
	}
	switch c.Kind {
	case command.DesignateBuild, command.DesignateWall, command.DesignateBed, command.BehaviorInfrastructure:
		return "placement_refused"
	case command.FormCaravan:
		return "formation_refused"
	case command.CreateArea:
		return "area_limit"
	case command.EditFoodPolicy:
		if c.Mode == command.FoodPolicyCreate {
			return "invalid_policy"
		}
	case command.EditApparelPolicy:
		if c.Mode == command.ApparelPolicyCreate {
			return "invalid_policy"
		}
	}
	return ""
}
