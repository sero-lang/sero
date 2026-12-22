package evaluator

import (
	"fmt"
	"net/http"
	"net/textproto"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

const inlineHeaderCap = 4

type httpHeaderEntry struct {
	key  string   // always lowercase
	vals []string // non-empty slice of values
}

// httpHeaders is a pure-Go, immutable, case-insensitive multi-valued HTTP header map
// with three internal representations:
//  1. raw != nil: zero-copy read-only view over a net/http http.Header (inbound requests/responses).
//  2. inline != nil (len <= inlineHeaderCap): flat slice of lowercase entries with zero Go map allocation.
//  3. entries != nil: owned immutable lowercase map[string][]string.
type httpHeaders struct {
	raw     http.Header
	inline  []httpHeaderEntry
	entries map[string][]string
}

var (
	emptyHTTPHeaders       = &httpHeaders{}
	emptyHTTPHeadersHandle = ast.NewHandleValue("HttpHeaders", emptyHTTPHeaders)
)

func newHTTPHeadersFromRaw(raw http.Header) *httpHeaders {
	if len(raw) == 0 {
		return emptyHTTPHeaders
	}
	return &httpHeaders{raw: raw}
}

func newHTTPHeadersHandle(raw http.Header) *ast.HandleValue {
	if len(raw) == 0 {
		return emptyHTTPHeadersHandle
	}
	return ast.NewHandleValue("HttpHeaders", &httpHeaders{raw: raw})
}

func canonicalHeaderKey(lowerKey string) string {
	switch lowerKey {
	case "content-type":
		return "Content-Type"
	case "content-length":
		return "Content-Length"
	case "cache-control":
		return "Cache-Control"
	case "location":
		return "Location"
	case "set-cookie":
		return "Set-Cookie"
	case "accept":
		return "Accept"
	case "authorization":
		return "Authorization"
	case "user-agent":
		return "User-Agent"
	case "etag":
		return "Etag"
	case "vary":
		return "Vary"
	default:
		return textproto.CanonicalMIMEHeaderKey(lowerKey)
	}
}

func (h *httpHeaders) IsEmpty() bool {
	if h == nil {
		return true
	}
	if h.raw != nil {
		for _, vs := range h.raw {
			if len(vs) > 0 {
				return false
			}
		}
		return true
	}
	if h.entries != nil {
		return len(h.entries) == 0
	}
	return len(h.inline) == 0
}

func (h *httpHeaders) Get(name string) (string, bool) {
	if h == nil {
		return "", false
	}
	if h.raw != nil {
		if vs := h.raw[textproto.CanonicalMIMEHeaderKey(name)]; len(vs) > 0 {
			return vs[0], true
		}
		// Fallback for non-canonical keys in raw http.Header.
		for k, vs := range h.raw {
			if len(vs) > 0 && strings.EqualFold(k, name) {
				return vs[0], true
			}
		}
		return "", false
	}
	key := strings.ToLower(name)
	if h.entries != nil {
		if vs := h.entries[key]; len(vs) > 0 {
			return vs[0], true
		}
		return "", false
	}
	for _, e := range h.inline {
		if e.key == key && len(e.vals) > 0 {
			return e.vals[0], true
		}
	}
	return "", false
}

func (h *httpHeaders) GetAll(name string) []string {
	if h == nil {
		return nil
	}
	if h.raw != nil {
		canon := textproto.CanonicalMIMEHeaderKey(name)
		// Fast path: check canonical key first; also collect any non-canonical duplicates if present.
		canonVals := h.raw[canon]
		var extra []string
		for k, vs := range h.raw {
			if k != canon && len(vs) > 0 && strings.EqualFold(k, name) {
				extra = append(extra, vs...)
			}
		}
		if len(extra) == 0 {
			return canonVals
		}
		out := make([]string, 0, len(canonVals)+len(extra))
		out = append(out, canonVals...)
		out = append(out, extra...)
		return out
	}
	key := strings.ToLower(name)
	if h.entries != nil {
		return h.entries[key]
	}
	for _, e := range h.inline {
		if e.key == key {
			return e.vals
		}
	}
	return nil
}

func (h *httpHeaders) Has(name string) bool {
	_, ok := h.Get(name)
	return ok
}

func (h *httpHeaders) cloneAsMap(extraCap int) map[string][]string {
	if h == nil {
		return make(map[string][]string, extraCap)
	}
	if h.entries != nil {
		out := make(map[string][]string, len(h.entries)+extraCap)
		for k, vs := range h.entries {
			out[k] = vs
		}
		return out
	}
	if h.raw != nil {
		// Sort raw keys first so merging multiple casings of the same key is deterministic.
		keys := make([]string, 0, len(h.raw))
		for k, vs := range h.raw {
			if len(vs) > 0 {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		out := make(map[string][]string, len(keys)+extraCap)
		for _, k := range keys {
			lk := strings.ToLower(k)
			vs := h.raw[k]
			if existing, exists := out[lk]; exists {
				merged := make([]string, len(existing)+len(vs))
				copy(merged, existing)
				copy(merged[len(existing):], vs)
				out[lk] = merged
			} else {
				cp := make([]string, len(vs))
				copy(cp, vs)
				out[lk] = cp
			}
		}
		return out
	}
	out := make(map[string][]string, len(h.inline)+extraCap)
	for _, e := range h.inline {
		out[e.key] = e.vals
	}
	return out
}

func (h *httpHeaders) Set(name, val string) *httpHeaders {
	key := strings.ToLower(name)
	if h == nil || (h.raw == nil && h.entries == nil) {
		var cur []httpHeaderEntry
		if h != nil {
			cur = h.inline
		}
		for i, e := range cur {
			if e.key == key {
				next := make([]httpHeaderEntry, len(cur))
				copy(next, cur)
				next[i] = httpHeaderEntry{key: key, vals: []string{val}}
				return &httpHeaders{inline: next}
			}
		}
		if len(cur) < inlineHeaderCap {
			next := make([]httpHeaderEntry, len(cur)+1)
			copy(next, cur)
			next[len(cur)] = httpHeaderEntry{key: key, vals: []string{val}}
			return &httpHeaders{inline: next}
		}
	}
	m := h.cloneAsMap(1)
	m[key] = []string{val}
	return &httpHeaders{entries: m}
}

func (h *httpHeaders) Add(name, val string) *httpHeaders {
	key := strings.ToLower(name)
	if h == nil || (h.raw == nil && h.entries == nil) {
		var cur []httpHeaderEntry
		if h != nil {
			cur = h.inline
		}
		for i, e := range cur {
			if e.key == key {
				next := make([]httpHeaderEntry, len(cur))
				copy(next, cur)
				vals := make([]string, len(e.vals)+1)
				copy(vals, e.vals)
				vals[len(e.vals)] = val
				next[i] = httpHeaderEntry{key: key, vals: vals}
				return &httpHeaders{inline: next}
			}
		}
		if len(cur) < inlineHeaderCap {
			next := make([]httpHeaderEntry, len(cur)+1)
			copy(next, cur)
			next[len(cur)] = httpHeaderEntry{key: key, vals: []string{val}}
			return &httpHeaders{inline: next}
		}
	}
	m := h.cloneAsMap(1)
	existing := m[key]
	vals := make([]string, len(existing)+1)
	copy(vals, existing)
	vals[len(existing)] = val
	m[key] = vals
	return &httpHeaders{entries: m}
}

func (h *httpHeaders) Remove(name string) *httpHeaders {
	if h == nil || !h.Has(name) {
		if h == nil {
			return emptyHTTPHeaders
		}
		return h
	}
	key := strings.ToLower(name)
	if h.raw == nil && h.entries == nil {
		if len(h.inline) == 1 {
			return emptyHTTPHeaders
		}
		next := make([]httpHeaderEntry, 0, len(h.inline)-1)
		for _, e := range h.inline {
			if e.key != key {
				next = append(next, e)
			}
		}
		return &httpHeaders{inline: next}
	}
	m := h.cloneAsMap(0)
	delete(m, key)
	if len(m) == 0 {
		return emptyHTTPHeaders
	}
	return &httpHeaders{entries: m}
}

func (h *httpHeaders) Entries() []httpHeaderEntry {
	if h == nil || h.IsEmpty() {
		return nil
	}
	if h.raw == nil && h.entries == nil {
		out := make([]httpHeaderEntry, len(h.inline))
		copy(out, h.inline)
		sort.Slice(out, func(i, j int) bool {
			return out[i].key < out[j].key
		})
		return out
	}
	m := h.entries
	if m == nil {
		m = h.cloneAsMap(0)
	}
	out := make([]httpHeaderEntry, 0, len(m))
	for k, vs := range m {
		if len(vs) > 0 {
			out = append(out, httpHeaderEntry{key: k, vals: vs})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].key < out[j].key
	})
	return out
}

func (h *httpHeaders) Equal(other *httpHeaders) bool {
	if h == other {
		return true
	}
	a := h.Entries()
	b := other.Entries()
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key != b[i].key || len(a[i].vals) != len(b[i].vals) {
			return false
		}
		for j := range a[i].vals {
			if a[i].vals[j] != b[i].vals[j] {
				return false
			}
		}
	}
	return true
}

func (h *httpHeaders) ToStr() string {
	entries := h.Entries()
	if len(entries) == 0 {
		return "(Headers Map{})"
	}
	var sb strings.Builder
	sb.WriteString("(Headers Map{")
	for i, e := range entries {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(e.key)
		sb.WriteString(" [ ")
		for j, v := range e.vals {
			if j > 0 {
				sb.WriteByte(' ')
			}
			sb.WriteString(v)
		}
		sb.WriteString(" ]")
	}
	sb.WriteString("})")
	return sb.String()
}

func (h *httpHeaders) WriteToHTTPHeader(dst http.Header) {
	if h == nil {
		return
	}
	if h.raw != nil {
		for k, vs := range h.raw {
			for _, v := range vs {
				dst.Add(k, v)
			}
		}
		return
	}
	if h.entries != nil {
		for k, vs := range h.entries {
			ck := canonicalHeaderKey(k)
			if existing := dst[ck]; len(existing) == 0 {
				cp := make([]string, len(vs))
				copy(cp, vs)
				dst[ck] = cp
			} else {
				dst[ck] = append(existing, vs...)
			}
		}
		return
	}
	for _, e := range h.inline {
		ck := canonicalHeaderKey(e.key)
		if existing := dst[ck]; len(existing) == 0 {
			cp := make([]string, len(e.vals))
			copy(cp, e.vals)
			dst[ck] = cp
		} else {
			dst[ck] = append(existing, e.vals...)
		}
	}
}

// --- Thin *ast.Node builtin adapters for core/http ---

func extractHTTPHeadersHandle(node ast.Node, fnName string) (*httpHeaders, error) {
	hv, ok := node.(*ast.HandleValue)
	if !ok {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: expected Headers handle, got %s", fnName, ast.DescribeValueType(node))}
	}
	hh, ok := hv.Handle.(*httpHeaders)
	if !ok || hh == nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: invalid Headers handle", fnName)}
	}
	return hh, nil
}

