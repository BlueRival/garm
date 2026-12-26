// Copyright 2026 Cloudbase Solutions SRL
//
//	Licensed under the Apache License, Version 2.0 (the "License"); you may
//	not use this file except in compliance with the License. You may obtain
//	a copy of the License at
//
//	     http://www.apache.org/licenses/LICENSE-2.0
//
//	Unless required by applicable law or agreed to in writing, software
//	distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//	WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//	License for the specific language governing permissions and limitations
//	under the License.

// Package capacity shares the capacity of one provider between its scale sets.
package capacity

import "sync"

// Usage describes one scale set.
type Usage struct {
	Flavor string
	// MaxRunners is the maximum of the scale set itself.
	MaxRunners uint
	// Runners is the number of runners that exist in the provider, including
	// those that are being deleted.
	Runners uint
	// Missing is the number of runners the scale set still has to create.
	Missing uint
	// Target is the number of runners the scale set wants to have.
	Target uint
}

type entry struct {
	usage   Usage
	offer   uint
	changed chan struct{}
}

// Budget knows how much room a provider has. A nil Budget has no limit.
type Budget struct {
	total uint
	costs map[string]uint

	mux  sync.Mutex
	sets map[uint]*entry
}

// New returns a budget of total units. A runner takes the units of its flavor,
// or 1 unit when costs does not name the flavor. It returns nil, which means no
// limit, when total is 0.
func New(total uint, costs map[string]uint) *Budget {
	if total == 0 {
		return nil
	}
	return &Budget{total: total, costs: costs, sets: map[uint]*entry{}}
}

func (b *Budget) cost(flavor string) uint {
	if cost, ok := b.costs[flavor]; ok {
		return cost
	}
	return 1
}

// room returns how many runners of a flavor fit next to the given units.
func (b *Budget) room(flavor string, taken uint) uint {
	if taken >= b.total {
		return 0
	}
	return (b.total - taken) / b.cost(flavor)
}

// Update records the state of a scale set.
func (b *Budget) Update(id uint, usage Usage) {
	if b == nil {
		return
	}
	b.mux.Lock()
	defer b.mux.Unlock()
	set, ok := b.sets[id]
	if !ok {
		set = &entry{changed: make(chan struct{})}
		b.sets[id] = set
	}
	set.usage = usage
	b.refreshOffers()
}

// Remove forgets a scale set.
func (b *Budget) Remove(id uint) {
	if b == nil {
		return
	}
	b.mux.Lock()
	defer b.mux.Unlock()
	if set, ok := b.sets[id]; ok {
		close(set.changed)
		delete(b.sets, id)
		b.refreshOffers()
	}
}

// refreshOffers calculates how many jobs each scale set can hold, and tells the
// scale sets for which that changed. The same free room is offered to every
// scale set, because reserving it for one would keep it from the others while
// the one has no jobs.
func (b *Budget) refreshOffers() {
	var taken uint
	for _, set := range b.sets {
		taken += (set.usage.Runners + set.usage.Missing) * b.cost(set.usage.Flavor)
	}
	for _, set := range b.sets {
		offer := min(set.usage.MaxRunners, set.usage.Target+b.room(set.usage.Flavor, taken))
		if offer != set.offer {
			set.offer = offer
			close(set.changed)
			set.changed = make(chan struct{})
		}
	}
}

// Offer returns the number of jobs a scale set can hold, and a channel that is
// closed when that number changes. ok is false when there is no limit.
func (b *Budget) Offer(id uint) (offer uint, changed <-chan struct{}, ok bool) {
	if b == nil {
		return 0, nil, false
	}
	b.mux.Lock()
	defer b.mux.Unlock()
	set, ok := b.sets[id]
	if !ok {
		return 0, nil, false
	}
	return set.offer, set.changed, true
}

// Acquire takes room for new runners of a scale set, and returns for how many
// there is room. It counts only runners that exist, so that two scale sets that
// both wait for room cannot block each other.
func (b *Budget) Acquire(id uint, count uint) uint {
	if b == nil {
		return count
	}
	b.mux.Lock()
	defer b.mux.Unlock()
	set, ok := b.sets[id]
	if !ok {
		return count
	}
	var taken uint
	for _, other := range b.sets {
		taken += other.usage.Runners * b.cost(other.usage.Flavor)
	}
	granted := min(count, b.room(set.usage.Flavor, taken))
	set.usage.Runners += granted
	set.usage.Missing -= min(granted, set.usage.Missing)
	b.refreshOffers()
	return granted
}
