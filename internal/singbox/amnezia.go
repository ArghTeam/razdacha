package singbox

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"

	"github.com/ArghTeam/razdacha/internal/awg"
	"github.com/ArghTeam/razdacha/internal/store"
	"github.com/sagernet/sing-box/option"
)

func parseAWG(opts *option.WireGuardEndpointOptions, sections []iniSection) (ParseResult, bool, error) {
	p := awg.Profile{WireGuardEndpointOptions: *opts, Parameters: map[string]string{}}
	for _, sec := range sections {
		for k, v := range sec.values {
			if name := awg.Parameter(k); name != "" {
				if sec.name != "interface" {
					return ParseResult{}, true, fmt.Errorf("%w: misplaced AmneziaWG parameter", ErrParse)
				}
				if name == "header_protection_key" {
					if key, err := base64.StdEncoding.DecodeString(v); err == nil && len(key) == 32 {
						v = hex.EncodeToString(key)
					}
				}
				p.Parameters[name] = v
			}
		}
	}
	if len(p.Parameters) == 0 {
		return ParseResult{}, false, nil
	}
	for _, sec := range sections {
		for k, v := range sec.values {
			if awg.Parameter(k) != "" {
				continue
			}
			allowed := " privatekey address mtu listenport dns "
			if sec.name == "peer" {
				allowed = " publickey presharedkey endpoint allowedips persistentkeepalive "
			}
			if strings.ContainsAny(k, " \t") || !strings.Contains(allowed, " "+k+" ") {
				return ParseResult{}, true, fmt.Errorf("%w: unsupported AmneziaWG field %q", ErrParse, k)
			}
			if k == "dns" {
				for _, raw := range strings.Split(v, ",") {
					ip, err := netip.ParseAddr(strings.TrimSpace(raw))
					if err != nil {
						return ParseResult{}, true, fmt.Errorf("%w: invalid AmneziaWG DNS address", ErrParse)
					}
					p.DNS = append(p.DNS, ip)
				}
			}
		}
	}
	if err := p.Validate(); err != nil {
		return ParseResult{}, true, fmt.Errorf("%w: %w", ErrParse, err)
	}
	raw, err := json.Marshal(p)
	return ParseResult{Type: store.TunnelAmneziaWG, Source: store.SourceWGConf, Parsed: raw}, true, err
}