func applyHeadersHandleToHTTPHeader(dst http.Header, node ast.Node) error {
	hh, err := extractHTTPHeadersHandle(node, "http.Headers")
	if err != nil {
		return err
	}
	hh.WriteToHTTPHeader(dst)
	return nil
}

func httpHeadersEmptyBuiltin(_ []ast.Node, _ *ast.Environment) (ast.Node, error) {
	return emptyHTTPHeadersHandle, nil
}

func httpHeadersFromBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Headers.from: expected 1 argument, got %d", len(args))
	}
	vec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Headers.from: expected Vec of [Str Str] pairs, got %s", ast.DescribeValueType(args[0]))
	}
	if len(vec.Value) == 0 {
		return emptyHTTPHeadersHandle, nil
	}
	h := emptyHTTPHeaders
	for i, item := range vec.Value {
		pair, ok := item.(*ast.Vector)
		if !ok || len(pair.Value) != 2 {
			return nil, fmt.Errorf("Headers.from: element %d must be a [name val] pair", i)
		}
		k, ok1 := pair.Value[0].(*ast.String)
		v, ok2 := pair.Value[1].(*ast.String)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("Headers.from: pair elements must be Str")
		}
		h = h.Add(k.Value, v.Value)
	}
	return ast.NewHandleValue("HttpHeaders", h), nil
}

func httpHeadersIsEmptyBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.empty?")
	if err != nil {
		return nil, err
	}
	return boolNode(hh.IsEmpty()), nil
}

func httpHeadersGetBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.get")
	if err != nil {
		return nil, err
	}
	name, ok := args[1].(*ast.String)
	if !ok {
		return nil, fmt.Errorf("Headers.get: expected Str, got %s", ast.DescribeValueType(args[1]))
	}
	v, found := hh.Get(name.Value)
	if !found {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(strNode(v)), nil
}

func httpHeadersGetAllBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.get_all")
	if err != nil {
		return nil, err
	}
	name, ok := args[1].(*ast.String)
	if !ok {
		return nil, fmt.Errorf("Headers.get_all: expected Str, got %s", ast.DescribeValueType(args[1]))
	}
	vals := hh.GetAll(name.Value)
	tok := &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	items := make([]ast.Node, len(vals))
	for i, v := range vals {
		items[i] = strNode(v)
	}
	return &ast.Vector{
		Token: tok,
		Value: items,
		Type:  &ast.VecType{Token: tok, ElementType: ast.AStrType},
	}, nil
}

func httpHeadersHasBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.has?")
	if err != nil {
		return nil, err
	}
	name, ok := args[1].(*ast.String)
	if !ok {
		return nil, fmt.Errorf("Headers.has?: expected Str, got %s", ast.DescribeValueType(args[1]))
	}
	return boolNode(hh.Has(name.Value)), nil
}

func httpHeadersSetBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.set")
	if err != nil {
		return nil, err
	}
	name, ok1 := args[1].(*ast.String)
	val, ok2 := args[2].(*ast.String)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("Headers.set: expected Str name and Str value")
	}
	return ast.NewHandleValue("HttpHeaders", hh.Set(name.Value, val.Value)), nil
}

func httpHeadersAddBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.add")
	if err != nil {
		return nil, err
	}
	name, ok1 := args[1].(*ast.String)
	val, ok2 := args[2].(*ast.String)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("Headers.add: expected Str name and Str value")
	}
	return ast.NewHandleValue("HttpHeaders", hh.Add(name.Value, val.Value)), nil
}

func httpHeadersRemoveBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.remove")
	if err != nil {
		return nil, err
	}
	name, ok := args[1].(*ast.String)
	if !ok {
		return nil, fmt.Errorf("Headers.remove: expected Str, got %s", ast.DescribeValueType(args[1]))
	}
	next := hh.Remove(name.Value)
	if next == hh {
		return args[0], nil
	}
	if next == emptyHTTPHeaders {
		return emptyHTTPHeadersHandle, nil
	}
	return ast.NewHandleValue("HttpHeaders", next), nil
}

func httpHeadersEntriesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.entries")
	if err != nil {
		return nil, err
	}
	entries := hh.Entries()
	tok := &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	strVecType := &ast.VecType{Token: tok, ElementType: ast.AStrType}
	pairType := &ast.VecLiteralType{
		Token:       tok,
		ElementType: []ast.TypeAsserter{ast.AStrType, strVecType},
	}
	out := make([]ast.Node, len(entries))
	for i, e := range entries {
		vals := make([]ast.Node, len(e.vals))
		for j, v := range e.vals {
			vals[j] = strNode(v)
		}
		out[i] = &ast.Vector{
			Token: tok,
			Value: []ast.Node{
				strNode(e.key),
				&ast.Vector{Token: tok, Value: vals, Type: strVecType},
			},
			Type: pairType,
		}
	}
	return &ast.Vector{
		Token: tok,
		Value: out,
		Type:  &ast.VecType{Token: tok, ElementType: pairType},
	}, nil
}

func httpHeadersEqBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := extractHTTPHeadersHandle(args[0], "Headers.=")
	if err != nil {
		return nil, err
	}
	b, err := extractHTTPHeadersHandle(args[1], "Headers.=")
	if err != nil {
		return nil, err
	}
	return boolNode(a.Equal(b)), nil
}

func httpHeadersToStrBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	hh, err := extractHTTPHeadersHandle(args[0], "Headers.to_str")
	if err != nil {
		return nil, err
	}
	return strNode(hh.ToStr()), nil
}
