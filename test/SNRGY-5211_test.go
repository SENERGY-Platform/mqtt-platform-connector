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

package test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/SENERGY-Platform/mqtt-platform-connector/lib"
	"github.com/SENERGY-Platform/mqtt-platform-connector/lib/configuration"
	"github.com/SENERGY-Platform/mqtt-platform-connector/test/client"
	"github.com/SENERGY-Platform/mqtt-platform-connector/test/server"
	"github.com/SENERGY-Platform/mqtt-platform-connector/test/server/mock/auth"
	"github.com/google/uuid"
)

type receivedTopics struct {
	mux    sync.Mutex
	topics []string
}

func (this *receivedTopics) add(topic string, _ []byte) {
	this.mux.Lock()
	defer this.mux.Unlock()
	this.topics = append(this.topics, topic)
}

func (this *receivedTopics) list() []string {
	this.mux.Lock()
	defer this.mux.Unlock()
	return slices.Clone(this.topics)
}

func (this *receivedTopics) has(topic string) bool {
	return slices.Contains(this.list(), topic)
}

// The broker on senergy accepts MQTT 3, 4 and 5 and calls the same webhooks for auth_on_subscribe and
// auth_on_subscribe_m5, and for on_unsubscribe and on_unsubscribe_m5. The rejection of a subscription and
// the rewrite into the namespace of the device must hold for both protocol versions (SNRGY-5211).
func TestSNRGY5211(t *testing.T) {
	defaultConfig, err := configuration.Load("../config.json")
	if err != nil {
		t.Fatal(err)
	}
	defaultConfig.InitTopics = true
	defaultConfig.PublishToPostgres = true
	defaultConfig.MqttAuthMethod = "password"
	defaultConfig.MqttVersion = "3,4,5" // like the broker on senergy; registers the m5 hooks

	wg := &sync.WaitGroup{}
	defer wg.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	config, clientBroker, err := server.New(ctx, wg, defaultConfig)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	err = lib.Start(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1 * time.Second)

	deviceLocalId := "local5211"
	deviceId := "urn:infai:ses:device:5211a5b6-7a57-41fc-a959-1f04892b5c5e"
	serviceLocalId := "service5211"
	serviceId := "urn:infai:ses:service:5211a5b6-9e3f-408a-ab5c-b3040ab99470"

	protocol := createTestProtocol(t, config)
	deviceType := createTestDeviceTypeWithTextPayload(t, config, protocol, serviceLocalId, serviceId)
	createTestDeviceWithUserToken(t, auth.UserToken, config, deviceType, deviceLocalId, deviceId)

	admin, err := client.New(clientBroker, config.AuthClientId, config.AuthClientSecret, uuid.NewString(), "password", client.MQTT4, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Stop()
	publish := func(t *testing.T, topic string) {
		t.Helper()
		if err := admin.Publish(topic, "foobar", 2); err != nil {
			t.Fatal(err)
		}
	}

	for _, version := range []client.MqttVersion{client.MQTT4, client.MQTT5} {
		v := fmt.Sprintf("v%d", version+4)
		t.Run(v, func(t *testing.T) {
			t.Run("# subscription is denied", func(t *testing.T) {
				c, err := client.New(clientBroker, "user", "user", uuid.NewString(), "password", version, true, true)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Stop()
				received := &receivedTopics{}
				_ = c.Subscribe("#", 2, received.add) // a rejection may surface as error or as failure reason code
				publish(t, "foo/"+v)
				publish(t, deviceId+"/"+v+"/hash-check")
				time.Sleep(2 * time.Second)
				if topics := received.list(); len(topics) > 0 {
					t.Error("the subscription to # must be denied, received", topics)
				}
			})

			t.Run("device/# subscription receives device messages", func(t *testing.T) {
				c, err := client.New(clientBroker, "user", "user", uuid.NewString(), "password", version, true, true)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Stop()
				received := &receivedTopics{}
				if err := c.Subscribe(deviceId+"/#", 2, received.add); err != nil {
					t.Fatal(err)
				}
				topic := deviceId + "/" + v + "/device-check"
				publish(t, topic)
				waitFor(t, 30*time.Second, 0, func() error {
					if !received.has(topic) {
						return fmt.Errorf("expected %v, got %v", topic, received.list())
					}
					return nil
				})
			})

			t.Run("local id subscription is rewritten and unsubscribed", func(t *testing.T) {
				c, err := client.New(clientBroker, "user", "user", uuid.NewString(), "password", version, true, true)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Stop()
				// the rewritten topic does not match the filter the client subscribed, so the messages are
				// recorded by RouteAll instead of the subscription callback
				received := &receivedTopics{}
				if err := c.RouteAll(received.add); err != nil {
					t.Fatal(err)
				}
				filter := deviceLocalId + "/" + v + "/#"
				if err := c.Subscribe(filter, 2, func(string, []byte) {}); err != nil {
					t.Fatal(err)
				}
				prefixed := deviceId + "/" + deviceLocalId + "/" + v + "/prefixed"
				unprefixed := deviceLocalId + "/" + v + "/unprefixed"
				publish(t, unprefixed)
				publish(t, prefixed)
				waitFor(t, 30*time.Second, 2*time.Second, func() error {
					if topics := received.list(); !slices.Equal(topics, []string{prefixed}) {
						return fmt.Errorf("expected only the rewritten topic %v, got %v", prefixed, topics)
					}
					return nil
				})

				if err := c.Unsubscribe(filter); err != nil {
					t.Fatal(err)
				}
				afterUnsubscribe := deviceId + "/" + deviceLocalId + "/" + v + "/after-unsubscribe"
				publish(t, afterUnsubscribe)
				time.Sleep(2 * time.Second)
				if received.has(afterUnsubscribe) {
					t.Error("the unsubscribe must remove the rewritten subscription, received", afterUnsubscribe)
				}
			})
		})
	}
}
