package modapi

import (
	"slices"
)

// ObservationFamily describes one independent, facet-local field family.
// Mask is a single stable bit in that facet; it has no meaning in another
// facet. Fields are exact, case-sensitive public field paths, relative to
// the facet's logical row. A path naming an object or collection means
// that whole atomic value (including nil, empty, and false). Descendants of
// an atomic path are not independent selectors. No field may occur in two
// families, including through an overlapping parent path.
type ObservationFamily struct {
	Mask   FamilyMask
	Name   string
	Fields []string
}

// ObservationFacetIDs returns the public observation facets with a defined
// field contract. Query-only transport/control or opaque extension IDs
// have no family mask. This is a detached, ascending list.
func ObservationFacetIDs() []FacetID {
	out := make([]FacetID, 0, len(observationFamilies))
	for facet := range observationFamilies {
		out = append(out, facet)
	}
	slices.Sort(out)
	return out
}

// ObservationFamilies returns detached descriptors in ascending bit order.
// An unknown/unsupported facet returns nil, not a known-empty observation.
func ObservationFamilies(facet FacetID) []ObservationFamily {
	src := observationFamilies[facet]
	if src == nil {
		return nil
	}
	out := make([]ObservationFamily, len(src))
	for i, family := range src {
		out[i] = family
		out[i].Fields = slices.Clone(family.Fields)
	}
	return out
}

// ObservationFamilyMask returns all defined family bits for facet, or zero
// for an unsupported facet. It does not assert writer coverage.
func ObservationFamilyMask(facet FacetID) FamilyMask {
	var mask FamilyMask
	for _, family := range observationFamilies[facet] {
		mask |= family.Mask
	}
	return mask
}

// ObservationFieldFamily resolves an exact registered public field path.
// Unknown paths (including an ancestor of several independent families)
// are rejected, rather than expanding to all families.
func ObservationFieldFamily(facet FacetID, path string) (FamilyMask, bool) {
	info, ok := observationFieldFamilies[facet][path]
	return info.mask, ok
}

// ObservationFieldFamilySize resolves the same exact field and the number
// of distinct registered fields in its family. This is registry shape,
// not writer coverage or an assertion that any field was observed.
func ObservationFieldFamilySize(facet FacetID, path string) (FamilyMask, int, bool) {
	info, ok := observationFieldFamilies[facet][path]
	return info.mask, info.size, ok
}

type observationFieldInfo struct {
	mask FamilyMask
	size int
}

// Exact, immutable index of the sole public family table. It is not a
// coverage assertion and cannot turn an unknown field into a known one.
var observationFieldFamilies = func() map[FacetID]map[string]observationFieldInfo {
	out := make(map[FacetID]map[string]observationFieldInfo, len(observationFamilies))
	for facet, families := range observationFamilies {
		fields := make(map[string]observationFieldInfo)
		for _, family := range families {
			info := observationFieldInfo{mask: family.Mask, size: len(family.Fields)}
			for _, path := range family.Fields {
				if _, exists := fields[path]; !exists {
					fields[path] = info
				}
			}
		}
		out[facet] = fields
	}
	return out
}()

// ObservationFamilyFields expands a nonzero, entirely defined mask into
// the exact permitted paths, in stable family order. A zero mask or any
// undefined bit returns (nil,false); there is no implicit "all" selection.
// A producer must read/encode only these paths, not materialize other
// families and discard their values afterward.
func ObservationFamilyFields(facet FacetID, mask FamilyMask) ([]string, bool) {
	if mask == 0 || mask&^ObservationFamilyMask(facet) != 0 {
		return nil, false
	}
	var fields []string
	for _, family := range observationFamilies[facet] {
		if mask&family.Mask != 0 {
			fields = append(fields, family.Fields...)
		}
	}
	return fields, true
}

func observationFamily(bit uint, name string, fields ...string) ObservationFamily {
	return ObservationFamily{Mask: FamilyMask(1) << bit, Name: name, Fields: fields}
}

// ChangeRow.ID, Facet, Families and Tombstone belong to the K1 envelope.
// Where an existing public row also carries identity fields, those are
// listed explicitly below. Map/tick/source-known/auxiliary flags used
// only by the legacy page envelope are not row fields. Row-local known
// flags are listed with the values they qualify.
//
// Defined does not mean observable at every cursor. In particular, legacy
// facet-level change flags and deep comparisons do not establish writer
// coverage at this granularity. A requested family whose writer coverage
// is unavailable belongs in ChangeBatch.Unknown, not an empty row or an
// unchanged claim. An unrequested family says nothing about its values;
// known zero/empty values of a returned family remain valid observations.
// A tombstone is row deletion, never a substitute for unknown coverage.
// N1 owns actual writer coverage and row/cursor implementation.
