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
	"net/http/httptest"
	"testing"
)

func TestIsM5Hook(t *testing.T) {
	for hook, want := range map[string]bool{
		"auth_on_subscribe_m5": true,
		"on_unsubscribe_m5":    true,
		"auth_on_subscribe":    false,
		"on_unsubscribe":       false,
		"":                     false,
	} {
		req := httptest.NewRequest("POST", "/subscribe", nil)
		if hook != "" {
			req.Header.Set("vernemq-hook", hook)
		}
		if got := isM5Hook(req); got != want {
			t.Errorf("isM5Hook(%q) = %v, want %v", hook, got, want)
		}
	}
}

func TestWithPrefix(t *testing.T) {
	const device = "urn:infai:ses:device:1"
	for topic, want := range map[string]string{
		"local/x":          device + "/local/x",
		device + "/x":      device + "/x",
		device + "/#":      device + "/#",
		device + "x/y":     device + "/" + device + "x/y", // a longer id is no prefix
		"$share/g/local/#": device + "/$share/g/local/#",
	} {
		if got := withPrefix(device, topic); got != want {
			t.Errorf("withPrefix(%q) = %q, want %q", topic, got, want)
		}
	}
	if got := withPrefix(device+"/", "x"); got != device+"/x" {
		t.Errorf("prefix with trailing slash: got %q", got)
	}
}

// The MQTT 5 answer carries the topics under modifiers, and passes the subscription options of the request
// back unchanged; an MQTT 3/4 request has no options and gets none.
func TestSubscribeResultM5Format(t *testing.T) {
	request := `{"username":"user","client_id":"c","topics":[{"topic":"local/#","qos":1,"no_local":true,"rap":true,"retain_handling":"dont_send"},{"topic":"#","qos":0}]}`
	msg := SubscribeWebhookMsg{}
	if err := json.Unmarshal([]byte(request), &msg); err != nil {
		t.Fatal(err)
	}
	msg.Topics[0].Topic = withPrefix("urn:infai:ses:device:1", msg.Topics[0].Topic)
	msg.Topics[1].Qos = 128

	encoded, err := json.Marshal(SubscribeWebhookResultM5{Result: "ok", Modifiers: SubscribeModifiersM5{Topics: msg.Topics}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"result":"ok","modifiers":{"topics":[{"topic":"urn:infai:ses:device:1/local/#","qos":1,"no_local":true,"rap":true,"retain_handling":"dont_send"},{"topic":"#","qos":128}]}}`
	if string(encoded) != want {
		t.Errorf("got  %s\nwant %s", encoded, want)
	}

	encodedV4, err := json.Marshal(SubscribeWebhookResult{Result: "ok", Topics: []WebhookmsgTopic{{Topic: "a", Qos: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if string(encodedV4) != `{"result":"ok","topics":[{"topic":"a","qos":1}]}` {
		t.Errorf("MQTT 3/4 answer changed: %s", encodedV4)
	}
}
