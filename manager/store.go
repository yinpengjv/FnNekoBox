package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	clashAPIAddr   = "127.0.0.1:19090"
	clashAPISecret = "fnnekobox-local"
	groupTag       = "proxy"
	autoTag        = "auto"
	// disclaimerVersion is stored after the user accepts the disclaimer; bump
	// it whenever the disclaimer text changes so users must accept again.
	disclaimerVersion = "1.1.0"
)

type Settings struct {
	MixedPort  int    `json:"mixedPort"`
	AllowLan   bool   `json:"allowLan"`
	TunEnabled bool   `json:"tunEnabled"`
	Mode       string `json:"mode"` // rule | global
	TestURL    string `json:"testUrl"`
	AutoStart  bool   `json:"autoStart"`
	// DisclaimerVersion records which disclaimer revision the user accepted.
	DisclaimerVersion string `json:"disclaimerVersion,omitempty"`
}

type Node struct {
	Name     string         `json:"name"`
	Type     string         `json:"type"`
	Server   string         `json:"server"`
	Port     int            `json:"port"`
	Outbound map[string]any `json:"outbound"`
}

type Subscription struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	UpdatedAt int64  `json:"updatedAt"`
	Upload    int64  `json:"upload"`
	Download  int64  `json:"download"`
	Total     int64  `json:"total"`
	Expire    int64  `json:"expire"`
	LastError string `json:"lastError,omitempty"`
	Nodes     []Node `json:"nodes"`
}

type Store struct {
	mu      sync.RWMutex
	dir     string
	appDir  string
	coreVer string
	Settings
	Subscriptions []Subscription
}

func defaultSettings() Settings {
	return Settings{
		MixedPort:  7890,
		AllowLan:   true,
		TunEnabled: false,
		Mode:       "rule",
		TestURL:    "http://www.gstatic.com/generate_204",
		AutoStart:  true,
	}
}

func NewStore(dir, appDir, coreVer string) (*Store, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, appDir: appDir, coreVer: coreVer, Settings: defaultSettings()}
	s.load()
	return s, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

func (s *Store) load() {
	if b, err := os.ReadFile(s.path("settings.json")); err == nil {
		var st Settings
		if json.Unmarshal(b, &st) == nil {
			if st.MixedPort <= 0 || st.MixedPort > 65535 {
				st.MixedPort = 7890
			}
			if st.Mode != "rule" && st.Mode != "global" {
				st.Mode = "rule"
			}
			if strings.TrimSpace(st.TestURL) == "" {
				st.TestURL = defaultSettings().TestURL
			}
			s.Settings = st
		}
	}
	if b, err := os.ReadFile(s.path("subscriptions.json")); err == nil {
		var subs []Subscription
		if json.Unmarshal(b, &subs) == nil {
			s.Subscriptions = subs
		}
	}
}

func (s *Store) saveSettingsLocked() error {
	b, _ := json.MarshalIndent(s.Settings, "", "  ")
	return os.WriteFile(s.path("settings.json"), b, 0644)
}

func (s *Store) saveSubsLocked() error {
	if s.Subscriptions == nil {
		s.Subscriptions = []Subscription{}
	}
	b, _ := json.MarshalIndent(s.Subscriptions, "", "  ")
	return os.WriteFile(s.path("subscriptions.json"), b, 0644)
}

func randID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Settings
}

func (s *Store) UpdateSettings(ns Settings) error {
	if ns.MixedPort <= 0 || ns.MixedPort > 65535 {
		return fmt.Errorf("端口需在 1-65535 之间")
	}
	if ns.Mode != "rule" && ns.Mode != "global" {
		ns.Mode = "rule"
	}
	if strings.TrimSpace(ns.TestURL) == "" {
		ns.TestURL = defaultSettings().TestURL
	}
	if !strings.HasPrefix(ns.TestURL, "http://") && !strings.HasPrefix(ns.TestURL, "https://") {
		ns.TestURL = "http://" + ns.TestURL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ns.DisclaimerVersion = s.Settings.DisclaimerVersion // preserved; changed only via AcceptDisclaimer
	s.Settings = ns
	return s.saveSettingsLocked()
}

func (s *Store) DisclaimerAccepted() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Settings.DisclaimerVersion == disclaimerVersion
}

func (s *Store) AcceptDisclaimer() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Settings.DisclaimerVersion = disclaimerVersion
	return s.saveSettingsLocked()
}

