/*
 * Copyright 2020 InfAI (CC SES)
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
	"net/http"
	"runtime/debug"
	"slices"

	"github.com/SENERGY-Platform/mqtt-platform-connector/lib/configuration"
	"github.com/SENERGY-Platform/mqtt-platform-connector/lib/connectionlog"
	"github.com/SENERGY-Platform/mqtt-platform-connector/lib/topic"
	platform_connector_lib "github.com/SENERGY-Platform/platform-connector-lib"
	"github.com/SENERGY-Platform/platform-connector-lib/model"
)

// unsubscribe godoc
// @Summary      unsubscribe webhook
// @Description  logs device as disconnected and answers the topics as the subscribe webhook rewrote them into the namespace of their device, so that the unsubscribe hits the subscription; for the hook on_unsubscribe_m5 (header vernemq-hook) the topics are answered under modifiers (UnsubResponseM5); all responses are with code=200, differences in swagger doc are because of technical incompatibilities of the documentation format
// @Accept       json
// @Produce      json
// @Param message body UnsubscribeWebhookMsg true "topic infos"
// @Success      200 {object} UnsubResponse
// @Success      201 {object} UnsubResponseM5
// @Failure      400 {object} ErrorResponse
// @Router       /unsubscribe [POST]
func unsubscribe(writer http.ResponseWriter, request *http.Request, config configuration.Config, connector *platform_connector_lib.Connector, topicParser *topic.Topic, connectionLog connectionlog.ConnectionLog) {
	defer func() {
		if p := recover(); p != nil {
			if config.Debug {
				debug.PrintStack()
			}
			sendError(writer, fmt.Sprint(p), config.Debug)
			return
		}
	}()
	msg := UnsubscribeWebhookMsg{}
	err := json.NewDecoder(request.Body).Decode(&msg)
	if err != nil {
		sendError(writer, err.Error(), config.Debug)
		return
	}
	config.GetLogger().Debug("unsubscribe", "msg", fmt.Sprintf("%#v", msg))
	topics := msg.Topics
	if msg.Username != config.AuthClientId {
		topics = unsubscribeTopics(config, connector, topicParser, connectionLog, msg)
	}
	var result any = UnsubResponse{Result: "ok", Topics: topics}
	if isM5Hook(request) {
		result = UnsubResponseM5{Result: "ok", Modifiers: UnsubModifiersM5{Topics: topics}}
	}
	err = json.NewEncoder(writer).Encode(result)
	if err != nil {
		config.GetLogger().Error("unable to encode unsubscribe webhook result", "error", err)
	}
}

// unsubscribeTopics returns the topics as the subscribe webhook rewrote them. A topic without device stays
// unchanged: its subscription was rejected, there is nothing to rewrite.
func unsubscribeTopics(config configuration.Config, connector *platform_connector_lib.Connector, topicParser *topic.Topic, connectionLog connectionlog.ConnectionLog, msg UnsubscribeWebhookMsg) []string {
	result := slices.Clone(msg.Topics)
	token, err := connector.Security().GetCachedUserToken(msg.Username, model.RemoteInfo{})
	if err != nil {
		config.GetLogger().Error("unable to get user token", "error", err, "username", msg.Username)
		return result
	}
	for i, t := range msg.Topics {
		device, _, err := topicParser.Parse(token, t)
		if errors.Is(err, topic.ErrNoServiceMatchFound) {
			// as in subscribe, only the device counts
			err = nil
		}
		if err != nil {
			if !errors.Is(err, topic.ErrNoDeviceMatchFound) && !errors.Is(err, topic.ErrNoDeviceIdCandidateFound) && !errors.Is(err, topic.ErrMultipleMatchingDevicesFound) {
				config.GetLogger().Error("unable to parse topic", "error", err, "topic", t)
			}
			continue
		}
		connectionLog.Unsubscribe(msg.ClientId, t, device.Id)
		result[i] = withPrefix(device.Id, t)
	}
	return result
}
