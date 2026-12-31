package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ---------- generic helpers for map[string]any ----------

func str(m map[string]any, k string) string {
	v, ok := m[k]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	return ""
}

func num(m map[string]any, k string) int {
	v, ok := m[k]
	if !ok || v == nil {
		return 0
	}
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	}
	return 0
}

func bl(m map[string]any, k string) bool {
	v, ok := m[k]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case int:
		return t != 0
	case float64:
		return t != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1" || s == "yes"
	}
	return false
}

func submap(m map[string]any, k string) map[string]any {
	if m == nil {
		return nil
	}
	if v, ok := m[k]; ok {
		if mm, ok2 := v.(map[string]any); ok2 {
			return mm
		}
	}
	return nil
}

func strSlice(v any) []string {
	var out []string
	switch t := v.(type) {
	case []any:
		for _, it := range t {
			if s := strings.TrimSpace(fmt.Sprint(it)); s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, t...)
	case string:
		for _, s := range strings.Split(t, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := str(m, k); s != "" {
			return s
		}
	}
	return ""
}

func boolStr(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes":
		return true
	}
	return false
}

func parseBandwidth(s string) int {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0
	}
	s = strings.TrimSuffix(s, "mbps")
	s = strings.TrimSuffix(s, "m")
	s = strings.TrimSpace(s)
	f, _ := strconv.ParseFloat(s, 64)
	return int(f)
}

// ---------- entry ----------

// ParseSubscription detects the subscription format (Clash YAML, sing-box JSON,
// base64 share-links or plain share-links) and returns sing-box outbounds.
func ParseSubscription(data []byte) (outbounds []map[string]any, skipped int, err error) {
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if text == "" {
		return nil, 0, fmt.Errorf("订阅内容为空")
	}

	// 1. sing-box JSON
	if strings.HasPrefix(text, "{") {
		var root map[string]any
		if e := json.Unmarshal([]byte(text), &root); e == nil {
			if obs, ok := root["outbounds"].([]any); ok {
				for _, it := range obs {
					if m, ok := it.(map[string]any); ok {
						t := strings.ToLower(str(m, "type"))
						if isProxyType(t) {
							if n := normalizeOutbound(m); n != nil {
								outbounds = append(outbounds, n)
							} else {
								skipped++
							}
						}
					}
				}
				if len(outbounds) > 0 {
					return outbounds, skipped, nil
				}
			}
		}
	}

	// 2. Clash YAML
	if strings.Contains(text, "proxies:") {
		var root map[string]any
		if e := yaml.Unmarshal([]byte(text), &root); e == nil {
			if ps, ok := root["proxies"].([]any); ok {
				for _, it := range ps {
					if m, ok := it.(map[string]any); ok {
						if ob := clashToOutbound(m); ob != nil {
							outbounds = append(outbounds, ob)
						} else {
							skipped++
						}
					}
				}
				if len(outbounds) > 0 {
					return outbounds, skipped, nil
				}
				if len(ps) > 0 {
					return nil, len(ps), fmt.Errorf("Clash 配置里没有可识别的节点")
				}
			}
		}
	}

	// 3. share links, possibly base64 wrapped
	parseLines := func(s string) ([]map[string]any, int) {
		var obs []map[string]any
		sk := 0
		for _, line := range strings.Split(s, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
				continue
			}
			if ob := parseShareLink(line); ob != nil {
				obs = append(obs, ob)
			} else if strings.Contains(line, "://") {
				sk++
			}
		}
		return obs, sk
	}

	if obs, sk := parseLines(text); len(obs) > 0 {
		return obs, sk, nil
	}
	if dec, ok := decodeBase64Loose(text); ok {
		if obs, sk := parseLines(string(dec)); len(obs) > 0 {
			return obs, sk, nil
		}
	}
	return nil, skipped, fmt.Errorf("无法识别的订阅格式（支持 Clash YAML、v2rayN/SS 链接、sing-box JSON）")
}

