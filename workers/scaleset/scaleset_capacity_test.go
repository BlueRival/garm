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

package scaleset

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	commonParams "github.com/cloudbase/garm-provider-common/params"
	"github.com/cloudbase/garm/internal/capacity"
	"github.com/cloudbase/garm/internal/turns"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common/mocks"
)

func workerOn(t *testing.T, budget *capacity.Budget, id uint, flavor string, w *Worker) *Worker {
	t.Helper()
	provider := mocks.NewProvider(t)
	provider.On("Capacity").Return(budget)
	w.provider = provider
	w.running = true
	w.scaleSet.ID = id
	w.scaleSet.Flavor = flavor
	w.scaleSet.Enabled = true
	return w
}

func offerOf(w *Worker) uint {
	offer, _ := w.Offer()
	return offer
}

func TestOfferWithoutCapacityIsTheMaximum(t *testing.T) {
	w := workerOn(t, nil, 1, "small", workerWith(0, 0, 7))
	w.updateCapacityLocked()
	require.Equal(t, uint(7), offerOf(w))
}

func TestOfferFollowsTheOtherScaleSets(t *testing.T) {
	budget := capacity.New(48, map[string]uint{"small": 8, "x-large": 32})
	small := workerOn(t, budget, 1, "small", workerWith(0, 0, 4))
	// One runner works and one is being deleted.
	big := workerOn(t, budget, 2, "x-large", workerWith(0, 1, 2,
		instances(1, commonParams.InstanceRunning, params.RunnerActive)))
	small.updateCapacityLocked()
	require.Equal(t, uint(4), offerOf(small))
	_, changed := small.Offer()
	capacityChanged := changed[0]

	big.updateCapacityLocked()
	<-capacityChanged
	require.Equal(t, uint(2), offerOf(small))
	require.Equal(t, uint(1), offerOf(big))

	big.scaleSet.Enabled = false
	big.updateCapacityLocked()
	require.Equal(t, uint(2), offerOf(small), "the runner of a disabled scale set still takes room")
}

func TestScaleSetsOnTwoProvidersTakeTurns(t *testing.T) {
	table := turns.New(time.Hour)
	first := workerOn(t, nil, 1, "small", workerWith(0, 0, 2))
	second := workerOn(t, nil, 2, "small", workerWith(0, 0, 2))
	for _, w := range []*Worker{first, second} {
		w.turns = table
		w.updateCapacityLocked()
		w.Offer()
	}
	require.Equal(t, []uint{1, 0}, []uint{offerOf(first), offerOf(second)})

	first.scaleSet.DesiredRunnerCount = 1
	first.updateCapacityLocked()
	require.Equal(t, []uint{1, 1}, []uint{offerOf(first), offerOf(second)}, "the first keeps its job, the second may get one")

	first.scaleSet.Enabled = false
	first.updateCapacityLocked()
	require.Equal(t, uint(2), offerOf(second), "a disabled scale set gets no turn")
	table.Remove(2)
}

func TestStoppedWorkerStaysOutOfTheCapacity(t *testing.T) {
	budget := capacity.New(8, map[string]uint{"small": 8})
	w := workerOn(t, budget, 1, "small", workerWith(0, 1, 1))
	w.updateCapacityLocked()
	budget.Remove(1)
	w.running = false
	w.updateCapacityLocked()
	_, _, ok := budget.Offer(1)
	require.False(t, ok)
}
