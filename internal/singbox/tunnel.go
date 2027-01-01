package singbox

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/netip"

	"github.com/sagernet/sing/common/json/badoption"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/ArghTeam/razdacha/internal/awg"
	"github.com/ArghTeam/razdacha/internal/store"
)

// singboxTypes — соответствие типов туннеля протоколам sing-box. Тип raw сюда не
// входит: там протокол берётся из самого конфига.
var singboxTypes = map[store.TunnelType]string{
	store.TunnelWireGuard:   C.TypeWireGuard,
	store.TunnelVLESS:       C.TypeVLESS,
	store.TunnelShadowsocks: C.TypeShadowsocks,
	store.TunnelTrojan:      C.TypeTrojan,
	store.TunnelHysteria2:   C.TypeHysteria2,
	store.TunnelSOCKS:       C.TypeSOCKS,
}

// buildTunnels раскладывает включённые туннели по endpoints и outbounds.
//
// WireGuard уходит в endpoints и работает в userspace (ADR 0002): никаких
// kernel-интерфейсов wg1/wg2 и bind_interface. Остальные протоколы — обычные
// outbounds. Туннель-пул разворачивается в группу: N vless-outbound'ов плюс
// `urltest` под тегом туннеля (ADR 0010).
//
// Третье значение — идентификаторы туннелей, которые в конфиг не попали, хотя
// включены: пока это только пул без пригодных серверов. Правила на них отказывают
// так же, как правила на выключенный туннель (ADR 0013): ссылаться им не на что,
// а маршрут на несуществующий тег `sing-box check` отверг бы целиком.
func buildTunnels(list []store.Tunnel, filter store.PoolFilter, log *slog.Logger) (
	[]option.Endpoint, []option.Outbound, map[string]bool, error,
) {
	var (
		endpoints []option.Endpoint
		outbounds []option.Outbound
	)
	skipped := make(map[string]bool)
	for _, t := range list {
		if !t.Enabled {
			continue
		}
		if t.Source == store.SourcePool {
			group, ok := buildPool(t, filter, log)
			if !ok {
				skipped[t.ID] = true
				continue
			}
			outbounds = append(outbounds, group...)
			continue
		}
		typ, opts, err := tunnelOptions(t)
		if err != nil {
			return nil, nil, nil, err
		}
		if typ == C.TypeWireGuard {
			// The pinned WireGuard listener binds a wildcard. A direct detour
			// puts the source selection on the UDP socket that dials the peer.
			if t.SourceIP != "" {
				ip, err := netip.ParseAddr(t.SourceIP)
				if err != nil {
					return nil, nil, nil, err
				}
				addr := badoption.Addr(ip)
				outbounds = append(outbounds, option.Outbound{Type: C.TypeDirect, Tag: "source-" + t.ID, Options: &option.DirectOutboundOptions{DialerOptions: option.DialerOptions{Inet4BindAddress: &addr}}})
			}
			endpoints = append(endpoints, option.Endpoint{
				Type: typ, Tag: TunnelTag(t.ID), Options: opts,
			})
			continue
		}
		outbounds = append(outbounds, option.Outbound{
			Type: typ, Tag: TunnelTag(t.ID), Options: opts,
		})
	}
	return endpoints, outbounds, skipped, nil
}

