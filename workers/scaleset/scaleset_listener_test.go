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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/go-github/v84/github"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/cloudbase/garm/internal/capacity"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common/mocks"
	"github.com/cloudbase/garm/util/github/scalesets"
)

// sessionOn opens a message session at a mock GitHub that holds every poll
// open, and sends the capacity of each poll to polls.
func sessionOn(t *testing.T, polls chan<- string) *scalesets.MessageSession {
	t.Helper()
	expires := time.Now().Add(time.Hour)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(expires),
	}).SignedString([]byte("test"))
	require.NoError(t, err)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var answer any
		switch {
		case r.URL.Path == "/queue":
			polls <- r.Header.Get("X-ScaleSetMaxCapacity")
			<-r.Context().Done()
			return
		case strings.HasSuffix(r.URL.Path, "/sessions"):
			id := uuid.New()
			answer = params.RunnerScaleSetSession{
				SessionID:               &id,
				MessageQueueURL:         srv.URL + "/queue",
				MessageQueueAccessToken: token,
				RunnerScaleSet:          &params.RunnerScaleSet{ID: 1},
			}
		default:
			answer = params.ActionsServiceAdminInfoResponse{URL: srv.URL, Token: token}
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(srv.Close)

	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)
	cli := mocks.NewGithubClient(t)
	cli.On("GetEntity").Return(params.ForgeEntity{Owner: "org", EntityType: params.ForgeEntityTypeOrganization}).Maybe()
	cli.On("GithubBaseURL").Return(baseURL).Maybe()
	cli.On("CreateEntityRegistrationToken", mock.Anything).Return(&github.RegistrationToken{
		Token: github.Ptr("test"), ExpiresAt: &github.Timestamp{Time: expires},
	}, nil, nil)
	scaleSetCli, err := scalesets.NewClient(cli)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	session, err := scaleSetCli.CreateMessageSession(ctx, 1, "test")
	require.NoError(t, err)
	return session
}

func nextPoll(t *testing.T, polls <-chan string) string {
	t.Helper()
	select {
	case poll := <-polls:
		return poll
	case <-time.After(5 * time.Second):
		t.Fatal("no poll")
		return ""
	}
}

func TestListenerPollsAgainWhenTheOfferChanges(t *testing.T) {
	budget := capacity.New(16, map[string]uint{"small": 8, "large": 16})
	small := workerOn(t, budget, 1, "small", workerWith(0, 0, 2))
	small.updateCapacityLocked()

	polls := make(chan string, 10)
	ctx, cancel := context.WithCancel(context.Background())
	l := newListener(ctx, small)
	l.listenerCtx, l.cancelFunc = context.WithCancel(ctx)
	l.messageSession = sessionOn(t, polls)
	l.quit = make(chan struct{})
	l.loopExited = make(chan struct{})
	go l.loop()
	defer func() {
		cancel()
		<-l.loopExited
	}()

	require.Equal(t, "2", nextPoll(t, polls))
	budget.Update(2, capacity.Usage{Flavor: "large", MaxRunners: 1, Target: 1, Runners: 1})
	require.Equal(t, "0", nextPoll(t, polls))
	budget.Remove(2)
	require.Equal(t, "2", nextPoll(t, polls))
	require.Empty(t, polls)
}

func TestListenerStartsOverOnAnotherScaleSet(t *testing.T) {
	w := workerWith(0, 0, 2)
	w.scaleSet.ScaleSetID, w.scaleSet.LastMessageID = 1, 7
	l := newListener(context.Background(), w)
	require.Equal(t, int64(7), l.lastMessageID)

	// The number in the scale set can be behind the one of the listener.
	l.lastMessageID = 8
	l.followScaleSet(w.scaleSet)
	require.Equal(t, int64(8), l.lastMessageID)

	w.scaleSet.ScaleSetID, w.scaleSet.LastMessageID = 2, 0
	l.followScaleSet(w.scaleSet)
	require.Equal(t, int64(0), l.lastMessageID)
}
