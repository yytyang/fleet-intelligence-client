// SPDX-FileCopyrightText: Copyright (c) 2026, NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

type response struct {
	path        string
	query       map[string]string
	contentType string
	body        string
}

// TestCLI builds the shipped entry point and exercises it against a local Fleet Intelligence API.
func TestCLI(t *testing.T) {
	binary := buildCLI(t)
	const inventoryCSV = "Node UUID,Hostname,Verification Check\nnode-qa-1,gpu-qa-1,Verified\n"

	cases := []struct {
		name      string
		args      []string
		responses []response
		want      string
		window    time.Duration
	}{
		{
			name: "fleet overview",
			args: []string{"overview"},
			responses: []response{{
				path: "/v1/overview",
				body: `{"nodesCount":23,"healthNodeCount":18,"healthPercentage":78,"gpusCount":64}`,
			}},
			want: `"nodesCount":23`,
		},
		{
			name: "compute zone ID filter",
			args: []string{"computezone", "list", "--zone-ids", "zone-qa"},
			responses: []response{{
				path:  "/v1/computezones",
				query: map[string]string{"computeZoneIds": "zone-qa"},
				body:  `{"computezones":[{"id":"zone-qa","name":"QA zone"}],"page":0,"pageSize":20,"total":1,"hasMore":false}`,
			}},
			want: `"name":"QA zone"`,
		},
		{
			name: "node group health filter",
			args: []string{"nodegroup", "list", "--health", "Unhealthy"},
			responses: []response{{
				path:  "/v1/nodegroups",
				query: map[string]string{"healthStatuses": "Unhealthy"},
				body:  `{"nodeGroups":[{"id":"group-qa","name":"QA group","healthState":"Unhealthy"}],"page":0,"pageSize":20,"total":1,"hasMore":false}`,
			}},
			want: `"healthState":"Unhealthy"`,
		},
		{
			name: "node hostname filter",
			args: []string{"node", "list", "--data-source", "inband", "--hostname", "gpu-qa"},
			responses: []response{{
				path:  "/v1/nodes",
				query: map[string]string{"dataSource": "inband", "hostname": "gpu-qa"},
				body:  `{"nodes":[{"nodeUUID":"node-qa-1","hostname":"gpu-qa-1"}],"page":0,"pageSize":20,"total":1,"hasMore":false}`,
			}},
			want: `"hostname":"gpu-qa-1"`,
		},
		{
			name: "node alert component filter",
			args: []string{"alert", "node", "node-qa-1", "--component-type", "GPU"},
			responses: []response{{
				path:  "/v1/alert_timeline/nodes/node-qa-1/alerts",
				query: map[string]string{"componentTypes": "GPU"},
				body:  `{"nodeUuid":"node-qa-1","alerts":[{"alertUuid":"alert-qa-1","component":"GPU"}],"page":0,"pageSize":20,"total":1,"hasMore":false}`,
			}},
			want: `"alertUuid":"alert-qa-1"`,
		},
		{
			name: "event list time window",
			args: []string{"event", "list", "--window", "12h"},
			responses: []response{
				{
					path:  "/v1/events/page",
					query: map[string]string{"timeMode": "absolute"},
					body:  `{"events":[{"eventId":"event-qa-1","name":"sample-event"}],"page":0,"pageSize":50,"total":1,"hasMore":false}`,
				},
				{
					path:  "/v1/events/count",
					query: map[string]string{"timeMode": "absolute"},
					body:  `{"total":1}`,
				},
			},
			want:   `"eventId":"event-qa-1"`,
			window: 12 * time.Hour,
		},
		{
			name: "event buckets time window",
			args: []string{"event", "buckets", "--window", "8h", "--max-buckets", "20"},
			responses: []response{{
				path:  "/v1/events/buckets",
				query: map[string]string{"window": "8h", "maxBuckets": "20"},
				body:  `{"bucketInterval":"1h","buckets":[{"startTime":"2026-01-01T00:00:00Z","endTime":"2026-01-01T01:00:00Z","count":7}]}`,
			}},
			want: `"count":7`,
		},
		{
			name: "tag prefix",
			args: []string{"tag", "list", "--prefix", "qa"},
			responses: []response{{
				path:  "/v1/tags",
				query: map[string]string{"prefix": "qa"},
				body:  `{"tags":["qa-batch","qa-training"]}`,
			}},
			want: `"tags":["qa-batch","qa-training"]`,
		},
		{
			name: "inventory CSV",
			args: []string{"report", "inventory", "--data-source", "inband", "--format", "csv"},
			responses: []response{{
				path:        "/v1/reports/inventory",
				query:       map[string]string{"dataSource": "inband"},
				contentType: "text/csv",
				body:        inventoryCSV,
			}},
		},
		{
			name: "error report overview",
			args: []string{"report", "error", "--view", "overview", "--window", "6h"},
			responses: []response{{
				path:  "/v1/reports/error",
				query: map[string]string{"view": "overview", "timeMode": "relative", "window": "6h"},
				body:  `{"totalErrors":17}`,
			}},
			want: `"totalErrors":17`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const apiKey = "mock-api-key"
			var mu sync.Mutex
			calls := make(map[string]int)
			ranges := make(map[string][2]string)
			responses := make(map[string]response)
			for _, reply := range tc.responses {
				responses[reply.path] = reply
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reply, ok := responses[r.URL.Path]
				if !ok || r.Method != http.MethodGet {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				if r.Header.Get("Authorization") != "Bearer "+apiKey {
					t.Error("CLI did not send the mock API credential")
					http.Error(w, "missing authorization", http.StatusUnauthorized)
					return
				}
				query := r.URL.Query()
				mu.Lock()
				calls[r.URL.Path]++
				ranges[r.URL.Path] = [2]string{query.Get("startTime"), query.Get("endTime")}
				mu.Unlock()
				for key, want := range reply.query {
					if got := query.Get(key); got != want {
						t.Errorf("%s query %s = %q, want %q", r.URL.Path, key, got, want)
					}
				}
				contentType := reply.contentType
				if contentType == "" {
					contentType = "application/json"
				}
				w.Header().Set("Content-Type", contentType)
				fmt.Fprint(w, reply.body)
			}))
			defer server.Close()

			args := tc.args
			if tc.want != "" {
				args = append(args, "--output", "json")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, args...)
			home := t.TempDir()
			cmd.Env = append(cmd.Environ(), "HOME="+home, "USERPROFILE="+home,
				"NVFLEETINT_API_URL="+server.URL, "NVFLEETINT_API_KEY="+apiKey)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("nvfleetint %v: %v\nstdout: %s\nstderr: %s", args, err, out, &stderr)
			}
			mu.Lock()
			for path := range responses {
				if calls[path] != 1 {
					t.Errorf("%s was requested %d times, want 1", path, calls[path])
				}
			}
			pageRange, countRange := ranges["/v1/events/page"], ranges["/v1/events/count"]
			mu.Unlock()

			if tc.window != 0 {
				checkEventWindow(t, pageRange, countRange, tc.window)
			}
			if tc.want == "" {
				if got := string(out); got != inventoryCSV {
					t.Fatalf("CSV = %q, want %q", got, inventoryCSV)
				}
				return
			}
			checkJSON(t, out, tc.want)
		})
	}
}

// checkEventWindow verifies that event rows and their count use the same fixed range.
func checkEventWindow(t *testing.T, pageRange, countRange [2]string, want time.Duration) {
	t.Helper()
	start, startErr := time.Parse(time.RFC3339, pageRange[0])
	end, endErr := time.Parse(time.RFC3339, pageRange[1])
	if startErr != nil || endErr != nil || end.Sub(start) != want {
		t.Fatalf("event page range %v does not span %s", pageRange, want)
	}
	if countRange != pageRange {
		t.Fatalf("event count range %v differs from page range %v", countRange, pageRange)
	}
}

// buildCLI compiles the actual binary once for all scenarios.
func buildCLI(t *testing.T) string {
	t.Helper()
	name := "nvfleetint"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/nvfleetint")
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build nvfleetint: %v\n%s", err, out)
	}
	return binary
}

// checkJSON validates the JSON document before checking the expected output field.
func checkJSON(t *testing.T, out []byte, want string) {
	t.Helper()
	var compact bytes.Buffer
	if err := json.Compact(&compact, out); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if !bytes.Contains(compact.Bytes(), []byte(want)) {
		t.Fatalf("output missing %s:\n%s", want, out)
	}
}
