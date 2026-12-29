package main

import (
	"context"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"testing"
)

func TestHCPCommandGates(t *testing.T) {
	h := newHandler(sdk.ConnectorInfo{})
	cfg := map[string]any{"api_profile": "isecure"}
	if _, e := h.hcpCommand(context.Background(), cfg, "open", nil); e == nil {
		t.Fatal("isecure control accepted")
	}
	cfg = map[string]any{"api_profile": "hikcentral-professional-v1", "base_url": "https://example.invalid", "app_key": "fixture", "app_secret": "fixture", "user_id": "fixture", "remote_id": "door1"}
	for _, method := range []string{"open", "close", "read_door", "query_events"} {
		if _, e := h.hcpCommand(context.Background(), cfg, method, nil); e == nil {
			t.Fatal("default disabled accepted")
		}
	}
	cfg["enable_control"] = true
	if _, e := h.hcpCommand(context.Background(), cfg, "open", map[string]any{"doorIndexCode": "other"}); e == nil {
		t.Fatal("arbitrary target accepted")
	}
	c, _ := newServiceClient(cfg)
	if _, e := c.queryEvents(context.Background(), "door1", map[string]any{"start_time": "invalid", "end_time": "invalid", "event_type": 1.0}); e == nil {
		t.Fatal("invalid time accepted")
	}
}
