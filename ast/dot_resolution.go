package ast

// DotResolutionKind classifies what a statically type-checked dot selector
// `(. target member)` resolves to in Phase 2.
type DotResolutionKind uint8

const (
	DotNominalFn DotResolutionKind = iota + 1
	DotBuiltinFn
	DotProtocolFn
)

// DotResolution caches Phase 2's static resolution of a dot selector `(. target member)`
// so Phase 3 skips environment/protocol scans and runtime ambiguity resolution.
type DotResolution struct {
	Kind             DotResolutionKind
	IsTypeTarget     bool       // true for `Type.fn` / `Proto.fn` / `mod/Type.fn`; false for `val.fn`
	IsZeroArgPartial bool       // true when `!IsTypeTarget` and partial application takes 0 remaining args
	Name             string     // member function name
	Host             MethodHost // live NominalDef/EnumDef for pre-existing `Type.fn` (nil if defined in same Eval pass)
	BuiltinTag       string     // e.g. "Int", "Str", "List", "Vec", "Option", "Result", "Scope", "Task", "Chan"
	LiveProto        *Protocol  // live runtime *Protocol (nil if defined in same Eval pass; resolved via ProtoName/BuiltinProto)
	ProtoName        string     // protocol name fallback when LiveProto == nil
	ProtoModuleKey   string     // canonical module key of protocol when LiveProto == nil
	BuiltinProto     string     // "Eq", "Ord", "Hash", or "ToStr" when protocol is a built-in protocol
	ExactKey         string     // non-empty when Phase 2 resolved a unique concrete ExactImpls key
	DispatchKey      string     // non-empty when Phase 2 resolved a unique concrete ByDispatchKey key
}

// Equal reports whether two DotResolutions represent the exact same static dispatch target.
func (r *DotResolution) Equal(o *DotResolution) bool {
	if r == o {
		return true
	}
	if r == nil || o == nil {
		return false
	}
	return r.Kind == o.Kind &&
		r.IsTypeTarget == o.IsTypeTarget &&
		r.IsZeroArgPartial == o.IsZeroArgPartial &&
		r.Name == o.Name &&
		r.Host == o.Host &&
		r.BuiltinTag == o.BuiltinTag &&
		r.LiveProto == o.LiveProto &&
		r.ProtoName == o.ProtoName &&
		r.ProtoModuleKey == o.ProtoModuleKey &&
		r.BuiltinProto == o.BuiltinProto &&
		r.ExactKey == o.ExactKey &&
		r.DispatchKey == o.DispatchKey
}

// DotResolutionTable maps expanded dot-selector AST nodes (`(. target member)`)
// to their Phase 2 static resolutions without mutating the AST.
// Shared AST nodes (e.g. from unhygienic macros duplicating a node into differently
// typed scopes) with divergent resolutions are cleared to nil so Phase 3 falls back
// to dynamic lookup.
type DotResolutionTable struct {
	Entries map[*List]*DotResolution
}

// Get returns the cached resolution for dotForm, or nil if absent or invalidated.
func (t *DotResolutionTable) Get(dotForm *List) *DotResolution {
	if t == nil || dotForm == nil || t.Entries == nil {
		return nil
	}
	return t.Entries[dotForm]
}

// Set records res for dotForm. If dotForm was already recorded with a different
// resolution (e.g. macro-duplicated AST pointer under shadowed types), it marks
// the entry nil so Phase 3 uses dynamic dispatch.
func (t *DotResolutionTable) Set(dotForm *List, res *DotResolution) {
	if t == nil || dotForm == nil || res == nil {
		return
	}
	if t.Entries == nil {
		t.Entries = make(map[*List]*DotResolution)
	}
	if existing, exists := t.Entries[dotForm]; exists {
		if existing == nil {
			return
		}
		if !existing.Equal(res) {
			t.Entries[dotForm] = nil
			return
		}
		return
	}
	t.Entries[dotForm] = res
}

// RemapLiveProtocols replaces staged protocol clone pointers with their live
// originals after REPL commit so committed closures always dispatch against
// live session protocols.
func (t *DotResolutionTable) RemapLiveProtocols(remap map[*Protocol]*Protocol) {
	if t == nil || len(t.Entries) == 0 || len(remap) == 0 {
		return
	}
	for _, res := range t.Entries {
		if res != nil && res.LiveProto != nil {
			if orig, ok := remap[res.LiveProto]; ok {
				res.LiveProto = orig
			}
		}
	}
}
