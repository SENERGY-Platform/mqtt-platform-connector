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
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Registered on the default registry, which platform-connector-lib/statistics
// serves on :2112/metrics.
//
// username is the name the client sent, unchecked, and empty for an anonymous
// login, which is what internet scanners do. A scanner trying a list of names
// creates a series per name; that was accepted for SNRGY-4725. The peer address
// is not a label, since every scanner IP would add a series as well, and stays
// in the INFO log line instead.
var loginsRejected = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "connector_login_rejected_total",
	Help: "Logins the auth endpoint rejected as bad credentials, by auth method and the username the client sent (empty for anonymous logins).",
}, []string{"auth_method", "username"})

func countRejectedLogin(authMethod string, username string) {
	loginsRejected.WithLabelValues(authMethod, username).Inc()
}