func isProxyType(t string) bool {
	switch t {
	case "shadowsocks", "vmess", "vless", "trojan", "hysteria", "hysteria2", "tuic", "socks", "http", "anytls", "ssh", "wireguard":
		return true
	}
	return false
}

func decodeBase64Loose(s string) ([]byte, bool) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, s)
	encs := []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	}
	for _, e := range encs {
		if b, err := e.DecodeString(s); err == nil && len(b) > 0 {
			return b, true
		}
	}
	return nil, false
}

func b64(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "#"); i >= 0 {
		s = s[:i]
	}
	if b, ok := decodeBase64Loose(s); ok {
		return string(b)
	}
	return s
}

// ---------- sing-box outbound normalization (JSON style, camelCase -> snake_case) ----------

func normalizeOutbound(m map[string]any) map[string]any {
	t := strings.ToLower(str(m, "type"))
	name := firstStr(m, "tag", "name")
	server := str(m, "server")
	port := num(m, "server_port")
	if port == 0 {
		port = num(m, "port")
	}
	if name == "" || server == "" || port <= 0 {
		return nil
	}
	// rebuild a clean copy with only known keys so camelCase variants are dropped
	ob := map[string]any{"type": t, "tag": name, "server": server, "server_port": port}
	for _, k := range []string{"method", "password", "uuid", "flow", "security", "alter_id", "auth_str", "obfs", "plugin", "plugin_opts", "username", "version", "packet_encoding", "network", "congestion_control", "udp_relay_mode", "up_mbps", "down_mbps", "encryption"} {
		if v, ok := m[k]; ok && v != nil {
			ob[k] = v
		}
	}
	if tr, ok := m["transport"].(map[string]any); ok {
		nt := map[string]any{"type": str(tr, "type")}
		if p := str(tr, "path"); p != "" {
			nt["path"] = p
		}
		if h, ok := tr["headers"].(map[string]any); ok {
			nh := map[string]any{}
			for k, v := range h {
				nh[k] = fmt.Sprint(v)
			}
			nt["headers"] = nh
		}
		if sn := firstStr(tr, "service_name", "serviceName"); sn != "" {
			nt["service_name"] = sn
		}
		if h, ok := tr["host"]; ok {
			nt["host"] = strSlice(h)
		}
		ob["transport"] = nt
	}
	if tls, ok := m["tls"].(map[string]any); ok {
		ob["tls"] = buildTLS(bl(tls, "enabled"), str(tls, "server_name"), bl(tls, "insecure"), strSlice(tls["alpn"]), str(tls, "fingerprint"), submap(tls, "reality"))
	}
	if obfs, ok := m["obfs"].(map[string]any); ok {
		ob["obfs"] = map[string]any{"type": str(obfs, "type"), "password": str(obfs, "password")}
	}
	return ob
}

// ---------- Clash YAML proxies -> sing-box outbounds ----------

