package main

import "github.com/metacubex/mihomo/config"

var (
	initTailscale          = func(string) {}
	prepareTailscaleConfig = func(*config.Config) {}
	shutdownTailscale      = func() {}
	manageTailscaleMethod  = withoutArguments(func(response MethodResponse) {
		response.failure("tailscale_unavailable", "the platform does not support managed Tailscale", nil)
	})
	flushTailnetDNSCache = func() {}
	appliedSetupParams   SetupParams
)
