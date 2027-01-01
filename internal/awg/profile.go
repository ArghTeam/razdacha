// Package awg implements userspace AmneziaWG exits for the managed gateway.
package awg

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/device"

	"github.com/ArghTeam/razdacha/internal/store"
	"github.com/sagernet/sing-box/option"
)

type Profile struct {
	option.WireGuardEndpointOptions
	Parameters map[string]string `json:"parameters"`
	DNS        []netip.Addr      `json:"dns,omitempty"`
}

var parameters = strings.Fields("jc jmin jmax s1 s2 s3 s4 h1 h2 h3 h4 i1 i2 i3 i4 i5 header_protection_key content_padding_addition rekey_after_time rekey_timeout reject_after_time keepalive_timeout max_handshake_attempts random_trailers disable_cookies")

func Parameter(k string) string {
	k = strings.ReplaceAll(strings.ToLower(k), "_", "")
	for _, name := range parameters {
		if strings.ReplaceAll(name, "_", "") == k {
			return name
		}
	}
	return ""
}

func key(s string) (string, error) {
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil || len(b) != 32 || string(b) == strings.Repeat("\x00", 32) {
		return "", errors.New("invalid AmneziaWG key")
	}
	return hex.EncodeToString(b), nil
}

func (p Profile) Validate() error {
	if len(p.Peers) != 1 || len(p.Address) == 0 || len(p.Parameters) == 0 {
		return errors.New("AmneziaWG requires one peer, local addresses and interface parameters")
	}
	if !slices.ContainsFunc(p.Address, func(a netip.Prefix) bool { return a.Addr().Is4() }) {
		return errors.New("AmneziaWG requires an IPv4 address")
	}
	if p.MTU != 0 && (p.MTU < 576 || p.MTU > 1500) {
		return errors.New("invalid AmneziaWG MTU")
	}
	peer := p.Peers[0]
	if peer.Address == "" || peer.Port == 0 || len(peer.AllowedIPs) == 0 || len(peer.Reserved) != 0 {
		return errors.New("invalid AmneziaWG peer")
	}
	keys := []string{p.PrivateKey, peer.PublicKey}
	if peer.PreSharedKey != "" {
		keys = append(keys, peer.PreSharedKey)
	}
	for _, s := range keys {
		if _, err := key(s); err != nil {
			return err
		}
	}
	for k, v := range p.Parameters {
		if k == "" || Parameter(k) != k || v == "" || len(v) > 2048 || strings.ContainsAny(v, "\r\n\x00") {
			return errors.New("invalid AmneziaWG parameter")
		}
		switch {
		case k == "header_protection_key":
			b, err := hex.DecodeString(v)
			if err != nil || len(b) != 32 {
				return errors.New("invalid header protection key")
			}
		case k == "disable_cookies" || k == "random_trailers":
			if _, err := strconv.ParseBool(v); err != nil {
				return fmt.Errorf("invalid %s", k)
			}
		case k[0] == 'i':
			if !validSignature(v) {
				return fmt.Errorf("invalid %s", k)
			}
		default:
			max := uint64(1<<32 - 1)
			if k[0] == 's' || k == "jmin" || k == "jmax" {
				max = 1400
			}
			if k == "content_padding_addition" {
				max = 1400
			}
			if k == "jc" {
				max = 128
			}
			parts := strings.Split(v, "-")
			if len(parts) > 2 || len(parts) > 1 && (k[0] == 'j' || k[0] == 's') {
				return fmt.Errorf("invalid %s", k)
			}
			var prev uint64
			for _, part := range parts {
				n, e := strconv.ParseUint(part, 10, 32)
				if e != nil || n > max || n < prev {
					return fmt.Errorf("invalid %s", k)
				}
				prev = n
			}
		}
	}
	var ranges [4]device.UintRange
	for i := range ranges {
		index := strconv.Itoa(i + 1)
		text := p.Parameters["h"+index]
		if text == "" {
			text = index
		}
		if err := ranges[i].FromString(text); err != nil {
			return errors.New("invalid header range")
		}
		for _, prior := range ranges[:i] {
			if prior.Overlap(ranges[i]) {
				return errors.New("overlapping AmneziaWG headers")
			}
		}
		n, _ := strconv.Atoi(p.Parameters["s"+index])
		if p.Parameters["header_protection_key"] != "" && n < 12 {
			return errors.New("header protection requires all four paddings of at least 12")
		}
	}
	minJ, _ := strconv.Atoi(p.Parameters["jmin"])
	maxJ, _ := strconv.Atoi(p.Parameters["jmax"])
	if maxJ < minJ {
		return errors.New("invalid junk range: Jmax is smaller than Jmin")
	}
	return nil
}

func (p Profile) uapi(ctx context.Context) (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	peer := p.Peers[0]
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", peer.Address)
	if err != nil || len(ips) == 0 {
		return "", errors.New("cannot resolve AmneziaWG endpoint IPv4")
	}
	priv, _ := key(p.PrivateKey)
	pub, _ := key(peer.PublicKey)
	var s strings.Builder
	fmt.Fprintf(&s, "private_key=%s\nlisten_port=%d\n", priv, p.ListenPort)
	var names []string
	for k := range p.Parameters {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(&s, "%s=%s\n", k, p.Parameters[k])
	}
	fmt.Fprintf(&s, "public_key=%s\nendpoint=%s\n", pub, netip.AddrPortFrom(ips[0].Unmap(), peer.Port))
	if peer.PreSharedKey != "" {
		v, _ := key(peer.PreSharedKey)
		fmt.Fprintf(&s, "preshared_key=%s\n", v)
	}
	for _, a := range peer.AllowedIPs {
		fmt.Fprintf(&s, "allowed_ip=%s\n", a)
	}
	fmt.Fprintf(&s, "persistent_keepalive_interval=%d\n", peer.PersistentKeepaliveInterval)
	return s.String(), nil
}

func Decode(t store.Tunnel) (Profile, error) {
	var p Profile
	if err := json.Unmarshal(t.Parsed, &p); err != nil {
		return p, errors.New("invalid AmneziaWG profile")
	}
	return p, p.Validate()
}

// Handoff is stable across recovery and rotates on transport edits.
func Handoff(t store.Tunnel) (uint16, string) {
	sum := sha256.Sum256([]byte("razdacha-awg-local-v1\x00" + t.ID + "\x00" + t.Raw + "\x00" + t.SourceIP))
	id := sha256.Sum256([]byte(t.ID))
	return 20000 + (uint16(id[0])<<8|uint16(id[1]))%12000, hex.EncodeToString(sum[:])
}

// Validate documented signature tags before allocating any device buffers.
func validSignature(value string) bool {
	total := 0
	for value != "" {
		if value[0] != '<' {
			return false
		}
		tag, rest, found := strings.Cut(value[1:], ">")
		if !found {
			return false
		}
		value = strings.TrimSpace(rest)
		f := strings.Fields(tag)
		if len(f) == 1 && f[0] == "t" {
			total += 4
			continue
		}
		if len(f) != 2 {
			return false
		}
		switch f[0] {
		case "r", "rc", "rd":
			n, e := strconv.ParseUint(f[1], 10, 16)
			if e != nil {
				return false
			}
			total += int(n)
		case "b":
			if !strings.HasPrefix(f[1], "0x") {
				return false
			}
			b, e := hex.DecodeString(f[1][2:])
			if e != nil {
				return false
			}
			total += len(b)
		default:
			return false
		}
	}
	return total > 0 && total <= 1400
}
