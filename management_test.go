package main

import (
	"context"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"testing"
)

func TestManagementRejectsDisabledStaleAndParameters(t *testing.T) {
	h := newHandler(sdk.ConnectorInfo{})
	cfg := map[string]any{"remote_id": "d", "device_number": "n"}
	h.bound["id"] = clone(cfg)
	if _, err := h.refreshCatalog(context.Background(), "id", cfg, []byte(`{"method":"refresh_catalog"}`)); err == nil {
		t.Fatal("disabled accepted")
	}
	cfg["enable_management"] = true
	h.bound["id"] = clone(cfg)
	for _, body := range []string{`{"method":"open"}`, `{"method":"refresh_catalog","params":{"base_url":"https://evil.invalid"}}`, `bad`} {
		if _, err := h.refreshCatalog(context.Background(), "id", cfg, []byte(body)); err == nil {
			t.Fatal("invalid accepted")
		}
	}
	h.tokens["id"] = "new-token"
	if _, err := h.refreshCatalog(context.Background(), "id", cfg, []byte(`{"method":"refresh_catalog"}`), "old-token"); err == nil {
		t.Fatal("revoked MQTT credential accepted")
	}

	h.bound["id"]["remote_id"] = "other"
	if _, err := h.refreshCatalog(context.Background(), "id", cfg, []byte(`{"method":"refresh_catalog"}`)); err == nil {
		t.Fatal("stale accepted")
	}
}