func clashToOutbound(p map[string]any) map[string]any {
	typ := strings.ToLower(str(p, "type"))
	name := str(p, "name")
	server := str(p, "server")
	port := num(p, "port")
	if name == "" || server == "" || port <= 0 {
		return nil
	}
	base := func(t string) map[string]any {
		return map[string]any{"type": t, "tag": name, "server": server, "server_port": port}
	}

	switch typ {
	case "ss", "shadowsocks":
		ob := base("shadowsocks")
		ob["method"] = str(p, "cipher")
		ob["password"] = str(p, "password")
		if plugin := str(p, "plugin"); plugin != "" {
			ob["plugin"] = plugin
			if po := submap(p, "plugin-opts"); len(po) > 0 {
				parts := []string{}
				keys := make([]string, 0, len(po))
				for k := range po {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					val := str(po, k)
					if val == "" {
						if bl(po, k) {
							val = "true"
						} else {
							continue
						}
					}
					if k == "mode" && plugin == "v2ray-plugin" {
						continue // mode is encoded in the plugin name
					}
					parts = append(parts, k+"="+val)
				}
				if len(parts) > 0 {
					ob["plugin_opts"] = strings.Join(parts, ";")
				}
			}
		}
		if s := str(p, "udp-over-tcp"); s != "" {
			if bl(p, "udp-over-tcp") {
				ob["udp_over_tcp"] = true
			}
		}
		return ob

	case "vmess":
		ob := base("vmess")
		ob["uuid"] = str(p, "uuid")
		sec := str(p, "cipher")
		if sec == "" {
			sec = "auto"
		}
		ob["security"] = sec
		if aid := num(p, "alterId"); aid > 0 {
			ob["alter_id"] = aid
		}
		addTransport(ob, p)
		if tls := clashTLS(p, server, bl(p, "tls"), ""); tls != nil {
			ob["tls"] = tls
		}
		return ob

	case "vless":
		ob := base("vless")
		ob["uuid"] = str(p, "uuid")
		if flow := str(p, "flow"); flow != "" {
			ob["flow"] = flow
		}
		reality := submap(p, "reality-opts")
		tls := clashTLS(p, server, bl(p, "tls") || reality != nil, "")
		if reality != nil {
			if tls == nil {
				tls = map[string]any{"enabled": true}
			}
			ensureUTLS(tls, p, true)
			tls["reality"] = map[string]any{
				"enabled":    true,
				"public_key": firstStr(reality, "public-key", "public_key"),
				"short_id":   firstStr(reality, "short-id", "short_id"),
			}
			if _, ok := tls["server_name"]; !ok {
				if sni := firstStr(p, "servername", "sni"); sni != "" {
					tls["server_name"] = sni
				}
			}
		}
		if tls != nil {
			ob["tls"] = tls
		}
		addTransport(ob, p)
		return ob

	case "trojan":
		ob := base("trojan")
		ob["password"] = str(p, "password")
		if flow := str(p, "flow"); flow != "" {
			ob["flow"] = flow
		}
		if tls := clashTLS(p, server, true, ""); tls != nil {
			ob["tls"] = tls
		}
		addTransport(ob, p)
		return ob

	case "hysteria2", "hy2":
		ob := base("hysteria2")
		ob["password"] = firstStr(p, "password", "auth")
		if up := parseBandwidth(firstStr(p, "up", "up_mbps")); up > 0 {
			ob["up_mbps"] = up
		}
		if dn := parseBandwidth(firstStr(p, "down", "down_mbps")); dn > 0 {
			ob["down_mbps"] = dn
		}
		if obfs := str(p, "obfs"); obfs != "" {
			ob["obfs"] = map[string]any{"type": obfs, "password": str(p, "obfs-password")}
		}
		alpn := strSlice(p["alpn"])
		if len(alpn) == 0 {
			alpn = []string{"h3"}
		}
		ob["tls"] = buildTLS(true, firstStr(p, "sni", "servername"), bl(p, "skip-cert-verify"), alpn, "", nil)
		return ob

	case "hysteria":
		ob := base("hysteria")
		if up := parseBandwidth(firstStr(p, "up", "up_mbps")); up > 0 {
			ob["up_mbps"] = up
		}
		if dn := parseBandwidth(firstStr(p, "down", "down_mbps")); dn > 0 {
			ob["down_mbps"] = dn
		}
		if a := firstStr(p, "auth-str", "auth_str"); a != "" {
			ob["auth_str"] = a
		}
		if obfs := str(p, "obfs"); obfs != "" && obfs != "plain" {
			ob["obfs"] = obfs
		}
		if proto := str(p, "protocol"); proto != "" {
			ob["protocol"] = proto
		}
		alpn := strSlice(p["alpn"])
		if len(alpn) == 0 {
			alpn = []string{"h3"}
		}
		ob["tls"] = buildTLS(true, firstStr(p, "sni", "servername"), bl(p, "skip-cert-verify"), alpn, "", nil)
		return ob

	case "tuic":
		ob := base("tuic")
		ob["uuid"] = str(p, "uuid")
		ob["password"] = str(p, "password")
		if cc := firstStr(p, "congestion-controller", "congestion_control"); cc != "" {
			ob["congestion_control"] = cc
		}
		if mode := firstStr(p, "udp-relay-mode", "udp_relay_mode"); mode != "" {
			ob["udp_relay_mode"] = mode
		}
		alpn := strSlice(p["alpn"])
		if len(alpn) == 0 {
			alpn = []string{"h3"}
		}
		ob["tls"] = buildTLS(true, firstStr(p, "sni", "servername"), bl(p, "skip-cert-verify"), alpn, "", nil)
		return ob

	case "socks5", "socks":
		ob := base("socks")
		ob["version"] = "5"
		if u := str(p, "username"); u != "" {
			ob["username"] = u
		}
		if pw := str(p, "password"); pw != "" {
			ob["password"] = pw
		}
		if bl(p, "tls") {
			ob["tls"] = clashTLS(p, server, true, "")
		}
		return ob

	case "http":
		ob := base("http")
		if u := str(p, "username"); u != "" {
			ob["username"] = u
		}
		if pw := str(p, "password"); pw != "" {
			ob["password"] = pw
		}
		if bl(p, "tls") {
			ob["tls"] = clashTLS(p, server, true, "")
		}
		return ob

	case "anytls":
		ob := base("anytls")
		ob["password"] = str(p, "password")
		if tls := clashTLS(p, server, true, ""); tls != nil {
			ob["tls"] = tls
		}
		return ob
	}
	return nil
}

