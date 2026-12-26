// Copyright 2025 Cloudbase Solutions SRL
//
//    Licensed under the Apache License, Version 2.0 (the "License"); you may
//    not use this file except in compliance with the License. You may obtain
//    a copy of the License at
//
//         http://www.apache.org/licenses/LICENSE-2.0
//
//    Unless required by applicable law or agreed to in writing, software
//    distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//    WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//    License for the specific language governing permissions and limitations
//    under the License.

package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common"
	"github.com/cloudbase/garm/util/appdefaults"
	"github.com/cloudbase/garm/util/github"
	"github.com/cloudbase/garm/util/github/scalesets"
)

func (r *Runner) ListAllScaleSets(ctx context.Context) ([]params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return []params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}

	scalesets, err := r.store.ListAllScaleSets(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching pools: %w", err)
	}
	return scalesets, nil
}

func (r *Runner) GetScaleSetByID(ctx context.Context, scaleSet uint) (params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}

	set, err := r.store.GetScaleSetByID(ctx, scaleSet)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error fetching scale set: %w", err)
	}
	return set, nil
}

// ListAllScaleSetJobs lists the whole scale set job ledger. Used by the
// metrics collector, the API serves the filtered and paginated variant.
func (r *Runner) ListAllScaleSetJobs(ctx context.Context) ([]params.ScaleSetJob, error) {
	if !auth.IsAdmin(ctx) {
		return nil, runnerErrors.ErrUnauthorized
	}

	jobs, err := r.store.ListAllScaleSetJobs(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching scale set jobs: %w", err)
	}
	return jobs, nil
}

// ListScaleSetJobs lists the jobs handled by scale sets, filtered and
// paginated. A zero scaleSetID lists jobs across all scale sets.
func (r *Runner) ListScaleSetJobs(ctx context.Context, scaleSetID uint, filter params.ListJobsFilter) (params.ScaleSetJobsPaginatedResponse, error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSetJobsPaginatedResponse{}, runnerErrors.ErrUnauthorized
	}

	jobs, err := r.store.ListScaleSetJobsPaginated(ctx, scaleSetID, filter)
	if err != nil {
		return params.ScaleSetJobsPaginatedResponse{}, fmt.Errorf("error fetching scale set jobs: %w", err)
	}
	return jobs, nil
}

func (r *Runner) DeleteScaleSetByID(ctx context.Context, scaleSetID uint, bypassGHErrors bool) error {
	if !auth.IsAdmin(ctx) {
		return runnerErrors.ErrUnauthorized
	}

	scaleSet, err := r.store.GetScaleSetByID(ctx, scaleSetID)
	if err != nil {
		if !errors.Is(err, runnerErrors.ErrNotFound) {
			return fmt.Errorf("error fetching scale set: %w", err)
		}
		return nil
	}

	if len(scaleSet.Instances) > 0 {
		return runnerErrors.NewBadRequestError("scale set has runners")
	}

	if scaleSet.Enabled {
		return runnerErrors.NewBadRequestError("scale set is enabled; disable it first")
	}

	paramEntity, err := scaleSet.GetEntity()
	if err != nil {
		return fmt.Errorf("error getting entity: %w", err)
	}

	entity, err := r.store.GetForgeEntity(ctx, paramEntity.EntityType, paramEntity.ID)
	if err != nil {
		return fmt.Errorf("error getting entity: %w", err)
	}

	ghCli, err := github.Client(ctx, entity)
	if err != nil {
		return fmt.Errorf("error creating github client: %w", err)
	}

	scalesetCli, err := scalesets.NewClient(ghCli)
	if err != nil {
		return fmt.Errorf("error getting scaleset client: %w", err)
	}

	slog.DebugContext(ctx, "deleting scale set", "scale_set_id", scaleSet.ScaleSetID)
	if err := scalesetCli.DeleteRunnerScaleSet(ctx, scaleSet.ScaleSetID); err != nil {
		if !errors.Is(err, runnerErrors.ErrNotFound) && !bypassGHErrors {
			slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to delete scale set from github")
			return fmt.Errorf("error deleting scale set from github: %w", err)
		}
		slog.With(slog.Any("error", err)).WarnContext(ctx, "removing scale set despite github error", "scale_set_id", scaleSet.ScaleSetID)
	}
	if err := r.store.DeleteScaleSetByID(ctx, scaleSetID); err != nil {
		return fmt.Errorf("error deleting scale set: %w", err)
	}
	return nil
}

