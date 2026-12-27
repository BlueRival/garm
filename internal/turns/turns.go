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

// Package turns shares jobs evenly between scale sets that can run the same
// jobs. GitHub fills the first of them before it uses the next, so only the one
// whose turn it is offers GitHub a free place.
package turns

import (
	"slices"
	"sync"
	"time"
)

// Kind describes the jobs a scale set can run. Scale sets of the same kind take
// turns.
type Kind struct {
	Flavor      string
	OSType      string
	OSArch      string
	RunnerGroup string
}

type member struct {
	id   uint
	kind Kind
	// jobs is the number of jobs the scale set has.
	jobs uint
	// limit is the number of jobs it can have. It is 0 until the scale set
	// listens for jobs.
	limit   uint
	offer   uint
	changed chan struct{}
}

func (m *member) hasRoom() bool {
	return m.limit > m.jobs
}

func (m *member) setOffer(offer uint) {
	if offer == m.offer {
		return
	}
	m.offer = offer
	close(m.changed)
	m.changed = make(chan struct{})
}

// turn is the time during which one scale set is the first of its kind.
type turn struct {
	id    uint
	timer *time.Timer
}

// Table knows whose turn it is. A nil Table lets every scale set offer all it
// has.
type Table struct {
	length time.Duration

	mux sync.Mutex
	// line holds the scale sets in the order in which they get a turn.
	line  []*member
	turns map[Kind]*turn
}

// New returns a table on which a turn ends with a job, or after the given time.
// The time limit lets a job through that only one of the scale sets can run.
func New(length time.Duration) *Table {
	return &Table{length: length, turns: map[Kind]*turn{}}
}

func (t *Table) position(id uint) int {
	return slices.IndexFunc(t.line, func(m *member) bool { return m.id == id })
}

func (t *Table) moveToBack(position int) {
	m := t.line[position]
	t.line = append(slices.Delete(t.line, position, position+1), m)
}

// Update records how many jobs a scale set has. A new job ends its turn.
func (t *Table) Update(id uint, kind Kind, jobs uint) {
	if t == nil {
		return
	}
	t.mux.Lock()
	defer t.mux.Unlock()
	position := t.position(id)
	if position < 0 {
		t.line = append(t.line, &member{id: id, kind: kind, jobs: jobs, changed: make(chan struct{})})
		return
	}
	m := t.line[position]
	gotJob := jobs > m.jobs
	m.kind, m.jobs = kind, jobs
	if gotJob {
		t.moveToBack(position)
		t.endTurn(id)
	}
	t.refresh()
}

// Remove forgets a scale set.
func (t *Table) Remove(id uint) {
	if t == nil {
		return
	}
	t.mux.Lock()
	defer t.mux.Unlock()
	position := t.position(id)
	if position < 0 {
		return
	}
	close(t.line[position].changed)
	t.line = slices.Delete(t.line, position, position+1)
	t.refresh()
}

// Offer returns how many jobs a scale set that can have limit jobs may offer to
// hold now, and a channel that is closed when that number changes.
func (t *Table) Offer(id uint, limit uint) (uint, <-chan struct{}) {
	if t == nil {
		return limit, nil
	}
	t.mux.Lock()
	defer t.mux.Unlock()
	position := t.position(id)
	if position < 0 {
		return limit, nil
	}
	m := t.line[position]
	m.limit = limit
	t.refresh()
	return m.offer, m.changed
}

// refresh calculates every offer. The first scale set with room offers one more
// job than it has, or all its room when no other scale set of its kind has any.
// The others with room offer nothing, not even the jobs they have: GitHub would
// fill the place of a job that ends at once, out of turn.
func (t *Table) refresh() {
	withRoom := map[Kind][]*member{}
	for _, m := range t.line {
		if m.hasRoom() {
			withRoom[m.kind] = append(withRoom[m.kind], m)
		} else {
			m.setOffer(m.limit)
		}
	}
	for kind := range t.turns {
		if len(withRoom[kind]) < 2 {
			t.endTurn(t.turns[kind].id)
		}
	}
	for kind, members := range withRoom {
		if len(members) == 1 {
			members[0].setOffer(members[0].limit)
			continue
		}
		members[0].setOffer(members[0].jobs + 1)
		for _, m := range members[1:] {
			m.setOffer(0)
		}
		t.startTurn(kind, members[0].id)
	}
}

func (t *Table) startTurn(kind Kind, id uint) {
	if current, ok := t.turns[kind]; ok {
		if current.id == id {
			return
		}
		current.timer.Stop()
	}
	next := &turn{id: id}
	next.timer = time.AfterFunc(t.length, func() { t.expire(kind, next) })
	t.turns[kind] = next
}

func (t *Table) endTurn(id uint) {
	for kind, current := range t.turns {
		if current.id == id {
			current.timer.Stop()
			delete(t.turns, kind)
		}
	}
}

func (t *Table) expire(kind Kind, expired *turn) {
	t.mux.Lock()
	defer t.mux.Unlock()
	if t.turns[kind] != expired {
		// The turn ended while its timer fired.
		return
	}
	delete(t.turns, kind)
	if position := t.position(expired.id); position >= 0 {
		t.moveToBack(position)
	}
	t.refresh()
}
