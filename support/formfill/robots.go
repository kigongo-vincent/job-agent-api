package formfill

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// agentName is how robots.txt files address us.
const agentName = "njia"

// Allowed reports whether the site's robots.txt lets us open address. A site
// without one allows everything.
func (c *Chrome) Allowed(ctx context.Context, address string) bool {
	return allowed(ctx, address, c.Private)
}

func allowed(ctx context.Context, address string, private bool) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.Scheme+"://"+u.Host+"/robots.txt", nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", UserAgent)
	client := &http.Client{Transport: &http.Transport{DialContext: publicDialer(private).DialContext, DisableKeepAlives: true}}
	res, err := client.Do(req)
	if err != nil {
		return true
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return true
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))

	return err != nil || robotsAllow(string(body), u.RequestURI())
}

// robotsAllow applies the group written for us, or the one for everybody. The
// longest matching rule wins, and allow wins a tie.
func robotsAllow(robots, path string) bool {
	groups := map[string][][2]string{}
	var names []string
	open := false
	for _, line := range strings.Split(robots, "\n") {
		line, _, _ = strings.Cut(line, "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if !open {
				names = nil
			}
			open = true
			names = append(names, strings.ToLower(value))
			if groups[strings.ToLower(value)] == nil {
				groups[strings.ToLower(value)] = [][2]string{}
			}
		case "allow", "disallow":
			open = false
			for _, name := range names {
				groups[name] = append(groups[name], [2]string{key, value})
			}
		}
	}
	rules, ok := groups[agentName]
	if !ok {
		rules = groups["*"]
	}
	allow, longest := true, -1
	for _, rule := range rules {
		if rule[1] == "" || !robotsMatch(rule[1], path) {
			continue
		}
		if n := len(rule[1]); n > longest || n == longest && rule[0] == "allow" {
			allow, longest = rule[0] == "allow", n
		}
	}

	return allow
}

// robotsMatch matches a rule with * for anything and $ for the end.
func robotsMatch(rule, path string) bool {
	rule, end := strings.CutSuffix(rule, "$")
	parts := strings.Split(rule, "*")
	if !strings.HasPrefix(path, parts[0]) {
		return false
	}
	rest := path[len(parts[0]):]
	for _, part := range parts[1:] {
		at := strings.Index(rest, part)
		if at < 0 {
			return false
		}
		rest = rest[at+len(part):]
	}

	return !end || rest == "" || strings.HasSuffix(rule, "*")
}