func ensureUTLS(tls map[string]any, p map[string]any, force bool) {
	fp := ""
	if p != nil {
		fp = firstStr(p, "client-fingerprint")
	}
	if fp == "" && force {
		fp = "chrome"
	}
	if fp != "" {
		tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
	}
}

func clashTLS(p map[string]any, server string, enabled bool, defaultALPN string) map[string]any {
	if !enabled {
		return nil
	}
	sni := firstStr(p, "servername", "sni", "peer")
	insecure := bl(p, "skip-cert-verify") || bl(p, "allowInsecure")
	alpn := strSlice(p["alpn"])
	if len(alpn) == 0 && defaultALPN != "" {
		alpn = []string{defaultALPN}
	}
	tls := buildTLS(true, sni, insecure, alpn, "", nil)
	ensureUTLS(tls, p, false)
	return tls
}

func buildTLS(enabled bool, serverName string, insecure bool, alpn []string, fingerprint string, reality map[string]any) map[string]any {
	if !enabled {
		return nil
	}
	tls := map[string]any{"enabled": true}
	if serverName != "" {
		tls["server_name"] = serverName
	}
	if insecure {
		tls["insecure"] = true
	}
	if len(alpn) > 0 {
		tls["alpn"] = alpn
	}
	if fingerprint != "" {
		tls["utls"] = map[string]any{"enabled": true, "fingerprint": fingerprint}
	}
	if reality != nil {
		tls["reality"] = map[string]any{
			"enabled":    true,
			"public_key": firstStr(reality, "public_key", "public-key"),
			"short_id":   firstStr(reality, "short_id", "short-id"),
		}
	}
	return tls
}

