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
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-github/v84/github"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	commonParams "github.com/cloudbase/garm-provider-common/params"
	"github.com/cloudbase/garm/cache"
	storeMocks "github.com/cloudbase/garm/database/common/mocks"
	"github.com/cloudbase/garm/locking"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common"
	"github.com/cloudbase/garm/runner/common/mocks"
)

// mockGitHub answers the two requests that remove a runner, and returns the paths of the removals.
func mockGitHub(t *testing.T, entity params.ForgeEntity) *[]string {
	t.Helper()
	removed := &[]string{}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			*removed = append(*removed, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		claims := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, time.Now().Add(time.Hour).Unix())))
		_ = json.NewEncoder(w).Encode(map[string]string{"url": server.URL, "token": "eyJhbGciOiJIUzI1NiJ9." + claims + ".c2ln"})
	}))
	t.Cleanup(server.Close)

	base, err := url.Parse(server.URL + "/")
	require.NoError(t, err)
	client := mocks.NewGithubClient(t)
	client.On("GetEntity").Return(entity)
	client.On("GithubBaseURL").Return(base)
	client.On("CreateEntityRegistrationToken", mock.Anything).Return(&github.RegistrationToken{
		Token:     github.Ptr("token"),
		ExpiresAt: &github.Timestamp{Time: time.Now().Add(time.Hour)},
	}, nil, nil)
	cache.SetGithubClient(entity.ID, client)
	return removed
}

// A VM can be removed outside GARM. The runner must not keep its place in the scale set, because
// the job that waits for it would wait for ever.
func TestRunnerWithoutVMIsRemoved(t *testing.T) {
	orgID := uuid.NewString()
	entity := params.ForgeEntity{ID: orgID, EntityType: params.ForgeEntityTypeOrganization, Owner: "org"}
	removed := mockGitHub(t, entity)

	locker, err := locking.NewLocalLocker(context.Background(), nil)
	require.NoError(t, err)
	// Another test may have registered one already. Either will do.
	_ = locking.RegisterLocker(locker)

	w := workerWith(0, 3, 3)
	w.ctx = context.Background()
	w.consumerID = "test-" + orgID
	w.scaleSet.ID = 7
	w.scaleSet.OrgID = orgID
	w.scaleSet.ExtraSpecs = json.RawMessage(`{"a":1}`)
	w.pseudoPoolID = "pool-of-the-scale-set"
	w.legacyPoolIDDrained = true
	add := func(name string, agentID int64, status commonParams.InstanceStatus) {
		w.runners[name] = params.Instance{ID: name, Name: name, AgentID: agentID, Status: status, RunnerStatus: params.RunnerPending}
	}
	add("present", 1, commonParams.InstanceRunning)
	add("gone", 2, commonParams.InstanceRunning)
	add("being-made", 3, commonParams.InstanceCreating)
	require.Equal(t, 3, w.usableRunnerCount())

	knowsScaleSet := func(base common.ProviderBaseParams) bool {
		return base.PoolInfo.ID == w.pseudoPoolID && string(base.PoolInfo.ExtraSpecs) == `{"a":1}`
	}
	provider := mocks.NewProvider(t)
	provider.On("ListInstances", mock.Anything, w.pseudoPoolID, mock.MatchedBy(func(p common.ListInstancesParams) bool {
		return knowsScaleSet(p.ListInstancesV011.ProviderBaseParams)
	})).Return([]commonParams.ProviderInstance{{Name: "present"}, {Name: "unknown"}}, nil)
	provider.On("DeleteInstance", mock.Anything, "unknown", mock.MatchedBy(func(p common.DeleteInstanceParams) bool {
		return knowsScaleSet(p.DeleteInstanceV011.ProviderBaseParams)
	})).Return(nil).Once()
	w.provider = provider

	store := storeMocks.NewStore(t)
	store.On("UpdateInstance", mock.Anything, "gone", params.UpdateInstanceParams{Status: commonParams.InstancePendingDelete}).
		Return(params.Instance{ID: "gone", Name: "gone", Status: commonParams.InstancePendingDelete}, nil).Once()
	w.store = store

	require.NoError(t, w.consolidateProviderState())

	require.Len(t, *removed, 1)
	require.True(t, strings.HasSuffix((*removed)[0], "/2"), "GitHub must forget the runner too")
	require.Equal(t, commonParams.InstanceRunning, w.runners["present"].Status)
	require.Equal(t, commonParams.InstanceCreating, w.runners["being-made"].Status)
	require.Equal(t, 2, w.usableRunnerCount(), "its place is free for a new runner")
}
