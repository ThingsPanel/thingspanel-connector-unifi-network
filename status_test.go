package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type statusMQTT struct {
	mqtt.Client
	statuses []string
	states   []string
	qos      []byte
}
type statusToken struct{ mqtt.Token }

func (statusToken) WaitTimeout(time.Duration) bool { return true }
func (statusToken) Error() error                   { return nil }
func (m *statusMQTT) IsConnected() bool            { return true }
func (m *statusMQTT) Disconnect(uint)              {}
func (m *statusMQTT) Publish(topic string, qos byte, retain bool, payload interface{}) mqtt.Token {
	b := payload.([]byte)
	if topic == "devices/telemetry" {
		var v map[string]any
		if err := json.Unmarshal(b, &v); err != nil {
			panic(err)
		}
		m.states = append(m.states, v["state"].(string))
	} else {
		m.statuses = append(m.statuses, string(b))
		m.qos = append(m.qos, qos)
	}
	return statusToken{}
}

func TestUniFiStateMapping(t *testing.T) {
	// Ubiquiti's adopted-device detail response documents these states.
	for _, state := range []string{"ONLINE", "OFFLINE", "PENDING_ADOPTION", "UPDATING", "GETTING_READY", "ADOPTING", "DELETING", "CONNECTION_INTERRUPTED", "ISOLATED", "U5G_INCORRECT_TOPOLOGY", "FUTURE_STATE", "", "online", " ONLINE "} {
		want := "0"
		if state == "ONLINE" {
			want = "1"
		}
		if got := deviceStatus(&remoteDevice{Value: map[string]any{"state": state}}); got != want {
			t.Fatalf("%q: %q, want %q", state, got, want)
		}
	}
	if deviceStatus(nil) != "0" {
		t.Fatal("nil is not online")
	}
}

func TestTwoBoundDevicesStatusesFollowLiveInventory(t *testing.T) {
	const site = "00000000-0000-0000-0000-000000000001"
	const a = "00000000-0000-0000-0000-000000000002"
	const b = "00000000-0000-0000-0000-000000000003"
	states := []string{"ONLINE", "OFFLINE"}
	count := 0
	var mu sync.Mutex
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("X-API-Key") != "fixture" {
			t.Error("bad method/auth")
		}
		mu.Lock()
		defer mu.Unlock()
		var rows []record
		switch r.URL.Path {
		case "/proxy/network/integration/v1/sites":
			rows = []record{{ID: site, Name: "site"}}
		case "/proxy/network/integration/v1/sites/" + site + "/devices":
			count++
			rows = []record{{ID: a, Name: "A", State: states[0]}, {ID: b, Name: "B", State: states[1]}}
		default:
			t.Error("bad path")
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(page{Offset: 0, Count: len(rows), Total: len(rows), Data: rows})
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	h := newHandler(sdk.ConnectorInfo{MQTTBroker: "fixture"})
	// Actual TLS HTTP inventory and actual publisher path; MQTT sink
	// captures payloads. This does not emulate the platform's badge projection.
	h.loadDevices = func(ctx context.Context, cfg map[string]any) ([]remoteDevice, error) {
		c := serviceClient{u, "fixture", s.Client()}
		return c.devices(ctx)
	}
	clients := []*statusMQTT{{}, {}}
	for i, id := range []string{a, b} {
		name := []string{"tp-a", "tp-b"}[i]
		cfg := map[string]any{"remote_id": stable(u.String() + "|" + site + "|" + id)}
		if err := h.OnDeviceAdd(context.Background(), sdk.DeviceAddRequest{DeviceID: name, AccessToken: "fixture-" + name, DeviceConfig: cfg}); err != nil {
			t.Fatal(err)
		}
		h.clients[name] = clients[i]
	}
	for _, next := range [][]string{{"ONLINE", "OFFLINE"}, {"OFFLINE", "ONLINE"}, {"UPDATING", "FUTURE_STATE"}} {
		mu.Lock()
		states = next
		mu.Unlock()
		h.publishTelemetry(context.Background())
		for i, m := range clients {
			n := len(m.statuses)
			want := "0"
			if next[i] == "ONLINE" {
				want = "1"
			}
			if n == 0 || m.statuses[n-1] != want || m.states[n-1] != next[i] || m.qos[n-1] != 1 {
				t.Fatalf("device %d: %+v, want state %s status %s qos1", i, m, next[i], want)
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if count != 6 {
		t.Fatalf("expected current per-binding requests, got %d", count)
	}
}