func addTransport(ob map[string]any, p map[string]any) {
	netw := strings.ToLower(str(p, "network"))
	switch netw {
	case "ws":
		opts := submap(p, "ws-opts")
		tr := map[string]any{"type": "ws"}
		path := "/"
		if opts != nil {
			if v := str(opts, "path"); v != "" {
				path = v
			}
		}
		tr["path"] = path
		if opts != nil {
			if headers := submap(opts, "headers"); headers != nil {
				host := firstStr(headers, "Host", "host")
				if host != "" {
					tr["headers"] = map[string]any{"Host": host}
				}
			}
		}
		if m := num(opts, "max-early-data"); m > 0 && opts != nil {
			tr["max_early_data"] = m
			if ed := str(opts, "early-data-header-name"); ed != "" {
				tr["early_data_header_name"] = ed
			}
		}
		ob["transport"] = tr
	case "grpc":
		tr := map[string]any{"type": "grpc"}
		if opts := submap(p, "grpc-opts"); opts != nil {
			if sn := firstStr(opts, "grpc-service-name", "serviceName", "service_name"); sn != "" {
				tr["service_name"] = sn
			}
		}
		ob["transport"] = tr
	case "h2", "http":
		tr := map[string]any{"type": "http"}
		opts := submap(p, "h2-opts")
		if opts == nil {
			opts = submap(p, "http-opts")
		}
		if opts != nil {
			if hosts := strSlice(opts["host"]); len(hosts) > 0 {
				tr["host"] = hosts
			}
			if paths := strSlice(opts["path"]); len(paths) > 0 {
				tr["path"] = paths
			}
		}
		if tr["path"] == nil {
			tr["path"] = []string{"/"}
		}
		ob["transport"] = tr
	case "httpupgrade":
		tr := map[string]any{"type": "httpupgrade", "path": "/"}
		if opts := submap(p, "http-upgrade-opts"); opts != nil {
			if v := str(opts, "path"); v != "" {
				tr["path"] = v
			}
			if headers := submap(opts, "headers"); headers != nil {
				if host := firstStr(headers, "Host", "host"); host != "" {
					tr["host"] = host
				}
			}
		}
		ob["transport"] = tr
	}
}

// ---------- share links (v2rayN / SIP002 / sing-box style) ----------

