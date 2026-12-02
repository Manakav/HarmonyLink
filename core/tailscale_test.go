//go:build with_gvisor && !no_tailscale

package main

import (
	"net/netip"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/tailscale/ipn/ipnstate"
	"github.com/metacubex/tailscale/types/key"
	"github.com/metacubex/tailscale/types/views"
)

func TestTailnetRoutingUsesOnlyVisiblePeersAndApprovedRoutes(t *testing.T) {
	primary := views.SliceOf([]netip.Prefix{
		netip.MustParsePrefix("192.168.30.0/24"),
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("::/0"),
	})
	status := &ipnstate.Status{
		BackendState: "Running",
		CurrentTailnet: &ipnstate.TailnetStatus{
			MagicDNSEnabled: true,
			MagicDNSSuffix:  "test-tail.ts.net",
		},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): {
				DNSName: "nas.test-tail.ts.net.",
				TailscaleIPs: []netip.Addr{
					netip.MustParseAddr("100.99.0.1"),
					netip.MustParseAddr("fd7a:115c:a1e0::1"),
				},
				PrimaryRoutes: &primary,
			},
		},
	}
	session := &tailnetSession{}
	rule := tailnetRule{session: session}
	for _, acceptRoutes := range []bool{false, true} {
		session.status.Store(makeTailnetStatus(status, acceptRoutes, ""))
		for _, test := range []struct {
			host, ip string
			want     bool
		}{
			{host: "NAS.test-tail.ts.net.", want: true},
			{host: "nas", want: true},
			{host: "public.other-tail.ts.net", want: false},
			{ip: "100.99.0.1", want: true},
			{ip: "100.99.0.2", want: false},
			{ip: "fd7a:115c:a1e0::1", want: true},
			{ip: "192.168.30.1", want: acceptRoutes},
			{ip: "1.1.1.1", want: false},
		} {
			ip, _ := netip.ParseAddr(test.ip)
			matched, _ := rule.Match(&C.Metadata{Host: test.host, DstIP: ip}, C.RuleMatchHelper{})
			if matched != test.want {
				t.Errorf("Match(%q, %q), accept routes %t = %t, want %t", test.host, test.ip, acceptRoutes, matched, test.want)
			}
		}
	}
}

func TestTailnetExitNodeFailsClosed(t *testing.T) {
	session := &tailnetSession{}
	rule := tailnetRule{session: session, fallback: true}
	for _, test := range []struct {
		state  string
		active bool
		want   string
	}{
		{"NeedsLogin", false, "REJECT"},
		{"Running", false, "REJECT"},
		{"Running", true, tailnetPolicy},
	} {
		session.status.Store(&tailnetStatus{State: test.state, ExitNodeActive: test.active})
		matched, target := rule.Match(&C.Metadata{}, C.RuleMatchHelper{})
		if !matched || target != test.want {
			t.Errorf("Match with state %s, exit active %t = %t, %q", test.state, test.active, matched, target)
		}
	}
}

func TestDefaultTailnetHostname(t *testing.T) {
	for _, test := range []struct {
		device string
		want   string
	}{
		{" HUAWEI MatePad Edge ", "harmonylink-matepad-edge"},
		{"HUAWEI Pura X MAX", "harmonylink-pura-x-max"},
		{"QXS-W00", "harmonylink-qxs-w00"},
		{"平板", "harmonylink"},
		{"Link / 2", "harmonylink-link-2"},
		{strings.Repeat("A", 70), "harmonylink-" + strings.Repeat("a", 51)},
	} {
		if got := defaultTailnetHostname(test.device); got != test.want {
			t.Errorf("defaultTailnetHostname(%q) = %q, want %q", test.device, got, test.want)
		}
	}
}

func TestTailnetHostnameOverride(t *testing.T) {
	settings, err := validateTailnetSettings(tailnetSettings{Hostname: " HarmonyLink-Tablet-2 "})
	if err != nil || settings.Hostname != "harmonylink-tablet-2" {
		t.Fatalf("hostname was not normalized: %q, %v", settings.Hostname, err)
	}
	for _, hostname := range []string{"-tablet", "tablet-", "tablet.local", "平板", strings.Repeat("a", 64)} {
		if _, err := validateTailnetSettings(tailnetSettings{Hostname: hostname}); err == nil {
			t.Errorf("accepted invalid hostname %q", hostname)
		}
	}
	if settings, err = validateTailnetSettings(tailnetSettings{Enabled: true}); err != nil || !settings.Enabled || settings.Hostname != "" {
		t.Fatalf("legacy settings were not preserved: %+v, %v", settings, err)
	}
}

func TestTailnetStatusUsesCanonicalMachineName(t *testing.T) {
	status := makeTailnetStatus(&ipnstate.Status{
		BackendState: "Running",
		Self: &ipnstate.PeerStatus{
			HostName: "harmonylink-tablet",
			DNSName:  "harmonylink-tablet-1.example.ts.net.",
		},
	}, false, "")
	if status.MachineName != "harmonylink-tablet-1" {
		t.Fatalf("expected the canonical Tailnet name, got %q", status.MachineName)
	}
}
