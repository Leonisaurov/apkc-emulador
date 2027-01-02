package main

import (
	"net/url"
	"strconv"
	"strings"
)

// atiendeURI models the immutable android.net.Uri value needed by intent and Navigation APIs.
func (m *maquinaDalvik) atiendeURI(ref *dexMethod, receptor any, vals []any) (any, bool, error) {
	if ref == nil {
		return nil, false, nil
	}
	proto := descDeProto(ref.proto)
	if ref.owner == "Landroid/net/Uri;" && ref.name == "decode" &&
		proto == "(Ljava/lang/String;)Ljava/lang/String;" && len(vals) == 1 {
		return cadenaObjeto(uriDecode(textoDe(vals[0]))), true, nil
	}
	if ref.owner == "Landroid/net/Uri;" && ref.name == "fromParts" && proto == "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)Landroid/net/Uri;" && len(vals) == 3 {
		scheme, part := textoDe(vals[0]), textoDe(vals[1])
		// Android's opaque URI construction; no host I/O.
		raw := scheme + ":" + url.PathEscape(part)
		if !esNuloDalvikRef(vals[2]) {
			raw += "#" + url.PathEscape(textoDe(vals[2]))
		}
		return &objetoDalvik{clase: ref.owner, campos: map[string]any{"uri.raw": raw}}, true, nil
	}
	if ref.owner == "Landroid/net/Uri;" && ref.name == "parse" &&
		proto == "(Ljava/lang/String;)Landroid/net/Uri;" && len(vals) == 1 {
		return &objetoDalvik{clase: ref.owner, campos: map[string]any{
			"uri.raw": textoDe(vals[0]),
		}}, true, nil
	}
	if ref.owner != "Landroid/net/Uri;" {
		return nil, false, nil
	}
	obj, ok := receptor.(*objetoDalvik)
	if !ok || obj == nil {
		return nil, false, nil
	}
	raw, _ := obj.campos["uri.raw"].(string)
	parts := partesDeUri(raw)
	switch ref.name {
	case "getQuery":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			if !parts.tieneQuery {
				return nil, true, nil
			}
			return cadenaObjeto(parts.query), true, nil
		}
	case "getFragment":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			if !parts.tieneFragment {
				return nil, true, nil
			}
			return cadenaObjeto(parts.fragment), true, nil
		}
	case "getPath":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			return cadenaObjeto(parts.path), true, nil
		}
	case "getScheme":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			if parts.scheme == "" {
				return nil, true, nil
			}
			return cadenaObjeto(parts.scheme), true, nil
		}
	case "getAuthority":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			if parts.authority == "" {
				return nil, true, nil
			}
			return cadenaObjeto(parts.authority), true, nil
		}
	case "getHost":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			if parts.host == "" {
				return nil, true, nil
			}
			return cadenaObjeto(parts.host), true, nil
		}
	case "getPort":
		if proto == "()I" && len(vals) == 0 {
			return int32(parts.port), true, nil
		}
	case "getQueryParameterNames":
		if proto == "()Ljava/util/Set;" && len(vals) == 0 {
			names := []any{}
			seen := map[string]bool{}
			for _, item := range queryParams(parts.query, parts.tieneQuery) {
				if seen[item.key] {
					continue
				}
				seen[item.key] = true
				names = append(names, cadenaObjeto(item.key))
			}
			return &objetoDalvik{clase: "Ljava/util/Set;", campos: map[string]any{}, conjunto: names}, true, nil
		}
	case "getQueryParameters":
		if proto == "(Ljava/lang/String;)Ljava/util/List;" && len(vals) == 1 {
			wanted := textoDe(vals[0])
			values := []any{}
			for _, item := range queryParams(parts.query, parts.tieneQuery) {
				if item.key == wanted {
					values = append(values, cadenaObjeto(item.value))
				}
			}
			return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: values}, true, nil
		}
	case "getQueryParameter":
		if proto == "(Ljava/lang/String;)Ljava/lang/String;" && len(vals) == 1 {
			wanted := textoDe(vals[0])
			for _, item := range queryParams(parts.query, parts.tieneQuery) {
				if item.key == wanted {
					return cadenaObjeto(item.value), true, nil
				}
			}
			return nil, true, nil
		}
	case "getPathSegments":
		if proto == "()Ljava/util/List;" && len(vals) == 0 {
			segments := []any{}
			for _, segment := range strings.Split(strings.Trim(parts.path, "/"), "/") {
				if segment != "" {
					segments = append(segments, cadenaObjeto(uriDecode(segment)))
				}
			}
			return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: segments}, true, nil
		}
	case "getLastPathSegment":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			segments := strings.Split(strings.Trim(parts.path, "/"), "/")
			if len(segments) == 0 || segments[len(segments)-1] == "" {
				return nil, true, nil
			}
			return cadenaObjeto(uriDecode(segments[len(segments)-1])), true, nil
		}
	case "isHierarchical":
		if proto == "()Z" && len(vals) == 0 {
			return boolAInt(parts.scheme == "" || parts.authority != "" || strings.HasPrefix(parts.path, "/")), true, nil
		}
	case "isRelative":
		if proto == "()Z" && len(vals) == 0 {
			return boolAInt(parts.scheme == ""), true, nil
		}
	case "toString":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			return cadenaObjeto(raw), true, nil
		}
	}
	return nil, false, nil
}

