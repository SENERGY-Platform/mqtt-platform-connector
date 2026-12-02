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
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/SENERGY-Platform/mqtt-platform-connector/lib/configuration"
	platform_connector_lib "github.com/SENERGY-Platform/platform-connector-lib"
)

func TestSendEventErrorRejectsFailedKafkaWrite(t *testing.T) {
	recorder := httptest.NewRecorder()
	err := fmt.Errorf("%w: %w", platform_connector_lib.ErrKafkaProduce, errors.New("topic partition has no leader"))

	sendEventError(recorder, configuration.Config{}, err)

	response := ErrorResponse{}
	if decodeErr := json.Unmarshal(recorder.Body.Bytes(), &response); decodeErr != nil {
		t.Fatalf("expected an error response, got %q: %v", recorder.Body.String(), decodeErr)
	}
	if response.Result.Error == "" {
		t.Fatalf("expected the broker to be told to reject the message, got %q", recorder.Body.String())
	}
}

func TestSendEventErrorAcceptsOtherErrors(t *testing.T) {
	recorder := httptest.NewRecorder()

	sendEventError(recorder, configuration.Config{}, errors.New("unexpected field"))

	response := OkResponse{}
	if decodeErr := json.Unmarshal(recorder.Body.Bytes(), &response); decodeErr != nil || response.Result != "ok" {
		t.Fatalf("expected the message to be accepted, got %q", recorder.Body.String())
	}
}
