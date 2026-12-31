package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type SubMeta struct {
	Upload   int64
	Download int64
	Total    int64
	Expire   int64
	Name     string // suggested name from Content-Disposition
}

// parseDispositionName extracts a human readable name from a
// Content-Disposition header (RFC 5987 filename* or plain filename).
func parseDispositionName(cd string) string {
	best := ""
	for _, part := range strings.Split(cd, ";") {
		part = strings.TrimSpace(part)
		if len(part) > 9 && strings.EqualFold(part[:9], "filename*") {
			v := strings.TrimSpace(part[9:])
			v = strings.TrimPrefix(v, "=")
			v = strings.Trim(v, `"`)
			if i := strings.Index(v, "''"); i >= 0 {
				v = v[i+2:]
			}
			if dec, err := url.PathUnescape(v); err == nil {
				v = dec
			}
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		} else if len(part) > 8 && strings.EqualFold(part[:8], "filename") {
			v := strings.TrimSpace(part[8:])
			v = strings.TrimPrefix(v, "=")
			v = strings.Trim(v, `"`)
			if v = strings.TrimSpace(v); v != "" && best == "" {
				best = v
			}
		}
	}
	return best
}

const subUserAgent = "clash.meta/1.19.0"

// FetchSubscription downloads a subscription URL and returns the payload plus
// traffic metadata from the subscription-userinfo header.
func FetchSubscription(rawurl string) ([]byte, SubMeta, error) {
	var meta SubMeta
	rawurl = strings.TrimSpace(rawurl)
	if rawurl == "" {
		return nil, meta, fmt.Errorf("订阅链接为空")
	}
	if !strings.HasPrefix(rawurl, "http://") && !strings.HasPrefix(rawurl, "https://") {
		return nil, meta, fmt.Errorf("订阅链接必须以 http:// 或 https:// 开头")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, meta, fmt.Errorf("无效的订阅链接: %v", err)
	}
	req.Header.Set("User-Agent", subUserAgent)
	req.Header.Set("Accept", "*/*")
	client := &http.Client{Timeout: 45 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, meta, fmt.Errorf("拉取订阅失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, meta, fmt.Errorf("拉取订阅失败: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return nil, meta, fmt.Errorf("读取订阅内容失败: %v", err)
	}
	if h := resp.Header.Get("subscription-userinfo"); h != "" {
		meta = parseUserInfo(h)
	}
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if n := parseDispositionName(cd); n != "" {
			// strip common extensions like .yaml / .txt
			for _, ext := range []string{".yaml", ".yml", ".txt", ".conf"} {
				if strings.HasSuffix(strings.ToLower(n), ext) {
					n = n[:len(n)-len(ext)]
				}
			}
			meta.Name = strings.TrimSpace(n)
		}
	}
	return data, meta, nil
}

func parseUserInfo(h string) SubMeta {
	var m SubMeta
	for _, part := range strings.Split(h, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(kv[0]))
		v, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
			continue
		}
		switch k {
		case "upload":
			m.Upload = v
		case "download":
			m.Download = v
		case "total":
			m.Total = v
		case "expire":
			m.Expire = v
		}
	}
	return m
}
