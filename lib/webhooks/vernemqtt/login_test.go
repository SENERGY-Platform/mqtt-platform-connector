/*
 * Copyright 2026 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package vernemqtt

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SENERGY-Platform/mqtt-platform-connector/lib/configuration"
	platform_connector_lib "github.com/SENERGY-Platform/platform-connector-lib"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

type connectionLogMock struct{}

func (connectionLogMock) Connect(string)                     {}
func (connectionLogMock) Disconnect(string)                  {}
func (connectionLogMock) Subscribe(string, string, string)   {}
func (connectionLogMock) Unsubscribe(string, string, string) {}
func (connectionLogMock) SetCleanSession(string, bool)       {}

// runFailingLogin sends a login webhook for username while the auth
// endpoint answers every token request with status and the given body, and
// returns the handler's JSON log output.
func runFailingLogin(t *testing.T, authMethod string, username string, password string, status int, authBody string) string {
	t.Helper()
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(authBody))
	}))
	defer auth.Close()

	config := configuration.Config{
		MqttAuthMethod:    authMethod,
		AuthClientId:      "auth-client",
		SecRemoteProtocol: "mqtt",
	}
	connector, err := platform_connector_lib.New(platform_connector_lib.Config{
		AuthEndpoint: auth.URL,
		AuthClientId: config.AuthClientId,
	})
	if err != nil {
		t.Fatal(err)
	}

	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	body := `{"peer_addr":"10.0.0.7","peer_port":41310,"mountpoint":"","client_id":"client-1","username":"` + username + `","password":"` + password + `","clean_session":true}`
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	rec := httptest.NewRecorder()
	login(rec, req, config, connector, connectionLogMock{}, logger)
	return logs.String()
}

func TestLoginDoesNotLogPassword(t *testing.T) {
	const password = "test-secret-pw-4711"

	for name, status := range map[string]int{
		"auth answers 401": http.StatusUnauthorized,
		"auth answers 500": http.StatusInternalServerError,
	} {
		t.Run(name, func(t *testing.T) {
			out := runFailingLogin(t, "password", "alice", password, status, `{"error":"invalid_grant"}`)
			if !strings.Contains(out, "unable to get user token") {
				t.Fatalf("failing login path not reached, log: %s", out)
			}
			if strings.Contains(out, password) {
				t.Errorf("password found in log output: %s", strings.ReplaceAll(out, password, "<PASSWORD>"))
			}
			for _, field := range []string{"alice", "client-1", "10.0.0.7"} {
				if !strings.Contains(out, field) {
					t.Errorf("expected %q in log output: %s", field, out)
				}
			}
		})
	}
}

// A client presenting wrong credentials is not a platform fault and must not
// show up as ERROR in platform monitoring (SNRGY-4643). Only a failure of the
// auth endpoint itself is logged as ERROR.
func TestLoginLogLevel(t *testing.T) {
	const invalidGrant = `{"error":"invalid_grant","error_description":"Invalid user credentials"}`

	cases := []struct {
		name       string
		authMethod string
		status     int
		wantLevel  string
	}{
		{"rejected password login is logged at INFO", "password", http.StatusUnauthorized, "INFO"},
		{"rejected certificate login is logged at INFO", "certificate", http.StatusBadRequest, "INFO"},
		{"auth endpoint failure on password login is logged at ERROR", "password", http.StatusInternalServerError, "ERROR"},
		{"auth endpoint failure on certificate login is logged at ERROR", "certificate", http.StatusInternalServerError, "ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := runFailingLogin(t, tc.authMethod, "alice", "wrong-pw", tc.status, invalidGrant)

			var record map[string]any
			for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
				var r map[string]any
				if err := json.Unmarshal([]byte(line), &r); err != nil {
					t.Fatalf("log line is not JSON: %q", line)
				}
				if r["msg"] == "unable to get user token" {
					record = r
				}
			}
			if record == nil {
				t.Fatalf("failing login path not reached, log: %s", out)
			}
			if record["level"] != tc.wantLevel {
				t.Errorf("level = %v, want %s; record: %v", record["level"], tc.wantLevel, record)
			}
			if errText, _ := record["error"].(string); strings.Contains(errText, "%!") {
				t.Errorf("error field contains a broken format verb: %q", errText)
			}
		})
	}
}

// Rejected logins are counted per auth method and username, an empty username
// standing for the anonymous logins of internet scanners (SNRGY-4725). A failure
// of the auth endpoint is not a rejection.
func TestLoginRejectedMetric(t *testing.T) {
	const invalidGrant = `{"error":"invalid_grant","error_description":"Invalid user credentials"}`

	cases := []struct {
		name          string
		authMethod    string
		username      string
		status        int
		wantIncrement float64
	}{
		{"rejected anonymous login counts under an empty username", "password", "", http.StatusUnauthorized, 1},
		{"rejected login counts under the username sent", "password", "alice", http.StatusUnauthorized, 1},
		{"rejected certificate login counts under its own method", "certificate", "bob", http.StatusBadRequest, 1},
		{"auth endpoint failure is not counted", "password", "carol", http.StatusInternalServerError, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			counter := loginsRejected.WithLabelValues(tc.authMethod, tc.username)
			before := testutil.ToFloat64(counter)

			runFailingLogin(t, tc.authMethod, tc.username, "", tc.status, invalidGrant)

			if got := testutil.ToFloat64(counter) - before; got != tc.wantIncrement {
				t.Errorf("connector_login_rejected_total{auth_method=%q, username=%q} grew by %v, want %v", tc.authMethod, tc.username, got, tc.wantIncrement)
			}
		})
	}
}
