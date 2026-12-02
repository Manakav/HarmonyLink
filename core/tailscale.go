//go:build with_gvisor && !no_tailscale

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/tailscale/client/local"
	"github.com/metacubex/tailscale/ipn"
	"github.com/metacubex/tailscale/ipn/ipnstate"
)

const tailnetPolicy = "TAILSCALE"

var tailnetHostnamePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

type tailnetSettings struct {
	Enabled      bool   `json:"enabled"`
	Hostname     string `json:"hostname,omitempty"`
	ControlURL   string `json:"controlUrl"`
	AcceptRoutes bool   `json:"acceptRoutes"`
	ExitNode     string `json:"exitNode"`
}

type tailnetRequest struct {
	Action   string          `json:"action"`
	Settings tailnetSettings `json:"settings"`
	AuthKey  string          `json:"authKey"`
}

type tailnetPeer struct {
	Name     string       `json:"name"`
	DNSName  string       `json:"dnsName"`
	IPs      []netip.Addr `json:"ips"`
	Online   bool         `json:"online"`
	ExitNode bool         `json:"exitNode"`
}

type tailnetStatus struct {
	State          string        `json:"state"`
	AuthURL        string        `json:"authUrl,omitempty"`
	IPs            []netip.Addr  `json:"ips,omitempty"`
	Peers          []tailnetPeer `json:"peers,omitempty"`
	MagicDNS       string        `json:"magicDns,omitempty"`
	MachineName    string        `json:"machineName,omitempty"`
	ExitNodeActive bool          `json:"exitNodeActive"`
	routes         []netip.Prefix
	domains        map[string]bool
}

type tailnetSession struct {
	settings            tailnetSettings
	proxy               C.Proxy
	ctx                 context.Context
	cancel              context.CancelFunc
	status              atomic.Pointer[tailnetStatus]
	opMu                sync.Mutex
	lastExitAttempt     time.Time
	hostname            string
	lastHostnameAttempt time.Time
}

var tailnet struct {
	mu              sync.Mutex
	settings        tailnetSettings
	session         *tailnetSession
	failure         string
	defaultHostname string
}

func tailnetPreferencesPath() string {
	return filepath.Join(C.Path.HomeDir(), "tailscale-settings.json")
}

func restoreTailnet(deviceName string) {
	tailnet.mu.Lock()
	defer tailnet.mu.Unlock()
	tailnet.defaultHostname = defaultTailnetHostname(deviceName)
	tailnet.settings = tailnetSettings{}
	data, err := os.ReadFile(tailnetPreferencesPath())
	if err == nil {
		var saved tailnetSettings
		if json.Unmarshal(data, &saved) == nil {
			tailnet.settings, _ = validateTailnetSettings(saved)
		}
	}
}

func defaultTailnetHostname(deviceName string) string {
	const prefix = "harmonylink"
	name := strings.ToLower(strings.TrimSpace(deviceName))
	name = strings.TrimPrefix(name, "huawei ")
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	if len(parts) == 0 {
		return prefix
	}
	hostname := prefix + "-" + strings.Join(parts, "-")
	return strings.TrimRight(hostname[:min(len(hostname), 63)], "-")
}