func parseShareLink(line string) map[string]any {
	scheme := ""
	if i := strings.Index(line, "://"); i > 0 {
		scheme = strings.ToLower(line[:i])
	}
	switch scheme {
	case "vmess":
		return parseVmessLink(line)
	case "vless", "trojan", "hysteria2", "hy2", "hysteria", "tuic", "ss", "shadowsocks", "socks", "socks5", "http", "https", "anytls":
	default:
		return nil
	}

	frag := ""
	body := line
	if i := strings.Index(body, "#"); i >= 0 {
		frag = strings.TrimSpace(body[i+1:])
		body = body[:i]
		if dec, err := url.PathUnescape(frag); err == nil {
			frag = dec
		}
	}
	if scheme == "ss" || scheme == "shadowsocks" {
		return parseSSLink(body, frag)
	}

	u, err := url.Parse(body)
	if err != nil || u == nil {
		return nil
	}
	host := u.Hostname()
	port, _ := strconv.Atoi(u.Port())
	q := u.Query()
	if host == "" || port <= 0 {
		return nil
	}
	name := frag
	if name == "" {
		name = host + ":" + strconv.Itoa(port)
	}
	base := func(t string) map[string]any {
		return map[string]any{"type": t, "tag": name, "server": host, "server_port": port}
	}

	switch scheme {
	case "vless":
		ob := base("vless")
		ob["uuid"] = u.User.Username()
		if flow := q.Get("flow"); flow != "" {
			ob["flow"] = flow
		}
		sec := strings.ToLower(q.Get("security"))
		sni := firstNonEmpty(q.Get("sni"), q.Get("peer"), q.Get("host"))
		if sec == "tls" || sec == "reality" || sec == "xtls" {
			tls := map[string]any{"enabled": true}
			if sni != "" {
				tls["server_name"] = sni
			}
			if boolStr(q.Get("allowInsecure")) || boolStr(q.Get("insecure")) || boolStr(q.Get("allow_insecure")) {
				tls["insecure"] = true
			}
			if alpn := strSlice(q.Get("alpn")); len(alpn) > 0 {
				tls["alpn"] = alpn
			}
			fp := q.Get("fp")
			if sec == "reality" {
				if fp == "" {
					fp = "chrome"
				}
				tls["reality"] = map[string]any{"enabled": true, "public_key": q.Get("pbk"), "short_id": q.Get("sid")}
			}
			if fp != "" {
				tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
			}
			ob["tls"] = tls
		}
		addLinkTransport(ob, q)
		return ob

	case "trojan":
		ob := base("trojan")
		ob["password"] = u.User.Username()
		sni := firstNonEmpty(q.Get("sni"), q.Get("peer"), q.Get("host"))
		tls := map[string]any{"enabled": true}
		if sni != "" {
			tls["server_name"] = sni
		}
		if boolStr(q.Get("allowInsecure")) || boolStr(q.Get("insecure")) {
			tls["insecure"] = true
		}
		if alpn := strSlice(q.Get("alpn")); len(alpn) > 0 {
			tls["alpn"] = alpn
		}
		if fp := q.Get("fp"); fp != "" {
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
		}
		ob["tls"] = tls
		addLinkTransport(ob, q)
		return ob

	case "hysteria2", "hy2":
		ob := base("hysteria2")
		ob["password"] = u.User.Username()
		sni := firstNonEmpty(q.Get("sni"), q.Get("peer"))
		alpn := strSlice(q.Get("alpn"))
		if len(alpn) == 0 {
			alpn = []string{"h3"}
		}
		tls := buildTLS(true, sni, boolStr(q.Get("insecure")) || boolStr(q.Get("allowInsecure")), alpn, "", nil)
		ob["tls"] = tls
		if obfs := q.Get("obfs"); obfs != "" {
			ob["obfs"] = map[string]any{"type": obfs, "password": firstNonEmpty(q.Get("obfs-password"), q.Get("obfs_password"))}
		}
		if up := parseBandwidth(q.Get("up")); up > 0 {
			ob["up_mbps"] = up
		}
		if dn := parseBandwidth(q.Get("down")); dn > 0 {
			ob["down_mbps"] = dn
		}
		return ob

	case "hysteria":
		ob := base("hysteria")
		if auth := q.Get("auth"); auth != "" {
			ob["auth_str"] = auth
		} else if u.User != nil {
			ob["auth_str"] = u.User.Username()
		}
		if obfs := q.Get("obfs"); obfs != "" && obfs != "plain" {
			ob["obfs"] = obfs
		}
		alpn := strSlice(q.Get("alpn"))
		if len(alpn) == 0 {
			alpn = []string{"h3"}
		}
		ob["tls"] = buildTLS(true, firstNonEmpty(q.Get("peer"), q.Get("sni")), boolStr(q.Get("insecure")), alpn, "", nil)
		if up := parseBandwidth(q.Get("upmbps")); up > 0 {
			ob["up_mbps"] = up
		}
		if dn := parseBandwidth(q.Get("downmbps")); dn > 0 {
			ob["down_mbps"] = dn
		}
		return ob

	case "tuic":
		ob := base("tuic")
		ob["uuid"] = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			ob["password"] = pw
		}
		if cc := firstNonEmpty(q.Get("congestion_control"), q.Get("congestion-controller")); cc != "" {
			ob["congestion_control"] = cc
		}
		if mode := firstNonEmpty(q.Get("udp_relay_mode"), q.Get("udp-relay-mode")); mode != "" {
			ob["udp_relay_mode"] = mode
		}
		alpn := strSlice(q.Get("alpn"))
		if len(alpn) == 0 {
			alpn = []string{"h3"}
		}
		ob["tls"] = buildTLS(true, firstNonEmpty(q.Get("sni"), q.Get("peer")), boolStr(q.Get("allow_insecure")) || boolStr(q.Get("insecure")), alpn, firstNonEmpty(q.Get("fp"), ""), nil)
		return ob

	case "socks", "socks5", "http", "https":
		t := "socks"
		if scheme == "http" || scheme == "https" {
			t = "http"
		}
		ob := base(t)
		if t == "socks" {
			ob["version"] = "5"
		}
		if u.User != nil {
			un := u.User.Username()
			pw, hasPw := u.User.Password()
			// SIP002-style: socks://base64(user:pass)@host:port
			if !hasPw {
				if dec, ok := decodeBase64Loose(un); ok && strings.Contains(string(dec), ":") {
					parts := strings.SplitN(string(dec), ":", 2)
					un, pw, hasPw = parts[0], parts[1], true
				}
			}
			if un = strings.TrimSpace(un); un != "" {
				if dec, err := url.QueryUnescape(un); err == nil {
					un = dec
				}
				ob["username"] = un
			}
			if hasPw {
				if dec, err := url.QueryUnescape(pw); err == nil {
					pw = dec
				}
				ob["password"] = pw
			}
		}
		if scheme == "https" {
			ob["tls"] = buildTLS(true, "", false, nil, "", nil)
		}
		return ob

	case "anytls":
		ob := base("anytls")
		ob["password"] = u.User.Username()
		tls := map[string]any{"enabled": true}
		if sni := firstNonEmpty(q.Get("sni"), q.Get("peer")); sni != "" {
			tls["server_name"] = sni
		}
		if boolStr(q.Get("insecure")) || boolStr(q.Get("allowInsecure")) {
			tls["insecure"] = true
		}
		if fp := q.Get("fp"); fp != "" {
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
		}
		ob["tls"] = tls
		return ob
	}
	return nil
}

