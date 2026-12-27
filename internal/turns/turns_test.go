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

package turns

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

const length = 15 * time.Second

var small = Kind{Flavor: "small"}

func offers(t *Table, limits map[uint]uint) map[uint]uint {
	out := map[uint]uint{}
	// The first round tells the table every limit.
	for range 2 {
		for id, limit := range limits {
			out[id], _ = t.Offer(id, limit)
		}
	}
	return out
}

func tableOf(ids ...uint) *Table {
	t := New(length)
	for _, id := range ids {
		t.Update(id, small, 0)
	}
	return t
}

// gitHubPicks gives a job to the scale set with the lowest ID that has room, as
// GitHub does.
func gitHubPicks(offers map[uint]uint, jobs map[uint]uint) uint {
	for id := uint(1); id <= uint(len(offers)); id++ {
		if offers[id] > jobs[id] {
			return id
		}
	}
	return 0
}

func TestWithoutTableEveryScaleSetOffersAll(t *testing.T) {
	var table *Table
	table.Update(1, small, 1)
	offer, changed := table.Offer(1, 2)
	require.Equal(t, uint(2), offer)
	require.Nil(t, changed)
	table.Remove(1)
}

func TestJobsAreSharedEvenly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2, 3)
		defer func() { table.Remove(1); table.Remove(2); table.Remove(3) }()
		limits := map[uint]uint{1: 2, 2: 2, 3: 2}
		given := map[uint]int{}
		// Each job ends before the next one starts.
		for range 30 {
			id := gitHubPicks(offers(table, limits), map[uint]uint{})
			given[id]++
			table.Update(id, small, 1)
			table.Update(id, small, 0)
		}
		require.Equal(t, map[uint]int{1: 10, 2: 10, 3: 10}, given)
	})
}

func TestManyJobsAtOnceUseAllRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2, 3)
		limits, jobs := map[uint]uint{1: 2, 2: 2, 3: 2}, map[uint]uint{}
		var order []uint
		for range 6 {
			id := gitHubPicks(offers(table, limits), jobs)
			jobs[id]++
			order = append(order, id)
			table.Update(id, small, jobs[id])
		}
		require.ElementsMatch(t, []uint{1, 2, 3}, order[:3])
		require.Equal(t, map[uint]uint{1: 2, 2: 2, 3: 2}, jobs)
		require.Equal(t, uint(0), gitHubPicks(offers(table, limits), jobs))
	})
}

func TestAJobThatEndsLeavesNoPlaceOutOfTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2)
		defer func() { table.Remove(1); table.Remove(2) }()
		limits := map[uint]uint{1: 2, 2: 2}
		first := gitHubPicks(offers(table, limits), nil)
		table.Update(first, small, 1)
		// GitHub sees the end of the job before GARM does.
		require.Equal(t, uint(0), offers(table, limits)[first])
		require.Equal(t, uint(1), offers(table, limits)[3-first])
	})
}

func TestFullScaleSetIsPassedOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2)
		require.Equal(t, map[uint]uint{1: 0, 2: 2}, offers(table, map[uint]uint{1: 0, 2: 2}),
			"the only one with room offers all of it")
	})
}

func TestTurnEndsWithoutAJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2)
		defer func() { table.Remove(1); table.Remove(2) }()
		limits := map[uint]uint{1: 2, 2: 2}
		before := offers(table, limits)
		require.Equal(t, uint(1), before[1]+before[2])
		_, first := table.Offer(1, 2)
		_, second := table.Offer(2, 2)

		time.Sleep(length)
		synctest.Wait()
		<-first
		<-second
		require.Equal(t, map[uint]uint{1: before[2], 2: before[1]}, offers(table, limits))
	})
}

func TestNewJobStartsAFullTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2)
		defer func() { table.Remove(1); table.Remove(2) }()
		limits := map[uint]uint{1: 2, 2: 2}
		first := gitHubPicks(offers(table, limits), nil)
		time.Sleep(length - time.Second)
		table.Update(first, small, 1)
		second := 3 - first
		time.Sleep(length - time.Second)
		synctest.Wait()
		require.Equal(t, uint(1), offers(table, limits)[second])
	})
}

func TestOtherKindsDoNotShareTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1)
		table.Update(2, Kind{Flavor: "large"}, 0)
		require.Equal(t, map[uint]uint{1: 2, 2: 2}, offers(table, map[uint]uint{1: 2, 2: 2}))
	})
}

func TestScaleSetThatDoesNotListenGetsNoTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2)
		offer, _ := table.Offer(2, 2)
		require.Equal(t, uint(2), offer)
	})
}

func TestRemovedScaleSetPassesItsTurnOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		table := tableOf(1, 2)
		holder := gitHubPicks(offers(table, map[uint]uint{1: 2, 2: 2}), nil)
		other := 3 - holder
		_, changed := table.Offer(other, 2)
		table.Remove(holder)
		<-changed
		offer, _ := table.Offer(other, 2)
		require.Equal(t, uint(2), offer)
		offer, _ = table.Offer(holder, 2)
		require.Equal(t, uint(2), offer, "a scale set the table does not know is not limited")
	})
}
