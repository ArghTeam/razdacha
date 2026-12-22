package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"unicode"
)

// Proxy is private policy. It must never be serialized into public inventory.
type Proxy struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Protocol string   `json:"protocol"`
	Port     int      `json:"port"`
	Username string   `json:"username"`
	Password string   `json:"password"`
	TunnelID string   `json:"tunnel_id"`
	PeerIDs  []string `json:"peer_ids"`
	Enabled  bool     `json:"enabled"`
}

func proxies(ctx context.Context, q querier) ([]Proxy, error) {
	rows, err := q.QueryContext(ctx, "SELECT id,name,protocol,port,username,password,tunnel_id,peer_ids,enabled FROM proxies ORDER BY port")
	if err != nil {
		return nil, fmt.Errorf("read proxies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var result []Proxy
	for rows.Next() {
		var p Proxy
		var ids string
		if err := rows.Scan(&p.ID, &p.Name, &p.Protocol, &p.Port, &p.Username, &p.Password, &p.TunnelID, &ids, &p.Enabled); err != nil {
			return nil, fmt.Errorf("scan proxy: %w", err)
		}
		if err := json.Unmarshal([]byte(ids), &p.PeerIDs); err != nil {
			return nil, fmt.Errorf("decode allowed clients: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func randomCredential(size int) (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate proxy credential: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func (p Proxy) Validate(settings Settings) error {
	host, err := netip.ParseAddr(settings.WGServerAddress)
	if err != nil || !host.Is4() || !host.IsPrivate() {
		return fmt.Errorf("%w: proxies require a private WireGuard IPv4 gateway", ErrInvalid)
	}
	if strings.TrimSpace(p.Name) == "" || len(p.Name) > 120 || p.Protocol != "http" && p.Protocol != "socks5" {
		return fmt.Errorf("%w: choose a name and HTTP or SOCKS5", ErrInvalid)
	}
	if p.Port < 1024 || p.Port > 65535 || p.Port == settings.RealityListenPort || p.Port == settings.WGListenPort || p.Port == 1602 || p.Port == 9090 || p.Port == 8080 {
		return fmt.Errorf("%w: choose an unreserved port between 1024 and 65535", ErrInvalid)
	}
	if len(p.Username) == 0 || len(p.Username) > 255 || strings.Contains(p.Username, ":") || len(p.Password) == 0 || len(p.Password) > 255 || strings.IndexFunc(p.Username+p.Password, unicode.IsControl) >= 0 {
		return fmt.Errorf("%w: invalid proxy credentials", ErrInvalid)
	}
	if p.ID == "" || p.TunnelID == "" || len(p.PeerIDs) == 0 {
		return fmt.Errorf("%w: select an exit and at least one WireGuard client", ErrInvalid)
	}
	return nil
}

// SaveProxy allocates ports and preserves credentials inside one write transaction.
func (s *Store) SaveProxy(ctx context.Context, id string, p Proxy) (Proxy, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		settings, err := settings(ctx, tx)
		if err != nil {
			return err
		}
		all, err := proxies(ctx, tx)
		if err != nil {
			return err
		}
		var old *Proxy
		used := map[int]bool{settings.RealityListenPort: true, settings.WGListenPort: true, 8080: true, 9090: true}
		for i := range all {
			if all[i].ID == id {
				old = &all[i]
			} else {
				used[all[i].Port] = true
			}
		}
		if id != "" && old == nil {
			return ErrNotFound
		}
		p.ID = id
		p.Name = strings.TrimSpace(p.Name)
		if old == nil {
			p.ID = newID()
			if p.Username == "" {
				suffix, err := randomCredential(6)
				if err != nil {
					return err
				}
				p.Username = "proxy-" + suffix
			}
			if p.Password == "" {
				p.Password, err = randomCredential(24)
				if err != nil {
					return err
				}
			}
		} else {
			if p.Password == "" {
				p.Password = old.Password
			}
			if p.Username == "" {
				p.Username = old.Username
			}
		}
		if p.Port == 0 {
			p.Port = 3128
			for used[p.Port] {
				p.Port++
			}
		}
		if used[p.Port] {
			return fmt.Errorf("%w: proxy port is in use or reserved", ErrInvalid)
		}
		slices.Sort(p.PeerIDs)
		p.PeerIDs = slices.Compact(p.PeerIDs)
		if err := p.Validate(settings); err != nil {
			return err
		}
		if err := validatePeerEgress(ctx, tx, &p.TunnelID); err != nil {
			return err
		}
		clients, err := peers(ctx, tx)
		if err != nil {
			return err
		}
		eligible := make(map[string]bool)
		for _, c := range clients {
			eligible[c.ID] = c.Enabled && !c.WireGuardDisabled
		}
		for _, peerID := range p.PeerIDs {
			if !eligible[peerID] && (old == nil || !slices.Contains(old.PeerIDs, peerID)) {
				return fmt.Errorf("%w: select enabled WireGuard clients", ErrInvalid)
			}
		}
		ids, err := json.Marshal(p.PeerIDs)
		if err != nil {
			return fmt.Errorf("encode proxy clients: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO proxies (id,name,protocol,port,username,password,tunnel_id,peer_ids,enabled) VALUES (?,?,?,?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=excluded.name,protocol=excluded.protocol,port=excluded.port,username=excluded.username,password=excluded.password,tunnel_id=excluded.tunnel_id,peer_ids=excluded.peer_ids,enabled=excluded.enabled`, p.ID, p.Name, p.Protocol, p.Port, p.Username, p.Password, p.TunnelID, string(ids), p.Enabled)
		if err != nil {
			return fmt.Errorf("save proxy: %w", err)
		}
		return nil
	})
	return p, err
}

func (s *Store) DeleteProxy(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM proxies WHERE id=?", id)
	if err != nil {
		return fmt.Errorf("delete proxy: %w", err)
	}
	return checkAffected(res, "proxy")
}
