// SPDX-License-Identifier: GPL-3.0-only

package behavior

// Optional mechanical hint from a selected provider. Existing fixed cadences
// have no such interface and continue on their unchanged schedule.
func (r *Registry) CadenceReady(id, name string, tick uint64) bool {
	e, ok := r.provider(id)
	if !ok {
		return false
	}
	if p, ok := e.provider.(interface{ CadenceReady(string, uint64) bool }); ok {
		return p.CadenceReady(name, tick)
	}
	return true
}

// CadenceMapReady narrows the already-due mechanical wake when its selected
// provider supplied a scope. Ordinary providers retain the same gate.
func (r *Registry) CadenceMapReady(id, name string, tick uint64, mapID uint32) bool {
	e, ok := r.provider(id)
	if !ok {
		return false
	}
	if p, ok := e.provider.(interface {
		CadenceMapReady(string, uint64, uint32) bool
	}); ok {
		return p.CadenceMapReady(name, tick, mapID)
	}
	return r.CadenceReady(id, name, tick)
}