type partesUri struct {
	scheme, authority, host, path, query, fragment string
	port                                           int
	tieneQuery, tieneFragment                      bool
}

func partesDeUri(raw string) partesUri {
	p := partesUri{port: -1}
	main := raw
	if idx := strings.IndexByte(main, '#'); idx >= 0 {
		p.tieneFragment = true
		p.fragment = main[idx+1:]
		main = main[:idx]
	}
	if idx := strings.IndexByte(main, '?'); idx >= 0 {
		p.tieneQuery = true
		p.query = main[idx+1:]
		main = main[:idx]
	}
	if colon := strings.IndexByte(main, ':'); colon > 0 {
		if slash := strings.IndexByte(main, '/'); slash < 0 || colon < slash {
			p.scheme = main[:colon]
			main = main[colon+1:]
		}
	}
	if strings.HasPrefix(main, "//") {
		sinSlash := main[2:]
		fin := len(sinSlash)
		if slash := strings.IndexByte(sinSlash, '/'); slash >= 0 && slash < fin {
			fin = slash
		}
		p.authority = sinSlash[:fin]
		main = sinSlash[fin:]
		p.host, p.port = hostYPuerto(p.authority)
	}
	p.path = main
	return p
}

func hostYPuerto(authority string) (string, int) {
	a := authority
	if at := strings.LastIndexByte(a, '@'); at >= 0 {
		a = a[at+1:]
	}
	if strings.HasPrefix(a, "[") {
		if cierre := strings.IndexByte(a, ']'); cierre >= 0 {
			host := a[1:cierre]
			if len(a) > cierre+1 && a[cierre+1] == ':' {
				return host, parseUriPort(a[cierre+2:])
			}
			return host, -1
		}
	}
	if colon := strings.LastIndexByte(a, ':'); colon >= 0 && strings.Count(a, ":") == 1 {
		return a[:colon], parseUriPort(a[colon+1:])
	}
	return a, -1
}

func parseUriPort(value string) int {
	if value == "" {
		return -1
	}
	port, err := strconv.Atoi(value)
	if err != nil || port < 0 || port > 65535 {
		return -1
	}
	return port
}

type queryParam struct{ key, value string }

func queryParams(query string, exists bool) []queryParam {
	if !exists || query == "" {
		return nil
	}
	items := make([]queryParam, 0)
	for _, piece := range strings.Split(query, "&") {
		if piece == "" {
			continue
		}
		key, value, hasValue := strings.Cut(piece, "=")
		if !hasValue {
			value = ""
		}
		items = append(items, queryParam{key: uriDecode(key), value: uriDecode(value)})
	}
	return items
}

func uriDecode(value string) string {
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}
