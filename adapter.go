package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

type serviceClient struct {
	base  *url.URL
	token string
	http  *http.Client
}

var uuid = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func formSchema() map[string]any {
	return map[string]any{"type": "object", "title": "UniFi Network local integration", "properties": map[string]any{"base_url": map[string]any{"type": "string", "title": "UniFi console HTTPS origin"}, "api_key": map[string]any{"type": "string", "title": "Authorized integration API key", "inputType": "password"}}, "required": []string{"base_url", "api_key"}}
}
func newServiceClient(cfg map[string]any) (*serviceClient, error) {
	u, e := endpoint(value(cfg, "base_url"))
	if e != nil {
		return nil, e
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("origin only")
	}
	if u.Scheme != "https" {
		return nil, errors.New("HTTPS required")
	}
	h, e := safeClient()
	if e != nil {
		return nil, e
	}
	t := value(cfg, "api_key")
	if t == "" {
		return nil, errors.New("API key required")
	}
	return &serviceClient{u, t, h}, nil
}

type record struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	Model     string `json:"model"`
	Firmware  string `json:"firmwareVersion"`
	Updatable *bool  `json:"firmwareUpdatable"`
}
type page struct {
	Offset int      `json:"offset"`
	Count  int      `json:"count"`
	Total  int      `json:"totalCount"`
	Data   []record `json:"data"`
}

func (c *serviceClient) pages(ctx context.Context, path string) ([]record, error) {
	var out []record
	seen := map[string]bool{}
	for offset := 0; offset < 1000; {
		u := *c.base
		u.Path = "/proxy/network/integration/v1" + path
		u.RawQuery = fmt.Sprintf("offset=%d&limit=100", offset)
		var p page
		if e := getJSON(ctx, c.http, u.String(), map[string]string{"X-API-Key": c.token}, &p); e != nil {
			return nil, e
		}
		if p.Offset != offset || p.Count != len(p.Data) || p.Total < offset+p.Count || p.Count > 100 {
			return nil, errors.New("invalid pagination")
		}
		for _, r := range p.Data {
			if !uuid.MatchString(r.ID) || seen[r.ID] {
				return nil, errors.New("invalid or duplicate id")
			}
			seen[r.ID] = true
			out = append(out, r)
		}
		offset += p.Count
		if offset >= p.Total {
			return out, nil
		}
		if p.Count == 0 {
			return nil, errors.New("empty page")
		}
	}
	return nil, errors.New("page limit exceeded")
}
func (c *serviceClient) devices(ctx context.Context) ([]remoteDevice, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	sites, e := c.pages(ctx, "/sites")
	if e != nil {
		return nil, e
	}
	if len(sites) > 32 {
		return nil, errors.New("site limit exceeded")
	}
	out := []remoteDevice{}
	for _, s := range sites {
		rows, e := c.pages(ctx, "/sites/"+s.ID+"/devices")
		if e != nil {
			return nil, e
		}
		for _, r := range rows {
			if r.State == "" {
				continue
			}
			v := map[string]any{"state": r.State, "model": r.Model, "firmware_version": r.Firmware}
			if r.Updatable != nil {
				v["firmware_updatable"] = *r.Updatable
			}
			out = append(out, remoteDevice{ID: stable(c.base.String() + "|" + s.ID + "|" + r.ID), Name: s.Name + " / " + r.Name, Type: "network_device", Value: v, UpdatedAt: time.Now().UTC()})
			if len(out) > 1000 {
				return nil, errors.New("device limit exceeded")
			}
		}
	}
	return out, nil
}
func telemetry(d *remoteDevice) map[string]any {
	v := clone(d.Value.(map[string]any))
	v["observed_at"] = d.UpdatedAt.Format(time.RFC3339Nano)
	return v
}

// No other vendor state proves the adopted device itself is online. Keep the
// exact upstream state in telemetry; ThingsPanel status has only 0 and 1.
func deviceStatus(d *remoteDevice) string {
	if d != nil {
		if values, ok := d.Value.(map[string]any); ok && values["state"] == "ONLINE" {
			return "1"
		}
	}
	return "0"
}

func loadRemoteDevices(ctx context.Context, cfg map[string]any) ([]remoteDevice, error) {
	client, err := newServiceClient(cfg)
	if err != nil {
		return nil, err
	}
	return client.devices(ctx)
}
