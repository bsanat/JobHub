package fetch

import (
	"bufio"
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
)

// Robots holds the Disallow rules that apply to the collector on one host.
type Robots struct{ disallow []string }

// LoadRobots reads robots.txt; a missing file allows everything. It uses one
// request from the budget.
func LoadRobots(ctx context.Context, client *http.Client, budget *Budget, site *url.URL) Robots {
	body, err := Get(ctx, client, budget, site.Scheme+"://"+site.Host+"/robots.txt", nil)
	if err != nil {
		return Robots{}
	}
	return ParseRobots(body)
}

// ParseRobots keeps the rules of the "*" group and of any group naming JobHub.
func ParseRobots(body []byte) Robots {
	var r Robots
	applies, inAgents := false, false
	sc := bufio.NewScanner(bytes.NewReader(body))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if !inAgents {
				applies = false
			}
			inAgents = true
			agent := strings.ToLower(value)
			if agent == "*" || strings.Contains(agent, "jobhub") {
				applies = true
			}
		case "disallow":
			inAgents = false
			if applies && value != "" {
				r.disallow = append(r.disallow, value)
			}
		default:
			inAgents = false
		}
	}
	return r
}

// Allowed reports whether path may be fetched.
func (r Robots) Allowed(path string) bool {
	if path == "" {
		path = "/"
	}
	for _, rule := range r.disallow {
		prefix := strings.TrimSuffix(rule, "*")
		if strings.HasSuffix(prefix, "$") {
			if path == strings.TrimSuffix(prefix, "$") {
				return false
			}
			continue
		}
		if strings.HasPrefix(path, prefix) {
			return false
		}
	}
	return true
}
