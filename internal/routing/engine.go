package routing

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"echwk/internal/config"
)

type Metadata struct {
	Host string
	Port string
}

type Decision struct {
	Action string `json:"action"`
	Rule   string `json:"rule"`
	Index  int    `json:"index"`
}

type compiledRule struct {
	raw    config.Rule
	prefix netip.Prefix
}

type Engine struct {
	mode     string
	rules    []compiledRule
	geoCN    *GeoDB
	resolver *net.Resolver
}

func NewEngine(mode string, rules []config.Rule, geoCN *GeoDB) (*Engine, error) {
	engine := &Engine{mode: strings.ToLower(mode), geoCN: geoCN, resolver: net.DefaultResolver}
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		compiled := compiledRule{raw: rule}
		switch strings.ToUpper(rule.Type) {
		case "IP-CIDR", "IP-CIDR6":
			prefix, err := netip.ParsePrefix(strings.TrimSpace(rule.Value))
			if err != nil {
				return nil, fmt.Errorf("规则 %s 的 CIDR 无效: %w", rule.ID, err)
			}
			compiled.prefix = prefix
		case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "GEOIP", "MATCH":
		default:
			return nil, fmt.Errorf("不支持的规则类型: %s", rule.Type)
		}
		action := strings.ToUpper(rule.Action)
		if action != "ECH" && action != "DIRECT" && action != "REJECT" {
			return nil, fmt.Errorf("不支持的规则动作: %s", rule.Action)
		}
		engine.rules = append(engine.rules, compiled)
	}
	return engine, nil
}

func (e *Engine) Match(ctx context.Context, meta Metadata) Decision {
	switch e.mode {
	case "global":
		return Decision{Action: "ECH", Rule: "GLOBAL", Index: -1}
	case "direct":
		return Decision{Action: "DIRECT", Rule: "DIRECT", Index: -1}
	}

	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(meta.Host)), ".")
	literal, literalErr := netip.ParseAddr(host)
	literalOK := literalErr == nil
	var resolved []netip.Addr
	resolvedDone := literalOK
	if literalOK {
		resolved = []netip.Addr{literal.Unmap()}
	}

	resolve := func() []netip.Addr {
		if resolvedDone {
			return resolved
		}
		resolvedDone = true
		ips, err := e.resolver.LookupNetIP(ctx, "ip", host)
		if err == nil {
			for _, ip := range ips {
				resolved = append(resolved, ip.Unmap())
			}
		}
		return resolved
	}

	for idx, rule := range e.rules {
		typeName := strings.ToUpper(rule.raw.Type)
		value := strings.ToLower(strings.TrimSpace(rule.raw.Value))
		matched := false
		switch typeName {
		case "DOMAIN":
			matched = host == value
		case "DOMAIN-SUFFIX":
			matched = host == value || strings.HasSuffix(host, "."+strings.TrimPrefix(value, "."))
		case "DOMAIN-KEYWORD":
			matched = strings.Contains(host, value)
		case "IP-CIDR", "IP-CIDR6":
			if literalOK || !rule.raw.NoResolve {
				for _, ip := range resolve() {
					if rule.prefix.Contains(ip) {
						matched = true
						break
					}
				}
			}
		case "GEOIP":
			if strings.EqualFold(value, "cn") && e.geoCN != nil && (literalOK || !rule.raw.NoResolve) {
				for _, ip := range resolve() {
					if e.geoCN.Contains(ip) {
						matched = true
						break
					}
				}
			}
		case "MATCH":
			matched = true
		}
		if matched {
			return Decision{Action: strings.ToUpper(rule.raw.Action), Rule: describe(rule.raw), Index: idx}
		}
	}
	return Decision{Action: "ECH", Rule: "FINAL", Index: -1}
}

func describe(rule config.Rule) string {
	if strings.EqualFold(rule.Type, "MATCH") {
		return "MATCH"
	}
	return strings.ToUpper(rule.Type) + "," + rule.Value
}
