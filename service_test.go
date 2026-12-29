package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestDoorCatalogPaginationAndDedup(t *testing.T) {
	pages := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages++
		if r.Method != http.MethodPost || r.URL.Path != doorListPath {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Ca-Key") != "fixture-key" || r.Header.Get("X-Ca-Signature") == "" {
			t.Error("expected signed Artemis request")
		}
		var in struct {
			PageNo       int    `json:"pageNo"`
			PageSize     int    `json:"pageSize"`
			ResourceType string `json:"resourceType"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Fatal(err)
		}
		if in.PageSize != 1000 || in.ResourceType != "door" {
			t.Errorf("unexpected request body: %+v", in)
		}
		list := []door{{IndexCode: "door-a", Name: "入口门", ResourceType: "door"}}
		if in.PageNo == 2 {
			list = []door{{IndexCode: "door-a", Name: "入口门", ResourceType: "door"}, {IndexCode: "door-b", Name: "办公区门", ResourceType: "door"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "0", "data": map[string]any{"total": 2, "list": list}})
	}))
	defer srv.Close()
	c := &serviceClient{base: srv.URL, key: "fixture-key", secret: "fixture-secret", http: srv.Client()}
	doors, err := c.doors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if pages != 2 || len(doors) != 2 || doors[1].IndexCode != "door-b" {
		t.Fatalf("pages=%d doors=%+v", pages, doors)
	}
}

func TestRejectNonSuccessEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":"7","msg":"secret-bearing vendor text"}`))
	}))
	defer srv.Close()
	c := &serviceClient{base: srv.URL, key: "k", secret: "s", http: srv.Client()}
	err := c.post(context.Background(), doorListPath, map[string]any{"pageNo": 1, "pageSize": 1000, "resourceType": "door"}, nil)
	if err == nil || err.Error() == "" {
		t.Fatal("expected safe non-success error")
	}
	if got := err.Error(); got == "secret-bearing vendor text" {
		t.Fatal("vendor message leaked")
	}
}

func TestBoundDoorConfigUpdateAndRemoval(t *testing.T) {
	h := newHandler(sdk.ConnectorInfo{})
	if err := h.OnDeviceAdd(context.Background(), sdk.DeviceAddRequest{DeviceID: "tp-1", DeviceConfig: map[string]any{"remote_id": "door-a"}, AccessToken: "mqtt-token"}); err != nil {
		t.Fatal(err)
	}
	if err := h.OnConfigUpdate(context.Background(), sdk.ConfigUpdateRequest{DeviceID: "tp-1", DeviceConfig: map[string]any{"remote_id": "door-b"}}); err != nil {
		t.Fatal(err)
	}
	cfgs, tokens := h.snapshot()
	if value(cfgs["tp-1"], "remote_id") != "door-b" || tokens["tp-1"] != "mqtt-token" {
		t.Fatalf("binding state not updated: %#v %#v", cfgs, tokens)
	}
	if err := h.OnDeviceDelete(context.Background(), sdk.DeviceDeleteRequest{DeviceID: "tp-1"}); err != nil {
		t.Fatal(err)
	}
	cfgs, tokens = h.snapshot()
	if len(cfgs) != 0 || len(tokens) != 0 {
		t.Fatalf("binding not removed: %#v %#v", cfgs, tokens)
	}
}

func TestIncompleteCatalogIsNotRemoval(t *testing.T) {
	for _, body := range []string{`{"code":"0"}`, `{"code":"0","data":{"total":2,"list":[]}}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		c := &serviceClient{base: srv.URL, key: "k", secret: "s", http: srv.Client()}
		if _, err := c.doors(context.Background()); err == nil {
			t.Fatal("incomplete snapshot accepted as removal")
		}
		srv.Close()
	}
}
