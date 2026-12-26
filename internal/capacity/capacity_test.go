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

package capacity

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

var costs = map[string]uint{"small": 8, "large": 16, "x-large": 32}

func offer(t *testing.T, b *Budget, id uint) uint {
	t.Helper()
	got, _, ok := b.Offer(id)
	require.True(t, ok)
	return got
}

func TestNoLimit(t *testing.T) {
	b := New(0, nil)
	require.Nil(t, b)
	b.Update(1, Usage{MaxRunners: 2})
	b.Remove(1)
	_, _, ok := b.Offer(1)
	require.False(t, ok)
	require.Equal(t, uint(5), b.Acquire(1, 5))
}

func TestOfferIsWhatStillFits(t *testing.T) {
	b := New(40, costs)
	b.Update(1, Usage{Flavor: "small", MaxRunners: 2})
	b.Update(2, Usage{Flavor: "x-large", MaxRunners: 2})
	require.Equal(t, uint(2), offer(t, b, 1), "the maximum of the scale set still counts")
	require.Equal(t, uint(1), offer(t, b, 2))

	// One x-large job is assigned, its runner does not exist yet.
	b.Update(2, Usage{Flavor: "x-large", MaxRunners: 2, Target: 1, Missing: 1})
	require.Equal(t, uint(1), offer(t, b, 1))
	require.Equal(t, uint(1), offer(t, b, 2), "the job it has must stay in the number")

	b.Update(1, Usage{Flavor: "small", MaxRunners: 2, Target: 1, Runners: 1})
	require.Equal(t, uint(1), offer(t, b, 1))

	// The job is done, but the VM still exists.
	b.Update(2, Usage{Flavor: "x-large", MaxRunners: 2, Runners: 1})
	require.Equal(t, uint(0), offer(t, b, 2))
	b.Update(2, Usage{Flavor: "x-large", MaxRunners: 2})
	require.Equal(t, uint(1), offer(t, b, 2))
	require.Equal(t, uint(2), offer(t, b, 1))
}

func TestUnnamedFlavorTakesOneUnit(t *testing.T) {
	b := New(3, nil)
	b.Update(1, Usage{Flavor: "any", MaxRunners: 10})
	require.Equal(t, uint(3), offer(t, b, 1))
}

func TestMoreRunnersThanRoom(t *testing.T) {
	b := New(16, costs)
	b.Update(1, Usage{Flavor: "small", MaxRunners: 9, Target: 5, Runners: 5})
	require.Equal(t, uint(5), offer(t, b, 1))
	require.Equal(t, uint(0), b.Acquire(1, 1))
}

func TestChangedOnlyWhenTheOfferChanges(t *testing.T) {
	b := New(32, costs)
	b.Update(1, Usage{Flavor: "small", MaxRunners: 2})
	b.Update(2, Usage{Flavor: "large", MaxRunners: 2})
	_, changed, _ := b.Offer(1)

	b.Update(2, Usage{Flavor: "large", MaxRunners: 2, Target: 1, Runners: 1})
	select {
	case <-changed:
		t.Fatal("2 small runners still fit")
	default:
	}
	b.Update(2, Usage{Flavor: "large", MaxRunners: 2, Target: 2, Runners: 2})
	<-changed
	require.Equal(t, uint(0), offer(t, b, 1))

	_, changed, _ = b.Offer(1)
	b.Remove(2)
	<-changed
	require.Equal(t, uint(2), offer(t, b, 1))
}

// Two scale sets that both got a job for the last place must not wait for each
// other: one gets the place.
func TestAcquireIgnoresTheMissingRunnersOfOthers(t *testing.T) {
	b := New(16, costs)
	b.Update(1, Usage{Flavor: "large", MaxRunners: 1, Target: 1, Missing: 1})
	b.Update(2, Usage{Flavor: "large", MaxRunners: 1, Target: 1, Missing: 1})
	require.Equal(t, uint(1), b.Acquire(1, 1))
	require.Equal(t, uint(0), b.Acquire(2, 1))
}

func TestAcquireAtTheSameTime(t *testing.T) {
	b := New(80, costs)
	for id := uint(1); id <= 20; id++ {
		b.Update(id, Usage{Flavor: "large", MaxRunners: 2, Target: 2, Missing: 2})
	}
	granted := make(chan uint, 20)
	var wg sync.WaitGroup
	for id := uint(1); id <= 20; id++ {
		wg.Go(func() { granted <- b.Acquire(id, 2) })
	}
	wg.Wait()
	close(granted)
	var total uint
	for count := range granted {
		total += count
	}
	require.Equal(t, uint(5), total)
}