func addLinkTransport(ob map[string]any, q url.Values) {
	tp := strings.ToLower(q.Get("type"))
	host := q.Get("host")
	path := q.Get("path")
	switch tp {
	case "ws", "httpupgrade":
		tr := map[string]any{"type": tp, "path": firstNonEmpty(path, "/")}
		if host != "" {
			tr["headers"] = map[string]any{"Host": host}
		}
		ob["transport"] = tr
	case "grpc":
		sn := firstNonEmpty(q.Get("serviceName"), q.Get("service_name"), path)
		ob["transport"] = map[string]any{"type": "grpc", "service_name": strings.TrimPrefix(sn, "/")}
	case "http", "h2":
		tr := map[string]any{"type": "http", "path": []string{firstNonEmpty(path, "/")}}
		if host != "" {
			tr["host"] = strSlice(host)
		}
		ob["transport"] = tr
	}
}

func parseVmessLink(line string) map[string]any {
	raw := strings.TrimPrefix(line, "vmess://")
	raw = strings.TrimPrefix(raw, "VMESS://")
	dec, ok := decodeBase64Loose(raw)
	if !ok {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(dec, &m); err != nil {
		return nil
	}
	server := str(m, "add")
	port := num(m, "port")
	name := firstStr(m, "ps", "name")
	if name == "" {
		name = server + ":" + strconv.Itoa(port)
	}
	if server == "" || port <= 0 {
		return nil
	}
	ob := map[string]any{"type": "vmess", "tag": name, "server": server, "server_port": port}
	ob["uuid"] = str(m, "id")
	sec := firstStr(m, "scy", "security", "cipher")
	if sec == "" || sec == "auto" {
		sec = "auto"
	}
	ob["security"] = sec
	if aid := num(m, "aid"); aid > 0 {
		ob["alter_id"] = aid
	}
	netw := strings.ToLower(str(m, "net"))
	tp := strings.ToLower(str(m, "type"))
	host := str(m, "host")
	path := str(m, "path")
	switch netw {
	case "ws":
		tr := map[string]any{"type": "ws", "path": firstNonEmpty(path, "/")}
		if host != "" {
			tr["headers"] = map[string]any{"Host": host}
		}
		ob["transport"] = tr
	case "grpc":
		ob["transport"] = map[string]any{"type": "grpc", "service_name": strings.TrimPrefix(firstNonEmpty(path, str(m, "serviceName")), "/")}
	case "h2", "http":
		if tp == "http" || netw == "h2" {
			tr := map[string]any{"type": "http", "path": []string{firstNonEmpty(path, "/")}}
			if host != "" {
				tr["host"] = strSlice(host)
			}
			ob["transport"] = tr
		}
	case "httpupgrade":
		tr := map[string]any{"type": "httpupgrade", "path": firstNonEmpty(path, "/")}
		if host != "" {
			tr["host"] = host
		}
		ob["transport"] = tr
	}
	tlsOn := strings.EqualFold(str(m, "tls"), "tls") || str(m, "tls") == "true"
	if tlsOn {
		sni := firstStr(m, "sni", "host")
		alpn := strSlice(str(m, "alpn"))
		tls := buildTLS(true, sni, boolStr(str(m, "skip-cert-verify")), alpn, "", nil)
		if fp := str(m, "fp"); fp != "" {
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
		}
		ob["tls"] = tls
	}
	return ob
}

func parseSSLink(body string, frag string) map[string]any {
	rest := body
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	query := ""
	if i := strings.Index(rest, "?"); i >= 0 {
		query = rest[i+1:]
		rest = rest[:i]
	}
	var method, password, hostport string
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		userinfo := rest[:i]
		hostport = rest[i+1:]
		if strings.Contains(userinfo, ":") {
			// plain method:password (percent-encoded)
			if dec, err := url.PathUnescape(userinfo); err == nil {
				userinfo = dec
			}
			parts := strings.SplitN(userinfo, ":", 2)
			method, password = parts[0], parts[1]
		} else {
			dec := b64(userinfo)
			parts := strings.SplitN(dec, ":", 2)
			if len(parts) != 2 {
				return nil
			}
			method, password = parts[0], parts[1]
		}
	} else {
		dec := b64(rest)
		at := strings.LastIndex(dec, "@")
		if at < 0 {
			return nil
		}
		cred := dec[:at]
		hostport = dec[at+1:]
		parts := strings.SplitN(cred, ":", 2)
		if len(parts) != 2 {
			return nil
		}
		method, password = parts[0], parts[1]
	}
	host, portStr, err := splitHostPort(hostport)
	if err != nil {
		return nil
	}
	port, _ := strconv.Atoi(portStr)
	if host == "" || port <= 0 || method == "" {
		return nil
	}
	name := frag
	if name == "" {
		name = host + ":" + strconv.Itoa(port)
	}
	ob := map[string]any{"type": "shadowsocks", "tag": name, "server": host, "server_port": port, "method": method, "password": password}
	if query != "" {
		q, _ := url.ParseQuery(query)
		if plugin := q.Get("plugin"); plugin != "" {
			parts := strings.Split(plugin, ";")
			ob["plugin"] = parts[0]
			opts := []string{}
			for _, p := range parts[1:] {
				if p == "" {
					continue
				}
				if strings.Contains(p, "=") {
					opts = append(opts, p)
				} else {
					opts = append(opts, p+"=true")
				}
			}
			if len(opts) > 0 {
				ob["plugin_opts"] = strings.Join(opts, ";")
			}
		}
	}
	return ob
}

func splitHostPort(hp string) (string, string, error) {
	hp = strings.TrimSpace(hp)
	if strings.HasPrefix(hp, "[") {
		i := strings.Index(hp, "]")
		if i < 0 {
			return "", "", fmt.Errorf("bad host")
		}
		host := hp[1:i]
		rest := strings.TrimPrefix(hp[i+1:], ":")
		return host, rest, nil
	}
	i := strings.LastIndex(hp, ":")
	if i < 0 {
		return "", "", fmt.Errorf("missing port")
	}
	return hp[:i], hp[i+1:], nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
