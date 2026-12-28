package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestReadOnlyDiscovery(t *testing.T) {
	site := "00000000-0000-0000-0000-000000000001"
	device := "00000000-0000-0000-0000-000000000002"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("X-API-Key") != "fixture" {
			t.Error("wrong method or auth")
		}
		var a []record
		switch r.URL.Path {
		case "/proxy/network/integration/v1/sites":
			a = []record{{ID: site, Name: "site"}}
		case "/proxy/network/integration/v1/sites/" + site + "/devices":
			a = []record{{ID: device, Name: "edge", State: "ONLINE", Model: "test"}}
		default:
			t.Error("unexpected path")
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"offset": 0, "count": len(a), "totalCount": len(a), "data": a})
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	c := serviceClient{u, "fixture", s.Client()}
	d, e := c.devices(context.Background())
	if e != nil || len(d) != 1 || telemetry(&d[0])["state"] != "ONLINE" {
		t.Fatalf("d=%v e=%v", d, e)
	}
}
func TestRejectHTTP(t *testing.T) {
	if _, e := newServiceClient(map[string]any{"base_url": "http://localhost", "api_key": "x"}); e == nil {
		t.Fatal("insecure transport accepted")
	}
}