func validateTailnetSettings(settings tailnetSettings) (tailnetSettings, error) {
	settings.Hostname = strings.ToLower(strings.TrimSpace(settings.Hostname))
	if settings.Hostname != "" && !tailnetHostnamePattern.MatchString(settings.Hostname) {
		return tailnetSettings{}, errors.New("invalid_hostname")
	}
	settings.ControlURL = strings.TrimSpace(settings.ControlURL)
	if settings.ControlURL != "" {
		u, err := url.Parse(settings.ControlURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || len(settings.ControlURL) > 2048 {
			return tailnetSettings{}, errors.New("invalid_control_url")
		}
		u.Host = strings.ToLower(u.Host)
		settings.ControlURL = strings.TrimRight(u.String(), "/")
		if settings.ControlURL == "https://controlplane.tailscale.com" {
			settings.ControlURL = ""
		}
	}
	if settings.ExitNode != "" {
		addr, err := netip.ParseAddr(settings.ExitNode)
		if err != nil || addr.Zone() != "" {
			return tailnetSettings{}, errors.New("invalid_exit_node")
		}
		settings.ExitNode = addr.String()
	}
	return settings, nil
}

func saveTailnetSettings(settings tailnetSettings) error {
	data, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(C.Path.HomeDir(), ".tailscale-settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), tailnetPreferencesPath())
}

func stopTailnet() {
	tailnet.mu.Lock()
	defer tailnet.mu.Unlock()
	closeTailnetSession()
}

func closeTailnetSession() {
	if s := tailnet.session; s != nil {
		s.cancel()
		_ = s.proxy.Close()
		tailnet.session = nil
	}
}

func attachTailnet(cfg *config.Config) {
	tailnet.mu.Lock()
	defer tailnet.mu.Unlock()
	settings := tailnet.settings
	hostname := settings.Hostname
	if hostname == "" {
		hostname = tailnet.defaultHostname
	}
	tailnet.failure = ""
	if !settings.Enabled {
		closeTailnetSession()
		return
	}
	if _, exists := cfg.Proxies[tailnetPolicy]; exists {
		closeTailnetSession()
		tailnet.failure = "PolicyConflict"
		return
	}
	s := tailnet.session
	if s == nil || s.settings.ControlURL != settings.ControlURL ||
		s.settings.AcceptRoutes != settings.AcceptRoutes {
		closeTailnetSession()
		hash := sha256.Sum256([]byte(settings.ControlURL))
		out, err := outbound.NewTailscale(outbound.TailscaleOption{
			Name:         tailnetPolicy,
			Hostname:     hostname,
			ControlURL:   settings.ControlURL,
			StateDir:     filepath.Join("harmonylink-tailscale", fmt.Sprintf("%x", hash[:16])),
			UDP:          true,
			AcceptRoutes: &settings.AcceptRoutes,
		})
		if err != nil {
			tailnet.failure = "Error"
			return
		}
		if managed, ok := any(out).(interface{ HarmonyLinkConfigure() }); ok {
			managed.HarmonyLinkConfigure()
		}
		ctx, cancel := context.WithCancel(context.Background())
		s = &tailnetSession{
			settings: settings,
			hostname: hostname,
			proxy:    adapter.NewProxy(out),
			ctx:      ctx,
			cancel:   cancel,
		}
		tailnet.session = s
	}
	cfg.Proxies[tailnetPolicy] = s.proxy
	rule := tailnetRule{session: s}
	cfg.Rules = append([]C.Rule{rule}, cfg.Rules...)
	if settings.ExitNode != "" {
		index := slices.IndexFunc(cfg.Rules, func(rule C.Rule) bool {
			return rule.RuleType() == C.MATCH
		})
		if index < 0 {
			index = len(cfg.Rules)
		}
		cfg.Rules = slices.Insert(cfg.Rules, index, C.Rule(tailnetRule{session: s, fallback: true}))
	}
	cfg.DNS.Enable = true
	cfg.DNS.NameServerPolicy = append([]dns.Policy{{
		Matcher:     rule,
		NameServers: []dns.NameServer{{Net: "tailscale", Addr: tailnetPolicy}},
	}}, cfg.DNS.NameServerPolicy...)
	s.opMu.Lock()
	if s.hostname != hostname {
		s.hostname = hostname
		s.lastHostnameAttempt = time.Time{}
	}
	changedExit := s.settings.ExitNode != settings.ExitNode
	s.settings.ExitNode = settings.ExitNode
	if changedExit {
		s.lastExitAttempt = time.Time{}
		s.status.Store(&tailnetStatus{State: "Starting"})
	}
	s.opMu.Unlock()
	if s.status.CompareAndSwap(nil, &tailnetStatus{State: "Starting"}) {
		safeGoDetached("Tailscale", s.run)
	}
}

func (s *tailnetSession) localClient() (*local.Client, error) {
	out, ok := s.proxy.Adapter().(interface {
		HarmonyLinkLocalClient(context.Context) (*local.Client, error)
	})
	if !ok {
		return nil, errors.New("tailscale_core_unavailable")
	}
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	return out.HarmonyLinkLocalClient(ctx)
}

func (s *tailnetSession) run() {
	lc, err := s.localClient()
	if err != nil {
		s.status.Store(&tailnetStatus{State: "Error"})
		return
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		s.opMu.Lock()
		s.refresh(lc)
		s.opMu.Unlock()
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *tailnetSession) refresh(lc *local.Client) {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	status, err := lc.Status(ctx)
	if err != nil {
		return
	}
	if status.Self != nil && status.Self.HostName != s.hostname &&
		time.Since(s.lastHostnameAttempt) >= 10*time.Second {
		s.lastHostnameAttempt = time.Now()
		_, _ = lc.EditPrefs(ctx, &ipn.MaskedPrefs{
			Prefs:       ipn.Prefs{Hostname: s.hostname},
			HostnameSet: true,
		})
	}
	next := makeTailnetStatus(status, s.settings.AcceptRoutes, s.settings.ExitNode)
	hasExit := status.ExitNodeStatus != nil
	needsExit := s.settings.ExitNode != "" && !next.ExitNodeActive
	if status.BackendState == "Running" && (needsExit || (hasExit && s.settings.ExitNode == "")) &&
		time.Since(s.lastExitAttempt) >= 10*time.Second {
		s.lastExitAttempt = time.Now()
		prefs := &ipn.MaskedPrefs{ExitNodeIDSet: true, ExitNodeIPSet: true, AutoExitNodeSet: true}
		if s.settings.ExitNode != "" {
			err = prefs.SetExitNodeIP(s.settings.ExitNode, status)
		}
		if err == nil {
			_, _ = lc.EditPrefs(ctx, prefs)
		}
	}
	previous := s.status.Swap(next)
	if previous == nil || previous.MagicDNS != next.MagicDNS || !mapsEqualDomains(previous.domains, next.domains) {
		flushTailnetDNSCache()
	}
}

func mapsEqualDomains(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for domain := range a {
		if !b[domain] {
			return false
		}
	}
	return true
}

func makeTailnetStatus(status *ipnstate.Status, acceptRoutes bool, exitNode string) *tailnetStatus {
	next := &tailnetStatus{
		State:   status.BackendState,
		AuthURL: status.AuthURL,
		IPs:     status.TailscaleIPs,
		domains: make(map[string]bool, len(status.Peer)*2),
	}
	if status.BackendState != "Running" {
		return next
	}
	if status.Self != nil {
		next.MachineName, _, _ = strings.Cut(tailnetDomain(status.Self.DNSName), ".")
		if next.MachineName == "" {
			next.MachineName = status.Self.HostName
		}
	}
	if status.CurrentTailnet != nil && status.CurrentTailnet.MagicDNSEnabled {
		next.MagicDNS = tailnetDomain(status.CurrentTailnet.MagicDNSSuffix)
	}
	if exitNode != "" && status.ExitNodeStatus != nil && status.ExitNodeStatus.Online {
		next.ExitNodeActive = slices.ContainsFunc(status.ExitNodeStatus.TailscaleIPs, func(prefix netip.Prefix) bool {
			return prefix.Addr().String() == exitNode
		})
	}
	for _, peer := range status.Peer {
		if peer == nil {
			continue
		}
		domain := tailnetDomain(peer.DNSName)
		next.Peers = append(next.Peers, tailnetPeer{
			Name: peer.HostName, DNSName: domain, IPs: peer.TailscaleIPs,
			Online: peer.Online, ExitNode: peer.ExitNodeOption,
		})
		if next.MagicDNS != "" && strings.HasSuffix(domain, "."+next.MagicDNS) {
			next.domains[strings.TrimSuffix(domain, "."+next.MagicDNS)] = true
		}
		if domain != "" {
			next.domains[domain] = true
		}
		for _, ip := range peer.TailscaleIPs {
			if ip.IsValid() {
				next.routes = append(next.routes, netip.PrefixFrom(ip, ip.BitLen()))
			}
		}
		if acceptRoutes && peer.PrimaryRoutes != nil {
			for i := 0; i < peer.PrimaryRoutes.Len(); i++ {
				prefix := peer.PrimaryRoutes.At(i)
				if prefix.IsValid() && prefix.Bits() > 0 {
					next.routes = append(next.routes, prefix)
				}
			}
		}
	}
	slices.SortFunc(next.Peers, func(a, b tailnetPeer) int {
		return strings.Compare(a.DNSName, b.DNSName)
	})
	return next
}

func tailnetDomain(domain string) string {
	return strings.ToLower(strings.TrimSuffix(domain, "."))
}

type tailnetRule struct {
	session  *tailnetSession
	fallback bool
}

func (rule tailnetRule) RuleType() C.RuleType    { return C.OR }
func (rule tailnetRule) Adapter() string         { return tailnetPolicy }
func (rule tailnetRule) Payload() string         { return tailnetPolicy }
func (rule tailnetRule) ProviderNames() []string { return nil }

func (rule tailnetRule) MatchDomain(domain string) bool {
	status := rule.session.status.Load()
	if status == nil || status.State != "Running" {
		return false
	}
	domain = tailnetDomain(domain)
	return status.domains[domain] || (status.MagicDNS != "" &&
		(domain == status.MagicDNS || strings.HasSuffix(domain, "."+status.MagicDNS)))
}

func (rule tailnetRule) Match(metadata *C.Metadata, _ C.RuleMatchHelper) (bool, string) {
	status := rule.session.status.Load()
	if status == nil || status.State != "Running" {
		if rule.fallback {
			return true, "REJECT"
		}
		return false, tailnetPolicy
	}
	if rule.fallback {
		if status.ExitNodeActive {
			return true, tailnetPolicy
		}
		return true, "REJECT"
	}
	return rule.MatchDomain(metadata.RuleHost()) || slices.ContainsFunc(status.routes, func(prefix netip.Prefix) bool {
		return prefix.Contains(metadata.DstIP.Unmap())
	}), tailnetPolicy
}

func handleTailnet(request tailnetRequest) (any, error) {
	if request.Action == "configure" {
		settings, err := validateTailnetSettings(request.Settings)
		if err != nil {
			return nil, err
		}
		configMu.Lock()
		defer configMu.Unlock()
		var cfg *config.Config
		if currentConfig != nil {
			cfg, err = loadConfig(filepath.Join(C.Path.HomeDir(), "config.yaml"))
			if errors.Is(err, os.ErrNotExist) {
				cfg, err = config.ParseRawConfig(config.DefaultRawConfig())
			}
			if err != nil {
				return nil, errors.New("profile_apply_failed")
			}
		}
		tailnet.mu.Lock()
		if err := saveTailnetSettings(settings); err != nil {
			tailnet.mu.Unlock()
			return nil, errors.New("settings_save_failed")
		}
		tailnet.settings = settings
		tailnet.mu.Unlock()
		if cfg != nil {
			applyParsedConfig(cfg, appliedSetupParams)
		}
		return tailnetSnapshot(), nil
	}
	if request.Action == "status" {
		return tailnetSnapshot(), nil
	}
	if request.Action != "login" && request.Action != "logout" {
		return nil, errors.New("invalid_action")
	}
	tailnet.mu.Lock()
	s := tailnet.session
	tailnet.mu.Unlock()
	if s == nil || tunnel.AllProxies()[tailnetPolicy] != s.proxy {
		return nil, errors.New("tailscale_not_started")
	}
	lc, err := s.localClient()
	if err != nil {
		return nil, errors.New("tailscale_not_started")
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	ctx, cancel := context.WithTimeout(s.ctx, 8*time.Second)
	defer cancel()
	if request.Action == "logout" {
		err = lc.Logout(ctx)
		if err == nil {
			s.status.Store(&tailnetStatus{State: "NeedsLogin"})
		}
	} else if request.AuthKey == "" {
		err = lc.StartLoginInteractive(ctx)
	} else {
		authKey := strings.TrimSpace(request.AuthKey)
		if len(authKey) == 0 || len(authKey) > 1024 || strings.ContainsFunc(authKey, unicode.IsSpace) {
			return nil, errors.New("invalid_auth_key")
		}
		err = lc.Start(ctx, ipn.Options{AuthKey: authKey})
	}
	if err != nil {
		return nil, errors.New("tailscale_action_failed")
	}
	s.refresh(lc)
	return nil, nil
}

func tailnetSnapshot() any {
	tailnet.mu.Lock()
	defer tailnet.mu.Unlock()
	status := &tailnetStatus{State: "Disabled"}
	if tailnet.settings.Enabled {
		status.State = "Starting"
		if tailnet.failure != "" {
			status.State = tailnet.failure
		}
		if s := tailnet.session; s != nil && s.status.Load() != nil {
			status = s.status.Load()
		}
	}
	return struct {
		Settings        tailnetSettings `json:"settings"`
		DefaultHostname string          `json:"defaultHostname"`
		*tailnetStatus
	}{tailnet.settings, tailnet.defaultHostname, status}
}
