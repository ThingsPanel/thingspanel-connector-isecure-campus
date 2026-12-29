// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const hcpList = "/artemis/api/resource/v1/acsDoor/acsDoorList"
const hcpInfo = "/artemis/api/resource/v1/acsDoor/indexCode/acsDoorInfo"
const hcpControl = "/artemis/api/acs/v1/door/doControl"
const hcpEvents = "/artemis/api/acs/v1/door/events"

func (c *serviceClient) hcpDoors(ctx context.Context) ([]door, error) {
	out := []door{}
	seen := map[string]bool{}
	for page := 1; page <= 1000; page++ {
		var env struct {
			Data struct {
				Total *int `json:"total"`
				List  []struct {
					ID   string `json:"doorIndexCode"`
					Name string `json:"doorName"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := c.post(ctx, hcpList, map[string]any{"pageNo": page, "pageSize": 500}, &env); err != nil {
			return nil, err
		}
		if env.Data.Total == nil || env.Data.List == nil {
			return nil, errors.New("incomplete HCP directory")
		}
		before := len(out)
		for _, d := range env.Data.List {
			if d.ID == "" {
				return nil, errors.New("invalid door ID")
			}
			if !seen[d.ID] {
				seen[d.ID] = true
				out = append(out, door{IndexCode: d.ID, Name: d.Name, ResourceType: "door", DoorNo: json.RawMessage(`null`)})
			}
		}
		if len(out) == *env.Data.Total {
			return out, nil
		}
		if len(out) <= before || len(out) > *env.Data.Total {
			return nil, errors.New("inconsistent HCP directory")
		}
	}
	return nil, errors.New("HCP directory limit")
}
func (h *handler) hcpCommand(ctx context.Context, cfg map[string]any, method string, params map[string]any) (map[string]any, error) {
	if value(cfg, "api_profile") != "hikcentral-professional-v1" {
		return nil, errors.New("HikCentral Professional profile required")
	}
	c, err := newServiceClient(cfg)
	if err != nil {
		return nil, err
	}
	id := value(cfg, "remote_id")
	if id == "" {
		return nil, errors.New("bound door required")
	}
	if method == "query_events" {
		if cfg["enable_management"] != true {
			return nil, errors.New("management disabled")
		}
		return c.queryEvents(ctx, id, params)
	}
	if method != "open" && method != "close" && method != "read_door" {
		return nil, errors.New("unsupported method")
	}
	if len(params) != 0 {
		return nil, errors.New("parameters must be empty")
	}
	if method != "read_door" {
		if cfg["enable_control"] != true {
			return nil, errors.New("control disabled")
		}
		typ := 1
		if method == "open" {
			typ = 2
		}
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := c.post(ctx, hcpControl, map[string]any{"doorIndexCodes": []string{id}, "controlType": typ, "controlDirection": 0}, &env); err != nil {
			return nil, err
		}
		type result struct {
			ID   string `json:"doorIndexCode"`
			Code *int   `json:"controlResultCode"`
		}
		var results []result
		if json.Unmarshal(env.Data, &results) != nil {
			var nested [][]result
			if json.Unmarshal(env.Data, &nested) != nil {
				return nil, errors.New("invalid control response")
			}
			for _, r := range nested {
				results = append(results, r...)
			}
		}
		if len(results) != 1 || results[0].ID != id || results[0].Code == nil || *results[0].Code != 0 {
			return nil, errors.New("control rejected or unconfirmed")
		}
	} else if cfg["enable_management"] != true {
		return nil, errors.New("management disabled")
	}
	var env struct {
		Data struct {
			ID    string `json:"doorIndexCode"`
			State *int   `json:"doorState"`
		} `json:"data"`
	}
	if err := c.post(ctx, hcpInfo, map[string]any{"doorIndexCode": id}, &env); err != nil {
		return nil, errors.New("readback failed; request may have executed")
	}
	if env.Data.ID != id || env.Data.State == nil {
		return nil, errors.New("readback missing or mismatched")
	}
	return map[string]any{"door_state_raw": *env.Data.State, "control_request_accepted": boolInt(method != "read_door"), "physical_action_confirmed": 0}, nil
}
func (c *serviceClient) queryEvents(ctx context.Context, id string, p map[string]any) (map[string]any, error) {
	for k := range p {
		if k != "start_time" && k != "end_time" && k != "event_type" {
			return nil, errors.New("unsupported event parameter")
		}
	}
	start, e1 := time.Parse(time.RFC3339, value(p, "start_time"))
	end, e2 := time.Parse(time.RFC3339, value(p, "end_time"))
	typ, ok := p["event_type"].(float64)
	if e1 != nil || e2 != nil || !end.After(start) || end.Sub(start) > 31*24*time.Hour || !ok || typ < 1 || typ > 2147483647 || typ != float64(int64(typ)) {
		return nil, errors.New("valid time window <=31 days and integer event_type required")
	}
	seen := map[string]bool{}
	rawCount := 0
	for page := 1; page <= 100; page++ {
		var env struct {
			Data struct {
				Total *int `json:"total"`
				List  []struct {
					ID   string `json:"eventId"`
					Door string `json:"doorIndexCode"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := c.post(ctx, hcpEvents, map[string]any{"startTime": start.Format(time.RFC3339), "endTime": end.Format(time.RFC3339), "eventType": int(typ), "doorIndexCodes": []string{id}, "pageNo": page, "pageSize": 100}, &env); err != nil {
			return nil, err
		}
		if env.Data.Total == nil || env.Data.List == nil {
			return nil, errors.New("incomplete event page")
		}
		for _, e := range env.Data.List {
			if e.ID == "" || e.Door != id {
				return nil, errors.New("invalid or out-of-scope event")
			}
			seen[e.ID] = true
		}
		rawCount += len(env.Data.List)
		if rawCount == *env.Data.Total {
			return map[string]any{"access_record_count": len(seen), "event_query_ok": 1}, nil
		}
		if len(env.Data.List) == 0 || rawCount > *env.Data.Total {
			return nil, fmt.Errorf("inconsistent event page")
		}
	}
	return nil, errors.New("event page limit exceeded")
}
