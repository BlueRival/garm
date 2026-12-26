// Copyright 2026 Cloudbase Solutions SRL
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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/database"
	dbCommon "github.com/cloudbase/garm/database/common"
	garmTesting "github.com/cloudbase/garm/internal/testing"
	"github.com/cloudbase/garm/params"
)

// apiBasePath is where the fake serves the REST API. go-github appends
// api/v3/ to any enterprise base whose host is not api.github.com, so this is
// the path the client actually uses and every REST route has to sit under it.
// The runner registration the scale set client exchanges its token at is one
// of those routes, which is what GHES gets wrong when the path is resolved
// against the host root instead of the API base.
const apiBasePath = "/api/v3"

// fakeGithub answers with success for a zero actionsServiceStatus.
type fakeGithub struct {
	actionsServiceStatus int
	deleteStatus         int
	createStatus         int
	// requests receives the method and body of each change of a scale set.
	requests *[]string
}

func (f fakeGithub) serve(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("POST "+apiBasePath+"/repos/test-owner/test-repo/actions/runners/registration-token", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"token": "registration-token"}`)
	})
	mux.HandleFunc("POST "+apiBasePath+"/actions/runner-registration", func(w http.ResponseWriter, _ *http.Request) {
		if f.actionsServiceStatus != 0 {
			w.WriteHeader(f.actionsServiceStatus)
			return
		}
		fmt.Fprintf(w, `{"url": %q, "token": "actions-token"}`, srv.URL+"/pipeline")
	})
	mux.HandleFunc("DELETE /pipeline/_apis/runtime/runnerscalesets/{id}", func(w http.ResponseWriter, r *http.Request) {
		if f.requests != nil {
			*f.requests = append(*f.requests, "DELETE "+r.PathValue("id"))
		}
		w.WriteHeader(f.deleteStatus)
	})
	record := func(r *http.Request) {
		if f.requests != nil {
			body, _ := io.ReadAll(r.Body)
			*f.requests = append(*f.requests, r.Method+" "+string(body))
		}
	}
	// GitHub answers an update of the labels with success and keeps the old ones.
	mux.HandleFunc("PATCH /pipeline/_apis/runtime/runnerscalesets/{id}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		fmt.Fprint(w, `{}`)
	})
	mux.HandleFunc("POST /pipeline/_apis/runtime/runnerscalesets", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if f.createStatus != 0 {
			w.WriteHeader(f.createStatus)
			return
		}
		fmt.Fprint(w, `{"id": 2}`)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// scaleSetOn returns a database with one scale set, whose repository is on the given GitHub.
func scaleSetOn(t *testing.T, fake fakeGithub, labels ...string) (context.Context, dbCommon.Store, params.ScaleSet) {
	t.Helper()
	srv := fake.serve(t)

	db, err := database.NewDatabase(context.Background(), garmTesting.GetTestSqliteDBConfig(t))
	require.NoError(t, err)
	ctx := garmTesting.ImpersonateAdminContext(context.Background(), db, t)

	endpoint, err := db.CreateGithubEndpoint(ctx, params.CreateGithubEndpointParams{
		Name:          "fake-github",
		APIBaseURL:    srv.URL + apiBasePath + "/",
		UploadBaseURL: srv.URL + "/api/uploads/",
		BaseURL:       srv.URL,
	})
	require.NoError(t, err)
	creds := garmTesting.CreateTestGithubCredentials(ctx, "fake-github-creds", db, t, endpoint)
	repo, err := db.CreateRepository(ctx, "test-owner", "test-repo", creds, "secret", params.PoolBalancerTypeRoundRobin, false)
	require.NoError(t, err)
	entity, err := repo.GetEntity()
	require.NoError(t, err)
	scaleSet, err := db.CreateEntityScaleSet(ctx, entity, params.CreateScaleSetParams{
		Name:         "test-scaleset",
		ScaleSetID:   1,
		ProviderName: "test-provider",
		MaxRunners:   1,
		Image:        "test-image",
		Flavor:       "test-flavor",
		Labels:       labels,
	})
	require.NoError(t, err)
	return ctx, db, scaleSet
}

func TestDeleteScaleSetByID(t *testing.T) {
	tests := []struct {
		name    string
		github  fakeGithub
		bypass  bool
		wantErr bool
	}{
		{
			name:   "deleted on github",
			github: fakeGithub{deleteStatus: http.StatusNoContent},
		},
		{
			name:   "already gone from github",
			github: fakeGithub{deleteStatus: http.StatusNotFound},
		},
		{
			name:    "actions service does not resolve the entity",
			github:  fakeGithub{actionsServiceStatus: http.StatusNotFound},
			wantErr: true,
		},
		{
			name:    "github fails the delete",
			github:  fakeGithub{deleteStatus: http.StatusInternalServerError},
			wantErr: true,
		},
		{
			name:   "bypass with an unresolved entity",
			github: fakeGithub{actionsServiceStatus: http.StatusNotFound},
			bypass: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, db, scaleSet := scaleSetOn(t, tt.github)
			r := &Runner{ctx: ctx, store: db}
			err := r.DeleteScaleSetByID(ctx, scaleSet.ID, tt.bypass)
			_, getErr := db.GetScaleSetByID(ctx, scaleSet.ID)
			if tt.wantErr {
				require.Error(t, err)
				require.NoError(t, getErr)
			} else {
				require.NoError(t, err)
				require.ErrorIs(t, getErr, runnerErrors.ErrNotFound)
			}
		})
	}
}

func TestUpdateScaleSetLabels(t *testing.T) {
	list := func(labels ...string) *[]string { return &labels }
	yes := true
	kept := []string{"linux", "x64"}
	tests := []struct {
		name         string
		param        params.UpdateScaleSetParams
		enabled      bool
		runner       bool
		deleteStatus int
		createStatus int
		methods      []string
		sent         []string // the labels of the scale set that GitHub was asked to create
		stored       []string
		scaleSetID   int
		wantErr      bool
	}{
		{name: "replaced", param: params.UpdateScaleSetParams{Labels: list("linux", "gpu")}, methods: []string{"DELETE", "POST"}, sent: []string{"test-scaleset", "linux", "gpu"}, stored: []string{"linux", "gpu"}, scaleSetID: 2},
		{name: "replaced and enabled at once", param: params.UpdateScaleSetParams{Labels: list("gpu"), Enabled: &yes}, methods: []string{"DELETE", "POST"}, sent: []string{"test-scaleset", "gpu"}, stored: []string{"gpu"}, scaleSetID: 2},
		{name: "all removed", param: params.UpdateScaleSetParams{Labels: list()}, methods: []string{"DELETE", "POST"}, sent: []string{"test-scaleset"}, stored: []string{}, scaleSetID: 2},
		{name: "a new name is a new label", param: params.UpdateScaleSetParams{Name: "renamed"}, methods: []string{"DELETE", "POST"}, sent: []string{"renamed", "linux", "x64"}, stored: kept, scaleSetID: 2},
		{name: "already gone from GitHub", param: params.UpdateScaleSetParams{Labels: list("gpu")}, deleteStatus: http.StatusNotFound, methods: []string{"DELETE", "POST"}, sent: []string{"test-scaleset", "gpu"}, stored: []string{"gpu"}, scaleSetID: 2},
		{name: "unchanged", param: params.UpdateScaleSetParams{Labels: list("linux", "x64")}, enabled: true, stored: kept, scaleSetID: 1},
		{name: "in another order", param: params.UpdateScaleSetParams{Labels: list("x64", "linux")}, enabled: true, stored: kept, scaleSetID: 1},
		{name: "not named", param: params.UpdateScaleSetParams{Flavor: "other"}, enabled: true, stored: kept, scaleSetID: 1},
		{name: "empty label", param: params.UpdateScaleSetParams{Labels: list("linux", " ")}, stored: kept, scaleSetID: 1, wantErr: true},
		{name: "scale set is enabled", param: params.UpdateScaleSetParams{Labels: list("gpu")}, enabled: true, stored: kept, scaleSetID: 1, wantErr: true},
		{name: "scale set has runners", param: params.UpdateScaleSetParams{Labels: list("gpu")}, runner: true, stored: kept, scaleSetID: 1, wantErr: true},
		{name: "GitHub fails the delete", param: params.UpdateScaleSetParams{Labels: list("gpu")}, deleteStatus: http.StatusInternalServerError, methods: []string{"DELETE"}, stored: kept, scaleSetID: 1, wantErr: true},
		{name: "GitHub fails the create", param: params.UpdateScaleSetParams{Labels: list("gpu")}, createStatus: http.StatusInternalServerError, methods: []string{"DELETE", "POST"}, sent: []string{"test-scaleset", "gpu"}, stored: kept, scaleSetID: 1, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := []string{}
			if tt.deleteStatus == 0 {
				tt.deleteStatus = http.StatusNoContent
			}
			ctx, db, scaleSet := scaleSetOn(t, fakeGithub{deleteStatus: tt.deleteStatus, createStatus: tt.createStatus, requests: &requests}, kept...)
			entity, err := scaleSet.GetEntity()
			require.NoError(t, err)
			_, err = db.UpdateEntityScaleSet(ctx, entity, scaleSet.ID, params.UpdateScaleSetParams{Enabled: &tt.enabled}, nil)
			require.NoError(t, err)
			require.NoError(t, db.SetScaleSetLastMessageID(ctx, scaleSet.ID, 7))
			if tt.runner {
				_, err = db.CreateScaleSetInstance(ctx, scaleSet.ID, params.CreateInstanceParams{Name: "runner-1", OSType: "linux", OSArch: "amd64"})
				require.NoError(t, err)
			}

			_, err = (&Runner{ctx: ctx, store: db}).UpdateScaleSetByID(ctx, scaleSet.ID, tt.param)
			require.Equal(t, tt.wantErr, err != nil, "%v", err)

			after, err := db.GetScaleSetByID(ctx, scaleSet.ID)
			require.NoError(t, err)
			stored := []string{}
			for _, tag := range after.Tags {
				stored = append(stored, tag.Name)
			}
			require.ElementsMatch(t, tt.stored, stored)
			require.Equal(t, tt.scaleSetID, after.ScaleSetID)
			// The messages of a new scale set are counted from the start.
			wantMessage := int64(7)
			if tt.scaleSetID == 2 {
				wantMessage = 0
			}
			require.Equal(t, wantMessage, after.LastMessageID)

			methods := []string{}
			sent := []string{}
			for _, request := range requests {
				method, body, _ := strings.Cut(request, " ")
				methods = append(methods, method)
				if method != http.MethodPost {
					continue
				}
				var created params.RunnerScaleSet
				require.NoError(t, json.Unmarshal([]byte(body), &created))
				for _, label := range created.Labels {
					require.Equal(t, "System", label.Type)
					sent = append(sent, label.Name)
				}
			}
			require.ElementsMatch(t, tt.methods, methods)
			require.ElementsMatch(t, tt.sent, sent)
		})
	}
}