func (r *Runner) UpdateScaleSetByID(ctx context.Context, scaleSetID uint, param params.UpdateScaleSetParams) (params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}
	if err := param.Validate(); err != nil {
		return params.ScaleSet{}, fmt.Errorf("error validating update: %w", err)
	}

	scaleSet, err := r.store.GetScaleSetByID(ctx, scaleSetID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error fetching scale set: %w", err)
	}

	maxRunners := scaleSet.MaxRunners
	minIdleRunners := scaleSet.MinIdleRunners

	if param.MaxRunners != nil {
		maxRunners = *param.MaxRunners
	}
	if param.MinIdleRunners != nil {
		minIdleRunners = *param.MinIdleRunners
	}

	if param.RunnerBootstrapTimeout != nil && *param.RunnerBootstrapTimeout == 0 {
		return params.ScaleSet{}, runnerErrors.NewBadRequestError("runner_bootstrap_timeout cannot be 0")
	}

	if minIdleRunners > maxRunners {
		return params.ScaleSet{}, runnerErrors.NewBadRequestError("min_idle_runners cannot be larger than max_runners")
	}

	paramEntity, err := scaleSet.GetEntity()
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting entity: %w", err)
	}

	entity, err := r.store.GetForgeEntity(ctx, paramEntity.EntityType, paramEntity.ID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting entity: %w", err)
	}

	if param.TemplateID != nil {
		osType := param.OSType
		if osType == "" {
			osType = scaleSet.OSType
		}
		template, err := r.findTemplate(ctx, entity, osType, param.TemplateID)
		if err != nil {
			return params.ScaleSet{}, fmt.Errorf("failed to find suitable template: %w", err)
		}
		param.TemplateID = &template.ID
	}

	ghCli, err := github.Client(ctx, entity)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating github client: %w", err)
	}

	scalesetCli, err := scalesets.NewClient(ghCli)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting scaleset client: %w", err)
	}

	var replacement int
	callback := func(old, newSet params.ScaleSet) error {
		if !sameLabels(old, newSet) {
			replacement, err = replaceScaleSetOnGitHub(ctx, ghCli, scalesetCli, old, newSet)
			return err
		}

		updateParams := params.RunnerScaleSet{}
		hasUpdates := false
		if old.GitHubRunnerGroup != newSet.GitHubRunnerGroup {
			runnerGroup, err := scalesetCli.GetRunnerGroupByName(ctx, newSet.GitHubRunnerGroup)
			if err != nil {
				return fmt.Errorf("error fetching runner group from github: %w", err)
			}
			updateParams.RunnerGroupID = runnerGroup.ID
			hasUpdates = true
		}

		if old.DisableUpdate != newSet.DisableUpdate {
			updateParams.RunnerSetting.DisableUpdate = newSet.DisableUpdate
			hasUpdates = true
		}

		if hasUpdates {
			_, err := scalesetCli.UpdateRunnerScaleSet(ctx, newSet.ScaleSetID, updateParams)
			if err != nil {
				return fmt.Errorf("failed to update scaleset in github: %w", err)
			}
		}
		return nil
	}

	newScaleSet, err := r.store.UpdateEntityScaleSet(ctx, entity, scaleSetID, param, callback)
	if err == nil && replacement != 0 {
		newScaleSet, err = r.store.UpdateEntityScaleSet(ctx, entity, scaleSetID, params.UpdateScaleSetParams{ScaleSetID: replacement}, nil)
	}
	if err != nil {
		if replacement != 0 {
			// Without its ID we cannot use the new scale set. The worker creates a missing one.
			if innerErr := scalesetCli.DeleteRunnerScaleSet(ctx, replacement); innerErr != nil {
				slog.With(slog.Any("error", innerErr)).ErrorContext(ctx, "failed to cleanup scale set")
			}
		}
		return params.ScaleSet{}, fmt.Errorf("error updating pool: %w", err)
	}
	return newScaleSet, nil
}

// sameLabels tells whether GitHub knows both scale sets by the same labels. The name is one of them.
func sameLabels(a, b params.ScaleSet) bool {
	names := func(set params.ScaleSet) []string {
		list := []string{}
		for _, label := range set.GitHubLabels() {
			list = append(list, label.Name)
		}
		slices.Sort(list)
		return list
	}
	return slices.Equal(names(a), names(b))
}

