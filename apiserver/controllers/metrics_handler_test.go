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

package controllers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/database/watcher"
	wsMetrics "github.com/cloudbase/garm/workers/websocket/metrics"
)

// The hub sends a snapshot every 5 seconds. A new client must not wait for it.
func TestMetricsHandlerSendsASnapshotAtOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The watcher is shared by the whole process, so it must outlive this test.
	watcher.InitWatcher(context.Background())
	hub := wsMetrics.NewMetricsHub(ctx)
	require.NoError(t, hub.Start())
	defer hub.Stop() //nolint:errcheck

	ctrl := &APIController{metricsHub: hub}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expires := time.Now().Add(time.Minute)
		ctx := auth.SetExpires(auth.SetUserID(auth.SetAdmin(r.Context(), true), "admin"), &expires)
		ctrl.MetricsHandler(w, r.WithContext(ctx))
	}))
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(2*time.Second)))
	_, data, err := conn.ReadMessage()
	require.NoError(t, err)
	require.Contains(t, string(data), "scale_sets")
}