func (s *Store) ListSubscriptions() []Subscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Subscription, 0, len(s.Subscriptions))
	for _, sub := range s.Subscriptions {
		cp := sub
		if cp.Nodes == nil {
			cp.Nodes = []Node{}
		}
		out = append(out, cp)
	}
	return out
}

// usedNames returns names used by subscriptions other than excludeID.
func (s *Store) usedNamesLocked(excludeID string) map[string]bool {
	used := map[string]bool{}
	for _, sub := range s.Subscriptions {
		if sub.ID == excludeID {
			continue
		}
		for _, n := range sub.Nodes {
			used[n.Name] = true
		}
	}
	return used
}

func (s *Store) usedNamesFor(excludeID string) map[string]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.usedNamesLocked(excludeID)
}

func uniqueName(base string, used map[string]bool) string {
	if base == "" {
		base = "node"
	}
	if !used[base] {
		used[base] = true
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s (%d)", base, i)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

func outboundsToNodes(obs []map[string]any, used map[string]bool) []Node {
	nodes := make([]Node, 0, len(obs))
	for _, ob := range obs {
		name := strings.TrimSpace(fmt.Sprint(ob["tag"]))
		name = uniqueName(name, used)
		ob["tag"] = name
		node := Node{
			Name:     name,
			Type:     fmt.Sprint(ob["type"]),
			Server:   fmt.Sprint(ob["server"]),
			Port:     int(toFloat(ob["server_port"])),
			Outbound: ob,
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case float64:
		return t
	}
	return 0
}

// UpsertSubscription creates or replaces a subscription. When existingID is
// non-empty the old record (same id) is replaced, keeping its display name if
// newName is empty.
func (s *Store) UpsertSubscription(existingID, name, subURL string, nodes []Node, meta SubMeta, lastErr string) (Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	var sub Subscription
	idx := -1
	for i := range s.Subscriptions {
		if (existingID != "" && s.Subscriptions[i].ID == existingID) || (subURL != "" && s.Subscriptions[i].URL == subURL) {
			idx = i
			break
		}
	}
	if idx >= 0 {
		sub = s.Subscriptions[idx]
		if name != "" {
			sub.Name = name
		}
	} else {
		sub = Subscription{ID: randID()}
		if name != "" {
			sub.Name = name
		} else if subURL != "" {
			sub.Name = nameFromURL(subURL)
		} else {
			sub.Name = "手动导入"
		}
	}
	if name != "" {
		sub.Name = name
	}
	sub.URL = subURL
	sub.LastError = lastErr
	if nodes != nil {
		sub.Nodes = nodes
		sub.UpdatedAt = now
	}
	if meta.Upload > 0 {
		sub.Upload = meta.Upload
	}
	if meta.Download > 0 {
		sub.Download = meta.Download
	}
	if meta.Total > 0 {
		sub.Total = meta.Total
	}
	if meta.Expire > 0 {
		sub.Expire = meta.Expire
	}
	if idx >= 0 {
		s.Subscriptions[idx] = sub
	} else {
		s.Subscriptions = append(s.Subscriptions, sub)
	}
	if err := s.saveSubsLocked(); err != nil {
		return sub, err
	}
	return sub, nil
}

func (s *Store) DeleteSubscription(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Subscriptions {
		if s.Subscriptions[i].ID == id {
			s.Subscriptions = append(s.Subscriptions[:i], s.Subscriptions[i+1:]...)
			_ = s.saveSubsLocked()
			return true
		}
	}
	return false
}

func (s *Store) AllNodes() []Node {
	s.mu.RLock()
	defer s.mu.RUnlock()
	used := map[string]bool{}
	var nodes []Node
	for _, sub := range s.Subscriptions {
		for _, n := range sub.Nodes {
			cp := n
			// defensive: guarantee uniqueness in the generated config
			name := uniqueName(n.Name, used)
			if name != n.Name {
				cp.Name = name
				ob := make(map[string]any, len(n.Outbound))
				for k, v := range n.Outbound {
					ob[k] = v
				}
				ob["tag"] = name
				cp.Outbound = ob
			}
			nodes = append(nodes, cp)
		}
	}
	return nodes
}

func nameFromURL(u string) string {
	s := u
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return "订阅"
	}
	return s
}

// BuildConfig renders the sing-box configuration for the current settings and
// all imported nodes.
func (s *Store) BuildConfig() map[string]any {
	st := s.GetSettings()
	nodes := s.AllNodes()

	listen := "127.0.0.1"
	if st.AllowLan {
		listen = "0.0.0.0"
	}

	inbounds := []any{
		map[string]any{
			"type":        "mixed",
			"tag":         "mixed-in",
			"listen":      listen,
			"listen_port": st.MixedPort,
		},
	}

	outbounds := []any{}
	rules := []any{}
	if st.TunEnabled {
		rules = append(rules,
			map[string]any{"action": "sniff"},
			map[string]any{"protocol": "dns", "action": "hijack-dns"},
		)
	}
	final := "direct"

	if len(nodes) > 0 {
		nodeTags := make([]string, 0, len(nodes))
		tagsAny := make([]any, 0, len(nodes))
		for _, n := range nodes {
			ob := n.Outbound
			outbounds = append(outbounds, ob)
			nodeTags = append(nodeTags, n.Name)
			tagsAny = append(tagsAny, n.Name)
		}
		groupMembers := append([]any{autoTag}, tagsAny...)
		outbounds = append([]any{
			map[string]any{
				"type":      "selector",
				"tag":       groupTag,
				"outbounds": groupMembers,
			},
			map[string]any{
				"type":      "urltest",
				"tag":       autoTag,
				"outbounds": tagsAny,
				"url":       st.TestURL,
				"interval":  "3m",
				"tolerance": 50,
			},
		}, outbounds...)
		final = groupTag

		rules = append(rules, map[string]any{"ip_is_private": true, "outbound": "direct"})
		if st.Mode == "rule" {
			rules = append(rules, map[string]any{
				"domain_suffix": []string{".cn"},
				"outbound":      "direct",
			})
		}
	}
	outbounds = append(outbounds, map[string]any{"type": "direct", "tag": "direct"})
	ruleSet := rules

	if st.TunEnabled {
		inbounds = append(inbounds, map[string]any{
			"type":                 "tun",
			"tag":                  "tun-in",
			"interface_name":       "nekobox-tun",
			"address":              []string{"172.19.0.1/30"},
			"mtu":                  9000,
			"auto_route":           true,
			"strict_route":         false,
			"stack":                "gvisor",
			"iproute2_table_index": 2022,
			"iproute2_rule_index":  9000,
			"route_exclude_address": []string{
				"192.168.0.0/16",
				"10.0.0.0/8",
				"172.16.0.0/12",
				"169.254.0.0/16",
				"224.0.0.0/4",
				"255.255.255.255/32",
			},
		})
	}

	route := map[string]any{
		"rules":                   ruleSet,
		"final":                   final,
		"default_domain_resolver": "dns-direct",
	}
	if st.TunEnabled {
		route["auto_detect_interface"] = true
	}

	// DNS: domestic queries go direct; everything else is resolved by DoH
	// through the proxy chain. Without a remote resolver, TUN mode would hand
	// out DNS-poisoned addresses for blocked domains (Google, YouTube, ...)
	// and those connections would then fail through the proxy.
	dnsServers := []any{
		map[string]any{
			"type":   "udp",
			"tag":    "dns-direct",
			"server": "223.5.5.5",
		},
	}
	dnsFinal := "dns-direct"
	dnsRules := []any{}
	if len(nodes) > 0 {
		dnsServers = append(dnsServers, map[string]any{
			"type":   "https",
			"tag":    "dns-proxy",
			"server": "1.1.1.1",
			"detour": groupTag,
		})
		dnsFinal = "dns-proxy"
		dnsRules = append(dnsRules,
			map[string]any{"domain": []string{"localhost"}, "server": "dns-direct"},
			map[string]any{"domain_suffix": []string{".local", ".lan", ".internal", ".arpa"}, "server": "dns-direct"},
		)
		if st.Mode == "rule" {
			dnsRules = append(dnsRules, map[string]any{"domain_suffix": []string{".cn"}, "server": "dns-direct"})
		}
	}

	cfg := map[string]any{
		"log": map[string]any{
			"level":     "info",
			"timestamp": true,
		},
		"dns": map[string]any{
			"servers":           dnsServers,
			"rules":             dnsRules,
			"final":             dnsFinal,
			"strategy":          "prefer_ipv4",
			"independent_cache": true,
		},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route":     route,
		"experimental": map[string]any{
			"clash_api": map[string]any{
				"external_controller": clashAPIAddr,
				"secret":              clashAPISecret,
			},
			"cache_file": map[string]any{
				"enabled":      true,
				"path":         "cache.db",
				"store_fakeip": true,
				"store_rdrc":   true,
				"rdrc_timeout": "7d",
			},
		},
	}
	return cfg
}