// chainEndpoint собирает второе звено цепи: клон туннеля via со своим тегом и
// detour на тег первого звена (ADR 0012).
//
// Клон, а не правка исходного endpoint'а: тот же WARP обязан одновременно
// обслуживать правила без цепи, а detour на нём увёл бы в чужой канал и их.
// detour кладётся в тело конфига, потому что у sing-box он часть DialerOptions
// самого outbound'а, а не действия маршрутизации.
func chainEndpoint(via store.Tunnel, tag, detour string) (option.Endpoint, error) {
	if via.SourceIP != "" {
		return option.Endpoint{}, fmt.Errorf("a chained WARP exit cannot bind a local source address")
	}
	typ, body, err := tunnelOptions(via)
	if err != nil {
		return option.Endpoint{}, err
	}
	if typ != C.TypeWireGuard {
		return option.Endpoint{}, fmt.Errorf(
			"второе звено цепи — туннель %q типа %q, а им бывает только WireGuard-туннель WARP",
			via.Name, typ)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return option.Endpoint{}, fmt.Errorf("разбор конфига туннеля %q: %w", via.Name, err)
	}
	raw, err := json.Marshal(detour)
	if err != nil {
		return option.Endpoint{}, fmt.Errorf("тег первого звена цепи %q: %w", detour, err)
	}
	fields["detour"] = raw

	out, err := json.Marshal(fields)
	if err != nil {
		return option.Endpoint{}, fmt.Errorf("сборка второго звена цепи %q: %w", via.Name, err)
	}
	return option.Endpoint{Type: typ, Tag: tag, Options: json.RawMessage(out)}, nil
}

// tunnelOptions отдаёт протокол sing-box и тело конфига туннеля.
//
// Поля type и tag выбрасываются: их выставляет генератор, а совпадение ключей при
// слиянии объектов перебило бы наш тег чужим.
func tunnelOptions(t store.Tunnel) (string, json.RawMessage, error) {
	if t.Type == store.TunnelAmneziaWG {
		if _, err := awg.Decode(t); err != nil {
			return "", nil, err
		}
		port, password := awg.Handoff(t)
		body, err := json.Marshal(map[string]any{"server": "127.0.0.1", "server_port": port, "version": "5", "username": "gateway", "password": password})
		return C.TypeSOCKS, body, err
	}
	if len(t.Parsed) == 0 {
		return "", nil, fmt.Errorf("туннель %q не разобран: пустой parsed", t.Name)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(t.Parsed, &fields); err != nil {
		return "", nil, fmt.Errorf("разбор конфига туннеля %q: %w", t.Name, err)
	}

	typ, err := singboxType(t, fields)
	if err != nil {
		return "", nil, err
	}
	delete(fields, "type")
	delete(fields, "tag")
	if t.SourceIP != "" {
		for _, conflict := range []string{"detour", "bind_interface", "inet6_bind_address", "inet4_bind_address"} {
			if _, ok := fields[conflict]; ok {
				return "", nil, fmt.Errorf("source IPv4 conflicts with %s", conflict)
			}
		}
		if typ == C.TypeWireGuard {
			if _, ok := fields["listen_port"]; ok {
				return "", nil, fmt.Errorf("WireGuard fixed ListenPort conflicts with source IPv4 in this runtime")
			}
			fields["detour"], _ = json.Marshal("source-" + t.ID)
		} else {
			fields["inet4_bind_address"], _ = json.Marshal(t.SourceIP)
		}
	}

	body, err := json.Marshal(fields)
	if err != nil {
		return "", nil, fmt.Errorf("сборка конфига туннеля %q: %w", t.Name, err)
	}
	return typ, body, nil
}

// singboxType выбирает протокол sing-box по типу туннеля, а для raw — по полю
// type в конфиге, который пользователь вставил как есть.
func singboxType(t store.Tunnel, fields map[string]json.RawMessage) (string, error) {
	if t.Type != store.TunnelRaw {
		typ, ok := singboxTypes[t.Type]
		if !ok {
			return "", fmt.Errorf("туннель %q: неизвестный тип %q", t.Name, t.Type)
		}
		return typ, nil
	}
	rawType, ok := fields["type"]
	if !ok {
		return "", fmt.Errorf("туннель %q: в конфиге не задан type", t.Name)
	}
	var typ string
	if err := json.Unmarshal(rawType, &typ); err != nil {
		return "", fmt.Errorf("туннель %q: поле type не строка: %w", t.Name, err)
	}
	if typ == "" {
		return "", fmt.Errorf("туннель %q: в конфиге пустой type", t.Name)
	}
	return typ, nil
}
