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

package scalesets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/go-github/v84/github"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/cloudbase/garm/params"
)

// clientWithAdminInfo returns a client that already holds valid tokens and
// sends its scale set requests to serverURL.
func clientWithAdminInfo(t *testing.T, serverURL string) *ScaleSetClient {
	t.Helper()
	cli, err := NewClient(githubClientWithCABundle(t, nil))
	require.NoError(t, err)

	expiresAt := time.Now().Add(time.Hour)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}).SignedString([]byte("test"))
	require.NoError(t, err)
	cli.runnerRegistrationToken = &github.RegistrationToken{ExpiresAt: &github.Timestamp{Time: expiresAt}}
	cli.actionsServiceInfo = &params.ActionsServiceAdminInfoResponse{URL: serverURL, Token: token}
	return cli
}

func TestDeleteMessageSession(t *testing.T) {
	tests := []struct {
		name   string
		status int
		fails  bool
	}{
		{name: "deleted", status: http.StatusNoContent},
		{name: "already gone", status: http.StatusNotFound},
		{name: "server error", status: http.StatusInternalServerError, fails: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()
			cli := clientWithAdminInfo(t, srv.URL)
			id := uuid.New()
			session := &MessageSession{session: &params.RunnerScaleSetSession{
				SessionID:      &id,
				RunnerScaleSet: &params.RunnerScaleSet{ID: 1},
			}}

			err := cli.DeleteMessageSession(context.Background(), session)
			require.Equal(t, tc.fails, err != nil, "error: %v", err)
		})
	}
}
