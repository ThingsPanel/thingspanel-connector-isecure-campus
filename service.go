package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

const doorListPath = "/artemis/api/irds/v2/deviceResource/resources"

type door struct {
	IndexCode    string          `json:"indexCode"`
	Name         string          `json:"name"`
	ResourceType string          `json:"resourceType"`
	DoorNo       json.RawMessage `json:"doorNo"`
}
type serviceClient struct {
	base, key, secret string
	profile, userID   string
	http              *http.Client
}

func newServiceClient(cfg map[string]any) (*serviceClient, error) {
	u, err := url.Parse(value(cfg, "base_url"))
	if err != nil || u.Host == "" || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("base_url must be an HTTPS origin without credentials, path or query")
	}
	key, secret := value(cfg, "app_key"), value(cfg, "app_secret")
	if key == "" || secret == "" || strings.ContainsAny(key+secret, "\r\n") {
		return nil, errors.New("app_key and app_secret are required")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if ca := strings.TrimSpace(os.Getenv("ISCE_CA_FILE")); ca != "" {
		pem, e := os.ReadFile(ca)
		if e != nil {
			return nil, errors.New("cannot read ISCE_CA_FILE")
		}
		pool, e := x509.SystemCertPool()
		if e != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("ISCE_CA_FILE has no CA certificates")
		}
		tr.TLSClientConfig.RootCAs = pool
	}
	profile := value(cfg, "api_profile")
	if profile == "hikcentral-professional-v1" && (len(value(cfg, "user_id")) == 0 || len(value(cfg, "user_id")) > 32 || strings.ContainsAny(value(cfg, "user_id"), "\r\n/\\:*?\"<>|'")) {
		return nil, errors.New("valid HikCentral user_id required")
	}
	if profile != "" && profile != "isecure" && profile != "hikcentral-professional-v1" {
		return nil, errors.New("unsupported api_profile")
	}
	return &serviceClient{profile: profile, userID: value(cfg, "user_id"), base: strings.TrimRight(u.String(), "/"), key: key, secret: secret, http: &http.Client{Transport: tr, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func signRequest(method, path string, h http.Header, names []string, secret string) string {
	var b strings.Builder
	b.WriteString(strings.ToUpper(method) + "\n")
	for _, n := range []string{"Accept", "Content-MD5", "Content-Type", "Date"} {
		if v, ok := h[http.CanonicalHeaderKey(n)]; ok {
			b.WriteString(strings.Join(v, ",") + "\n")
		}
	}
	keys := append([]string(nil), names...)
	sort.Strings(keys)
	for _, n := range keys {
		b.WriteString(n + ":" + strings.TrimSpace(h.Get(n)) + "\n")
	}
	b.WriteString(path)
	m := hmac.New(sha256.New, []byte(secret))
	_, _ = m.Write([]byte(b.String()))
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func (c *serviceClient) post(ctx context.Context, path string, in, out any) error {
	if path != doorListPath && !(c.profile == "hikcentral-professional-v1" && (path == hcpList || path == hcpInfo || path == hcpControl || path == hcpEvents)) {
		return errors.New("unsupported iSecure endpoint")
	}
	body, err := json.Marshal(in)
	if err != nil {
		return errors.New("invalid request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("cannot create request")
	}
	if c.profile == "hikcentral-professional-v1" {
		req.Header.Set("userId", c.userID)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	md := md5.Sum(body)
	req.Header.Set("Content-MD5", base64.StdEncoding.EncodeToString(md[:]))
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return errors.New("cannot create request nonce")
	}
	req.Header.Set("X-Ca-Key", c.key)
	req.Header.Set("X-Ca-Timestamp", fmt.Sprint(time.Now().UnixMilli()))
	req.Header.Set("X-Ca-Nonce", hex.EncodeToString(nonce))
	names := []string{"x-ca-key", "x-ca-nonce", "x-ca-timestamp"}
	req.Header.Set("X-Ca-Signature-Headers", strings.Join(names, ","))
	req.Header.Set("X-Ca-Signature", signRequest(req.Method, path, req.Header, names, c.secret))
	resp, err := c.http.Do(req)
	if err != nil {
		return errors.New("iSecure transport failure")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("iSecure request failed (HTTP %d)", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 {
		return errors.New("iSecure response unreadable or too large")
	}
	var env struct {
		Code json.RawMessage `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return errors.New("invalid iSecure response")
	}
	if strings.Trim(string(env.Code), "\"") != "0" {
		return errors.New("iSecure returned non-success code")
	}
	if out != nil {
		if e := json.Unmarshal(raw, out); e != nil {
			return errors.New("invalid iSecure data shape")
		}
	}
	return nil
}
func (c *serviceClient) doors(ctx context.Context) ([]door, error) {
	if c.profile == "hikcentral-professional-v1" {
		return c.hcpDoors(ctx)
	}
	out := []door{}
	seen := map[string]bool{}
	for page := 1; page <= 1000; page++ {
		var env struct {
			Code json.RawMessage `json:"code"`
			Data struct {
				Total *int   `json:"total"`
				List  []door `json:"list"`
			} `json:"data"`
		}
		if err := c.post(ctx, doorListPath, map[string]any{"pageNo": page, "pageSize": 1000, "resourceType": "door"}, &env); err != nil {
			return nil, err
		}
		if env.Data.Total == nil || *env.Data.Total < 0 || env.Data.List == nil {
			return nil, errors.New("incomplete catalog snapshot")
		}
		before := len(out)
		for _, d := range env.Data.List {
			if d.IndexCode == "" || d.ResourceType != "door" {
				continue
			}
			if !seen[d.IndexCode] {
				seen[d.IndexCode] = true
				out = append(out, d)
			}
		}
		if len(out) == *env.Data.Total {
			return out, nil
		}
		if len(out) > *env.Data.Total || len(out) == before {
			return nil, errors.New("inconsistent catalog snapshot")
		}

	}
	return nil, errors.New("door catalog exceeded page safety limit")
}

type handler struct {
	info         sdk.ConnectorInfo
	mu           sync.RWMutex
	bound        map[string]map[string]any
	tokens       map[string]string
	clients      map[string]mqtt.Client
	reconcile    chan struct{}
	commandMu    sync.Mutex
	seenCommands map[string]bool
	catalogs     map[string]map[string]bool
}

func newHandler(info sdk.ConnectorInfo) *handler {
	return &handler{info: info, bound: map[string]map[string]any{}, tokens: map[string]string{}, clients: map[string]mqtt.Client{}, reconcile: make(chan struct{}, 1), seenCommands: map[string]bool{}, catalogs: map[string]map[string]bool{}}
}
func (h *handler) FormConfig(context.Context) (sdk.FormConfig, error) {
	return sdk.FormConfig{Schema: map[string]any{"type": "object", "title": "海康 iSecure Center 门禁目录", "properties": map[string]any{"base_url": map[string]any{"type": "string", "title": "iSecure HTTPS 地址"}, "app_key": map[string]any{"type": "string", "title": "AppKey"}, "api_profile": map[string]any{"type": "string", "enum": []string{"isecure", "hikcentral-professional-v1"}, "default": "isecure"}, "user_id": map[string]any{"type": "string"}, "enable_control": map[string]any{"type": "boolean", "default": false}, "enable_management": map[string]any{"type": "boolean", "title": "允许目录管理命令", "default": false}, "app_secret": map[string]any{"type": "string", "title": "AppSecret", "inputType": "password"}}, "required": []string{"base_url", "app_key", "app_secret"}, "x-order": []string{"base_url", "app_key", "app_secret"}}}, nil
}
func (h *handler) FormConfigFor(ctx context.Context, r sdk.FormConfigRequest) (sdk.FormConfig, error) {
	if r.FormType == "CFG" {
		return sdk.FormConfig{Schema: map[string]any{"type": "object", "title": "门禁点配置", "properties": map[string]any{}}}, nil
	}
	return h.FormConfig(ctx)
}
func (h *handler) RawFormDataFor(_ context.Context, r sdk.FormConfigRequest) (any, bool, error) {
	if r.FormType == "VCRT" {
		return map[string]any{}, true, nil
	}
	return nil, false, nil
}
func (h *handler) ListDevices(ctx context.Context, r sdk.DeviceListRequest) (sdk.DeviceListResponse, error) {
	var cfg map[string]any
	if json.Unmarshal([]byte(r.Voucher), &cfg) != nil {
		return sdk.DeviceListResponse{}, errors.New("invalid access-point voucher")
	}
	c, e := newServiceClient(cfg)
	if e != nil {
		return sdk.DeviceListResponse{}, e
	}
	doors, e := c.doors(ctx)
	if e != nil {
		return sdk.DeviceListResponse{}, e
	}
	list := make([]sdk.DiscoveredDevice, 0, len(doors))
	for _, d := range doors {
		list = append(list, sdk.DiscoveredDevice{DeviceName: d.Name, DeviceNumber: deviceNumber(d.IndexCode), Description: "iSecure Center 门禁点目录资源（只读）", ProtocolConfig: marshal(map[string]any{"remote_id": d.IndexCode}), AdditionalInfo: marshal(map[string]any{"resource_type": "door", "door_no": json.RawMessage(d.DoorNo)})})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].DeviceNumber < list[j].DeviceNumber })
	p, n := r.Page, r.PageSize
	if p < 1 {
		p = 1
	}
	if n < 1 {
		n = 100
	}
	start := (p - 1) * n
	if start > len(list) {
		start = len(list)
	}
	end := start + n
	if end > len(list) {
		end = len(list)
	}
	return sdk.DeviceListResponse{Total: len(list), List: list[start:end]}, nil
}
func (h *handler) OnDeviceAdd(_ context.Context, r sdk.DeviceAddRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.clients[r.DeviceID]; c != nil {
		c.Disconnect(0)
		delete(h.clients, r.DeviceID)
	}
	h.bound[r.DeviceID] = clone(r.DeviceConfig)
	h.tokens[r.DeviceID] = r.AccessToken
	return nil
}
func (h *handler) OnConfigUpdate(_ context.Context, r sdk.ConfigUpdateRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.clients[r.DeviceID]; c != nil {
		c.Disconnect(0)
		delete(h.clients, r.DeviceID)
	}
	h.bound[r.DeviceID] = clone(r.DeviceConfig)
	return nil
}
func (h *handler) OnDeviceDelete(_ context.Context, r sdk.DeviceDeleteRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.bound, r.DeviceID)
	delete(h.tokens, r.DeviceID)
	if c := h.clients[r.DeviceID]; c != nil {
		c.Disconnect(250)
	}
	delete(h.clients, r.DeviceID)
	return nil
}
func (h *handler) OnEvent(context.Context, sdk.EventNotification) error {
	select {
	case h.reconcile <- struct{}{}:
	default:
	}
	return nil
}
func value(m map[string]any, k string) string { v, _ := m[k].(string); return strings.TrimSpace(v) }
func marshal(v any) string                    { b, _ := json.Marshal(v); return string(b) }
func clone(m map[string]any) map[string]any {
	o := map[string]any{}
	for k, v := range m {
		o[k] = v
	}
	return o
}
func deviceNumber(s string) string {
	s = strings.ToLower(strings.NewReplacer("_", "-", " ", "-").Replace(s))
	if len(s) > 28 {
		s = s[:28]
	}
	return "isc-" + strings.Trim(s, "-")
}
func (h *handler) snapshot() (map[string]map[string]any, map[string]string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	a, b := map[string]map[string]any{}, map[string]string{}
	for id, c := range h.bound {
		a[id] = clone(c)
		b[id] = h.tokens[id]
	}
	return a, b
}
func (h *handler) runTelemetry(ctx context.Context) {
	interval := 30 * time.Second
	if raw := strings.TrimSpace(os.Getenv("SERVICE_TELEMETRY_INTERVAL")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= 5*time.Second {
			interval = d
		}
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			h.mu.Lock()
			for _, c := range h.clients {
				c.Disconnect(250)
			}
			h.mu.Unlock()
			return
		case <-t.C:
			h.publishTelemetry(ctx)
		}
	}
}
func (h *handler) publishTelemetry(ctx context.Context) {
	if h.info.MQTTBroker == "" {
		return
	}
	cfgs, tokens := h.snapshot()
	type group struct {
		cfg   map[string]any
		ids   []string
		index map[string]bool
	}
	groups := map[string]*group{}
	for id, cfg := range cfgs {
		key := value(cfg, "base_url") + "\x00" + value(cfg, "app_key") + "\x00" + value(cfg, "app_secret")
		g := groups[key]
		if g == nil {
			g = &group{cfg: cfg, index: map[string]bool{}}
			groups[key] = g
		}
		g.ids = append(g.ids, id)
	}
	for _, g := range groups {
		cl, err := newServiceClient(g.cfg)
		if err != nil {
			continue
		}
		ds, err := cl.doors(ctx)
		if err != nil {
			continue
		}
		for _, d := range ds {
			g.index[d.IndexCode] = true
		}
		for _, id := range g.ids {

			h.mu.Lock()
			token := tokens[id]
			m := h.clients[id]
			if m == nil || !m.IsConnected() {
				if m != nil {
					m.Disconnect(250)
				}
				opts := mqtt.NewClientOptions().AddBroker(h.info.MQTTBroker).SetClientID("isecure-campus-" + id).SetUsername(token).SetConnectTimeout(5 * time.Second).SetAutoReconnect(false)
				m = mqtt.NewClient(opts)
				t := m.Connect()
				if !t.WaitTimeout(6*time.Second) || t.Error() != nil {
					m = nil
				} else {
					h.clients[id] = m
					h.subscribeManagement(m, id, clone(cfgs[id]))
				}
			}
			h.mu.Unlock()
			if m != nil {
				h.mu.RLock()
				if !sameConfig(h.bound[id], cfgs[id]) || h.tokens[id] != tokens[id] {
					h.mu.RUnlock()
					continue
				}
				b, _ := json.Marshal(map[string]any{"door_catalog_present": boolInt(g.index[value(cfgs[id], "remote_id")]), "catalog_query_ok": 1, "observed_at": time.Now().UTC().Format(time.RFC3339Nano)})
				t := m.Publish("devices/telemetry", 0, false, b)
				t.WaitTimeout(5 * time.Second)
				h.mu.RUnlock()
			}
		}
	}
}
