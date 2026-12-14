package src

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	doupnetrule "github.com/brad-jones/doup-openspec/projects/doup_netrule"
)

type (
	Rule        = doupnetrule.Rule
	Destination = doupnetrule.Destination
)

// BotRules are the bot-wide network rules, given to initialize, that apply to every session.
type BotRules struct {
	// Allow is a ceiling: when not empty, every destination must also match one of its rules.
	Allow []Rule
	// Deny always wins, whatever a session allows.
	Deny []Rule
}

// Policy decides where a session's requests may go.
//
// Deny (the session's or the bot's) always wins. An empty allow list allows every destination, a non-empty one only
// those it matches. The bot's allow list works the same way, on top of the session's: a destination must be allowed by
// both, so a session can never widen it.
//
// Addresses that are not on the internet (loopback, private, link-local, ...) are denied even when allowed, unless
// they are explicitly allowed by an IP/CIDR rule or by a non-wildcard host rule, of either allow list or of a
// secret's hosts. The proxy's own addresses are always denied.
type Policy struct {
	allow    []Rule
	deny     []Rule
	botAllow []Rule
	botDeny  []Rule
	// trusted are a session's secret hosts without a wildcard, whose non-public addresses count as explicitly allowed,
	// eg: a GitHub Enterprise server on a private network. They never add to allow.
	trusted []Rule
	own     *ownAddresses
}

// NewPolicy is the policy of a session with allow & deny lists, under the bot's rules, never sending to own.
func NewPolicy(bot BotRules, allow, deny []Rule, own *ownAddresses) *Policy {
	return &Policy{allow: allow, deny: deny, botAllow: bot.Allow, botDeny: bot.Deny, own: own}
}

// Trusting also counts the non-public addresses of what these non-wildcard rules match as explicitly allowed. For a
// session's secret hosts, which the host sets from the bot config.
func (p *Policy) Trusting(rules ...Rule) *Policy {
	for _, rule := range rules {
		if !rule.IsWildcard() {
			p.trusted = append(p.trusted, rule)
		}
	}
	return p
}

// Check checks a destination whose IP address is known, returning why it is denied, empty when it is allowed.
func (p *Policy) Check(dest Destination) string {
	if rule, ok := firstMatch(p.deny, dest, false); ok {
		return fmt.Sprintf("%s is denied by %q", describe(dest), rule.String())
	}
	if rule, ok := firstMatch(p.botDeny, dest, false); ok {
		return fmt.Sprintf("%s is denied by the bot's %q", describe(dest), rule.String())
	}
	allowed := matching(p.allow, dest)
	if len(p.allow) > 0 && len(allowed) == 0 {
		return describe(dest) + " is not in the allow list"
	}
	botAllowed := matching(p.botAllow, dest)
	if len(p.botAllow) > 0 && len(botAllowed) == 0 {
		return describe(dest) + " is not in the bot's allow list"
	}
	if !dest.IP.IsValid() {
		return ""
	}
	if p.own != nil {
		if err := p.own.check(dest.IP); err != nil {
			return describe(dest) + " is one of the proxy's own addresses"
		}
	}
	_, trusted := firstMatch(p.trusted, dest, false)
	explicit := anyNonWildcard(allowed) || anyNonWildcard(botAllowed) || trusted
	if IsNonPublicIP(dest.IP) && !explicit {
		return describe(dest) + " is not a public address & is not explicitly allowed"
	}
	return ""
}

// Precheck checks what can be checked before resolving the host, so obviously denied requests fail early, eg: a
// `CONNECT` before its TLS handshake. Returns why it is denied, empty when it may yet be allowed.
func (p *Policy) Precheck(host string, port uint16) string {
	host = normalizeHost(host)
	if ip, err := netip.ParseAddr(host); err == nil {
		return p.Check(Destination{Host: host, Port: port, IP: ip.WithZone("").Unmap()})
	}
	dest := Destination{Host: host, Port: port}
	for _, deny := range [][]Rule{p.deny, p.botDeny} {
		if rule, ok := firstMatch(deny, dest, true); ok {
			return fmt.Sprintf("%s is denied by %q", describe(dest), rule.String())
		}
	}
	// Only host rules can be checked without an address, any other rule may still match once resolved.
	decided := func(rules []Rule) bool {
		for _, rule := range rules {
			if !rule.IsHost() {
				return false
			}
		}
		return len(rules) > 0
	}
	if decided(p.allow) && len(matching(p.allow, dest)) == 0 {
		return describe(dest) + " is not in the allow list"
	}
	if decided(p.botAllow) && len(matching(p.botAllow, dest)) == 0 {
		return describe(dest) + " is not in the bot's allow list"
	}
	return ""
}

// Resolve resolves host & picks the first of its addresses that is allowed. The request must then be sent to exactly
// that address, so a second DNS lookup can't send it somewhere else. The error is why the destination is denied, or
// could not be resolved.
func (p *Policy) Resolve(ctx context.Context, host string, port uint16, resolver Resolver) (Destination, error) {
	host = normalizeHost(host)
	dest := Destination{Host: host, Port: port}
	if ip, err := netip.ParseAddr(host); err == nil {
		dest.IP = ip.WithZone("").Unmap()
		if reason := p.Check(dest); reason != "" {
			return Destination{}, policyError(reason)
		}
		return dest, nil
	}
	ips, err := resolver(ctx, host)
	if err != nil {
		return Destination{}, policyError(fmt.Sprintf("could not resolve %s: %v", host, err))
	}
	first := ""
	for _, ip := range ips {
		dest.IP = ip.WithZone("").Unmap()
		reason := p.Check(dest)
		if reason == "" {
			return dest, nil
		}
		if first == "" {
			first = reason
		}
	}
	if first == "" {
		first = "could not resolve " + host
	}
	return Destination{}, policyError(first)
}

// policyError is why Policy.Resolve denied a destination, its text being the whole reason.
type policyError string

func (e policyError) Error() string {
	return string(e)
}

func firstMatch(rules []Rule, dest Destination, hostsOnly bool) (Rule, bool) {
	for _, rule := range rules {
		if (!hostsOnly || rule.IsHost()) && rule.Matches(dest) {
			return rule, true
		}
	}
	return Rule{}, false
}

func matchesAny(rules []Rule, dest Destination) bool {
	_, ok := firstMatch(rules, dest, false)
	return ok
}

func matching(rules []Rule, dest Destination) []Rule {
	var matched []Rule
	for _, rule := range rules {
		if rule.Matches(dest) {
			matched = append(matched, rule)
		}
	}
	return matched
}

func anyNonWildcard(rules []Rule) bool {
	for _, rule := range rules {
		if !rule.IsWildcard() {
			return true
		}
	}
	return false
}

// describe is `host:port`, followed by the IP address in brackets when the host isn't it.
func describe(dest Destination) string {
	host := dest.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	authority := host + ":" + strconv.Itoa(int(dest.Port))
	if dest.IP.IsValid() && dest.IP.String() != dest.Host {
		return authority + " (" + dest.IP.String() + ")"
	}
	return authority
}