// replaceScaleSetOnGitHub deletes the old scale set, creates the new one, and returns its ID.
// GitHub sets the labels of a scale set only when it is created. It answers a later change with
// success and ignores it: https://github.com/actions/scaleset/issues/140
func replaceScaleSetOnGitHub(ctx context.Context, ghCli common.GithubClient, scalesetCli *scalesets.ScaleSetClient, old, newSet params.ScaleSet) (int, error) {
	if old.Enabled {
		return 0, runnerErrors.NewBadRequestError("the name and labels of an enabled scale set cannot change; disable it first")
	}
	if len(old.Instances) > 0 {
		return 0, runnerErrors.NewBadRequestError("the name and labels of a scale set with runners cannot change; wait until its runners are gone")
	}

	runnerGroupID, err := ghCli.GetEntityRunnerGroupIDByName(ctx, newSet.GitHubRunnerGroup)
	if err != nil {
		return 0, fmt.Errorf("failed to get github runner group: %w", err)
	}
	if err := scalesetCli.DeleteRunnerScaleSet(ctx, old.ScaleSetID); err != nil && !errors.Is(err, runnerErrors.ErrNotFound) {
		return 0, fmt.Errorf("error deleting scale set from github: %w", err)
	}
	created, err := scalesetCli.CreateRunnerScaleSet(ctx, &params.RunnerScaleSet{
		Name:          newSet.Name,
		RunnerGroupID: runnerGroupID,
		Labels:        newSet.GitHubLabels(),
		RunnerSetting: params.RunnerSetting{
			Ephemeral:     true,
			DisableUpdate: newSet.DisableUpdate,
		},
		Enabled: &newSet.Enabled,
	})
	if err != nil {
		return 0, fmt.Errorf("error creating runner scale set: %w", err)
	}
	return created.ID, nil
}

func (r *Runner) CreateEntityScaleSet(ctx context.Context, entityType params.ForgeEntityType, entityID string, param params.CreateScaleSetParams) (scaleSetRet params.ScaleSet, err error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}

	if param.RunnerBootstrapTimeout == 0 {
		param.RunnerBootstrapTimeout = appdefaults.DefaultRunnerBootstrapTimeout
	}

	if param.GitHubRunnerGroup == "" {
		param.GitHubRunnerGroup = "Default"
	}

	entity, err := r.store.GetForgeEntity(ctx, entityType, entityID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting entity: %w", err)
	}

	if entity.Credentials.ForgeType != params.GithubEndpointType {
		return params.ScaleSet{}, runnerErrors.NewBadRequestError("scale sets are only supported for github entities")
	}

	template, err := r.findTemplate(ctx, entity, param.OSType, param.TemplateID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("failed to find suitable template: %w", err)
	}

	param.TemplateID = &template.ID

	ghCli, err := github.Client(ctx, entity)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating github client: %w", err)
	}

	scalesetCli, err := scalesets.NewClient(ghCli)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting scaleset client: %w", err)
	}

	runnerGroupID, err := ghCli.GetEntityRunnerGroupIDByName(ctx, param.GitHubRunnerGroup)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("failed to get github runner group for entity %s: %w", entity.ID, err)
	}

	createParam := &params.RunnerScaleSet{
		Name:          param.Name,
		RunnerGroupID: runnerGroupID,
		Labels:        param.GitHubLabels(),
		RunnerSetting: params.RunnerSetting{
			Ephemeral:     true,
			DisableUpdate: param.DisableUpdate,
		},
		Enabled: &param.Enabled,
	}

	runnerScaleSet, err := scalesetCli.CreateRunnerScaleSet(ctx, createParam)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating runner scale set: %w", err)
	}

	defer func() {
		if err != nil {
			if innerErr := scalesetCli.DeleteRunnerScaleSet(ctx, runnerScaleSet.ID); innerErr != nil {
				slog.With(slog.Any("error", innerErr)).ErrorContext(ctx, "failed to cleanup scale set")
			}
		}
	}()
	param.ScaleSetID = runnerScaleSet.ID

	scaleSet, err := r.store.CreateEntityScaleSet(ctx, entity, param)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating scale set: %w", err)
	}

	return scaleSet, nil
}

func (r *Runner) ListScaleSetInstances(ctx context.Context, scalesetID uint, outdatedOnly bool) ([]params.Instance, error) {
	if !auth.IsAdmin(ctx) {
		return nil, runnerErrors.ErrUnauthorized
	}

	instances, err := r.store.ListScaleSetInstances(ctx, scalesetID, outdatedOnly)
	if err != nil {
		return []params.Instance{}, fmt.Errorf("error fetching instances: %w", err)
	}
	return instances, nil
}

func (r *Runner) ListEntityScaleSets(ctx context.Context, entityType params.ForgeEntityType, entityID string) ([]params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return []params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}
	entity := params.ForgeEntity{
		ID:         entityID,
		EntityType: entityType,
	}
	scaleSets, err := r.store.ListEntityScaleSets(ctx, entity)
	if err != nil {
		return nil, fmt.Errorf("error fetching scale sets: %w", err)
	}
	return scaleSets, nil
}
