// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/json"
	"errors"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"strings"
	"time"
)

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (h *handler) subscribeManagement(c mqtt.Client, id string, cfg map[string]any) {
	sessionToken := h.tokens[id] // Called while binding lock is held.
	number := value(cfg, "device_number")
	if number == "" || strings.ContainsAny(number, "/+#") {
		return
	}
	prefix := "plugin/isecure-campus/devices/command/" + number + "/"
	c.Subscribe(prefix+"+", 1, func(client mqtt.Client, m mqtt.Message) {
		messageID := strings.TrimPrefix(m.Topic(), prefix)
		if messageID == "" || len(messageID) > 128 || strings.ContainsAny(messageID, "/+#") {
			return
		}
		body := append([]byte(nil), m.Payload()...)
		retained := m.Retained()
		go func() {
			h.commandMu.Lock()
			defer h.commandMu.Unlock()
			key := id + "/" + messageID
			var data map[string]any
			err := errors.New("retained, duplicate, or oversized command")
			if !retained && len(body) <= 4096 && !h.seenCommands[key] && len(h.seenCommands) < 10000 {
				h.seenCommands[key] = true
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				data, err = h.refreshCatalog(ctx, id, cfg, body, sessionToken)
				cancel()
			}
			result := 0
			message := "upstream request and readback completed; physical action is not confirmed"
			if err != nil {
				result = 1
				message = err.Error()
			}
			// Hold the binding lock across response publication so removal cannot publish stale data.
			h.mu.RLock()
			defer h.mu.RUnlock()
			if !sameConfig(h.bound[id], cfg) || h.tokens[id] != sessionToken {
				return
			}
			if data != nil {
				t := client.Publish("devices/telemetry", 1, false, marshal(data))
				t.WaitTimeout(3 * time.Second)
				if t.Error() != nil || !t.WaitTimeout(time.Millisecond) {
					result = 1
					message = "telemetry delivery unconfirmed"
				}
			}
			client.Publish("devices/command/response/"+messageID, 1, false, marshal(map[string]any{"device_id": id, "result": result, "message": message}))
		}()
	})
}

func (h *handler) refreshCatalog(ctx context.Context, id string, cfg map[string]any, body []byte, sessionToken ...string) (map[string]any, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if !sameConfig(h.bound[id], cfg) || (len(sessionToken) > 0 && h.tokens[id] != sessionToken[0]) {
		return nil, errors.New("management disabled or stale binding")
	}
	var req struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if json.Unmarshal(body, &req) != nil {
		return nil, errors.New("invalid command")
	}
	if req.Method != "refresh_catalog" {
		return h.hcpCommand(ctx, cfg, req.Method, req.Params)
	}
	if cfg["enable_management"] != true {
		return nil, errors.New("management disabled")
	}
	if len(req.Params) != 0 {
		return nil, errors.New("only refresh_catalog with empty params is supported")
	}
	c, err := newServiceClient(cfg)
	if err != nil {
		return nil, err
	}
	doors, err := c.doors(ctx)
	if err != nil {
		return map[string]any{"catalog_query_ok": 0}, err
	}
	next := map[string]bool{}
	for _, d := range doors {
		next[d.IndexCode] = true
	}
	cacheKey := id + "/" + marshal(cfg)
	old, had := h.catalogs[cacheKey]
	added, removed := 0, 0
	if had {
		for k := range next {
			if !old[k] {
				added++
			}
		}
		for k := range old {
			if !next[k] {
				removed++
			}
		}
	}
	h.catalogs[cacheKey] = next
	return map[string]any{"door_catalog_present": boolInt(next[value(cfg, "remote_id")]), "catalog_query_ok": 1, "catalog_count": len(next), "catalog_baseline_known": boolInt(had), "catalog_added": added, "catalog_removed": removed, "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}, nil
}
