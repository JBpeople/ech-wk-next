package routing

import (
	"context"
	"testing"

	"echwk/internal/config"
)

func TestRuleOrderAndDomainMatching(t *testing.T) {
	engine, err := NewEngine("rule", []config.Rule{
		{ID: "direct", Type: "DOMAIN-SUFFIX", Value: "example.cn", Action: "DIRECT", Enabled: true},
		{ID: "reject", Type: "DOMAIN", Value: "ads.example.cn", Action: "REJECT", Enabled: true},
		{ID: "match", Type: "MATCH", Action: "ECH", Enabled: true},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	decision := engine.Match(context.Background(), Metadata{Host: "ads.example.cn", Port: "443"})
	if decision.Action != "DIRECT" {
		t.Fatalf("ordered rules should select DIRECT, got %s", decision.Action)
	}
	decision = engine.Match(context.Background(), Metadata{Host: "other.test", Port: "443"})
	if decision.Action != "ECH" {
		t.Fatalf("MATCH should select ECH, got %s", decision.Action)
	}
}

func TestCIDRNoResolve(t *testing.T) {
	engine, err := NewEngine("rule", []config.Rule{
		{ID: "private", Type: "IP-CIDR", Value: "10.0.0.0/8", Action: "DIRECT", Enabled: true, NoResolve: true},
		{ID: "match", Type: "MATCH", Action: "ECH", Enabled: true},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	decision := engine.Match(context.Background(), Metadata{Host: "10.1.2.3", Port: "80"})
	if decision.Action != "DIRECT" {
		t.Fatalf("private IP should be DIRECT, got %s", decision.Action)
	}
}
