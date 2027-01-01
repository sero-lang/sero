package evaluator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// DefaultSandboxMacroTimeout bounds a single macro invocation during LSP analysis.
const DefaultSandboxMacroTimeout = 250 * time.Millisecond

// ResolvedTarget describes the resolved target of an `import` path without
// loading or caching it in the global moduleRegistery.
type ResolvedTarget struct {
	CanonicalKey string
	PackageID    string
	DisplayName  string
	PreloadKey   string
	DiskDir      string
	EmbedDir     string
	IsCore       bool
}

// ResolveModuleTarget resolves rawPath using Sero's standard package/relative/core
// module resolution rules without performing I/O against the global registry.
func ResolveModuleTarget(rawPath string, caller ModuleContext) (*ResolvedTarget, error) {
	t, err := resolveModuleTarget(rawPath, caller)
	if err != nil {
		return nil, err
	}
	return &ResolvedTarget{
		CanonicalKey: t.CanonicalKey,
		PackageID:    t.PackageID,
		DisplayName:  t.DisplayName,
		PreloadKey:   t.PreloadKey,
		DiskDir:      t.DiskDir,
		EmbedDir:     t.EmbedDir,
		IsCore:       t.IsCore,
	}, nil
}

// SandboxOptions configures pure, capability-restricted Phase 1 macro expansion
// and declaration loading used by `sero lsp`.
type SandboxOptions struct {
	Ctx           context.Context
	Timeout       time.Duration
	CollectErrors bool
	LoadModule    func(rawPath string, caller ModuleContext) (*ast.Module, error)
	OnMacroRef    func(tok *tokens.Token, macro *ast.Macro, ownerMod *ast.Module)
}

func (o SandboxOptions) effectiveTimeout() time.Duration {
	if o.Timeout > 0 {
		return o.Timeout
	}
	return DefaultSandboxMacroTimeout
}

func makeBlockedBuiltin(name string, orig *ast.BuiltIn) *ast.BuiltIn {
	msg := fmt.Sprintf("I/O builtin %s is disabled during LSP macro expansion", name)
	return &ast.BuiltIn{
		Token: orig.Token,
		Type:  orig.Type,
		Doc:   orig.Doc,
		EnvEvalFn: func(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
			var tok *tokens.Token
			if len(args) > 0 && args[0] != nil {
				tok = args[0].GetToken()
			}
			return nil, &EvalError{Token: tok, ErrorMsg: msg}
		},
	}
}

func stubBuiltinMethodsMap(typeTag string, methods map[string]*ast.TypeFn) map[string]*ast.TypeFn {
	out := make(map[string]*ast.TypeFn, len(methods))
	for name, tf := range methods {
		clone := *tf
		if tf.BuiltIn != nil {
			clone.BuiltIn = makeBlockedBuiltin(typeTag+"."+name, tf.BuiltIn)
		}
		out[name] = &clone
	}
	return out
}

// LoadSandboxBuiltins loads all pure built-in types, protocols, and methods into env,
// while stubbing concurrency resource methods (`Scope`, `Task`, `Chan`, `Atom`) so
// macro expansion cannot spawn goroutines or block while preserving static types.
func LoadSandboxBuiltins(env *ast.Environment) error {
	ast.ConnectCircularReferences()

	eqProto := ast.NewBuiltinEqProtocol(builtinEqHandlers())
	env.Set("Eq", eqProto)
	env.RegisterProtocol(eqProto)
	toStrProto := ast.NewBuiltinToStrProtocol(builtinToStrHandlers())
	env.Set("ToStr", toStrProto)
	env.RegisterProtocol(toStrProto)
	ordProto := ast.NewBuiltinOrdProtocol(eqProto, builtinOrdHandlers())
	env.Set("Ord", ordProto)
	env.RegisterProtocol(ordProto)
	hashProto := ast.NewBuiltinHashProtocol(eqProto, builtinHashHandlers())
	env.Set("Hash", hashProto)
	env.RegisterProtocol(hashProto)

	env.RegisterBuiltinMethods("List", ast.NewBuiltinListMethods(builtinListHandlers()))
	env.RegisterBuiltinMethods("Vec", ast.NewBuiltinVecMethods(ordProto, builtinVecHandlers()))
	env.RegisterBuiltinMethods("Map", ast.NewBuiltinMapMethods(hashProto, builtinMapHandlers()))
	env.RegisterBuiltinMethods("Str", ast.NewBuiltinStrMethods(builtinStrHandlers()))
	env.RegisterBuiltinMethods("Bytes", ast.NewBuiltinBytesMethods(builtinBytesHandlers()))
	env.RegisterBuiltinMethods("Utf8Error", ast.NewBuiltinUtf8ErrorMethods(builtinUtf8ErrorHandlers()))
	env.RegisterBuiltinMethods("Int", ast.NewBuiltinIntMethods(builtinIntHandlers()))
	env.RegisterBuiltinMethods("Float", ast.NewBuiltinFloatMethods(builtinFloatHandlers()))
	env.RegisterBuiltinMethods("Bool", ast.NewBuiltinBoolMethods(builtinBoolHandlers()))
	env.RegisterBuiltinMethods("Symbol", ast.NewBuiltinSymbolMethods(builtinSymbolHandlers()))
	env.RegisterBuiltinMethods("Keyword", ast.NewBuiltinKeywordMethods(builtinKeywordHandlers()))
	env.RegisterBuiltinMethods("Struct", ast.NewBuiltinStructMethods(builtinStructHandlers()))
	env.RegisterBuiltinMethods("Option", ast.NewBuiltinOptionMethods(builtinOptionHandlers()))
	env.RegisterBuiltinMethods("Result", ast.NewBuiltinResultMethods(builtinResultHandlers()))

	// Concurrency methods keep exact static signatures, but runtime calls are blocked.
	env.RegisterBuiltinMethods("Scope", stubBuiltinMethodsMap("Scope", ast.NewBuiltinScopeMethods(builtinScopeHandlers())))
	env.RegisterBuiltinMethods("Task", stubBuiltinMethodsMap("Task", ast.NewBuiltinTaskMethods(builtinTaskHandlers())))
	env.RegisterBuiltinMethods("Chan", stubBuiltinMethodsMap("Chan", ast.NewBuiltinChanMethods(builtinChanHandlers())))
	env.RegisterBuiltinMethods("Atom", stubBuiltinMethodsMap("Atom", ast.NewBuiltinAtomMethods(builtinAtomHandlers())))

	env.Set("source_loc", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "source_loc"},
		EvalFn: SourceLoc,
		Doc:    "Returns `{:line Int :col Int}` for an AST node's source location.",
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.ExpType},
			ReturnType: sourceLocStructType(),
		},
	})
	env.Set("gensym", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "gensym"},
		EvalFn: Gensym,
		Doc:    "Generates a unique lowercase Symbol prefixed with the given string for hygienic macros.",
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: ast.ASymbolType,
		},
	})
	env.Set("hash_combine", &ast.BuiltIn{
		Token:     &tokens.Token{Type: "builtin", Literal: "hash_combine"},
		EnvEvalFn: hashCombineBuiltin,
		Doc:       "Mixes two Int hash values into a combined hash.",
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AIntType, ast.AIntType},
			ReturnType: ast.AIntType,
		},
	})
	env.FreezeBuiltins()
	return nil
}

// pureNativeModules lists native preloaders whose functions are 100% pure computation
// and safe to invoke during LSP macro expansion (e.g. core/json's __json_quote_str in derive).
var pureNativeModules = map[string]bool{
	"core/json":   true,
	"core/parser": true,
}

// pureNativeAllowlist lists individual pure builtins inside otherwise side-effecting modules.
var pureNativeAllowlist = map[string]map[string]bool{
	"core/io": {
		"__io_concat_bytes": true,
	},
	"core/crypto": {
		"__crypto_sha256":           true,
		"__crypto_sha1":             true,
		"__crypto_hmac_sha256":      true,
		"__crypto_constant_time_eq": true,
	},
}

// PreloadSandboxedNativeModule runs any registered native module preloader for
// moduleKey into modEnv, keeping all static types and signatures intact while
// replacing side-effecting native BuiltIns with capability-blocked stubs.
func PreloadSandboxedNativeModule(moduleKey string, modEnv *ast.Environment) error {
	moduleMu.RLock()
	preload := nativeModulePreloads[moduleKey]
	moduleMu.RUnlock()
	if preload == nil {
		return nil
	}
	before := modEnv.LocalStore()
	if err := preload(modEnv); err != nil {
		return err
	}
	if pureNativeModules[moduleKey] {
		return nil
	}
	allowed := pureNativeAllowlist[moduleKey]
	for name, node := range modEnv.LocalStore() {
		if _, existed := before[name]; existed {
			continue
		}
		if allowed != nil && allowed[name] {
			continue
		}
		if bi, ok := node.(*ast.BuiltIn); ok {
			modEnv.Unset(name)
			_, _ = modEnv.Set(name, makeBlockedBuiltin(moduleKey+"/"+name, bi))
		}
	}
	return nil
}

// AttachBuiltinModuleExports mirrors evaluator/module.go's special built-in re-exports
// for `core`, `core/io`, and `core/conc` on isolated LSP-loaded modules.
func AttachBuiltinModuleExports(canonicalKey string, module *ast.Module, modEnv *ast.Environment) {
	if module == nil {
		return
	}
	if canonicalKey == "core" {
		module.Exports["Option"] = ast.OptionDef
		module.Exports["None"] = ast.NoneValue()
		module.Exports["Some"] = ast.SomeConstructor()
		module.Exports["Result"] = ast.ResultDef
		module.Exports["Ok"] = ast.OkConstructor()
		module.Exports["Error"] = ast.ErrorConstructor()
		module.Exports["Utf8Error"] = ast.Utf8ErrorType()
		module.Exports["MacroError"] = ast.MacroErrorType()
	}
	if canonicalKey == "core/io" {
		attachCoreIOPrintExports(module, modEnv)
	}
	if canonicalKey == "core/conc" {
		attachCoreConcExports(module)
	}
}

// InstallCorePreludeIntoEnv mirrors LoadCorePrelude for an already-loaded `core` module.
func InstallCorePreludeIntoEnv(env *ast.Environment, coreMod *ast.Module) {
	if env == nil || coreMod == nil {
		return
	}
	MergeModuleProtocols(env, coreMod)
	for _, name := range CorePreludeNames {
		if exported, ok := coreMod.Exports[name]; ok {
			if _, exists := env.GetLocal(name); !exists {
				_, _ = env.Set(name, exported)
				if doc, hasDoc := coreMod.Docs[name]; hasDoc {
					env.SetBindingDoc(name, doc)
				}
			}
		}
	}
}

// MacroExpandSandboxed runs Phase 1 macro expansion inside an isolated capability
// sandbox (custom module loader, timeout + panic guard, optional error recovery).
func MacroExpandSandboxed(node ast.Node, env *ast.Environment, module *ast.Module, caller ModuleContext, opts SandboxOptions) (ast.Node, []*EvalError) {
	macroEnv := ast.ExtendEnvironment(env)
	var errs []*EvalError
	expanded := macroExpandSandboxedRec(node, macroEnv, module, caller, 0, nil, opts, &errs)
	return expanded, errs
}

func appendSandboxErr(errs *[]*EvalError, err error, fallbackTok *tokens.Token) {
	if err == nil {
		return
	}
	if me, ok := err.(*MultiEvalError); ok {
		for _, ee := range me.Errors {
			if ee == nil {
				continue
			}
			if ee.Token == nil || (ee.Token.Line == 0 && ee.Token.Col == 0) {
				ee.Token = fallbackTok
			}
			*errs = append(*errs, ee)
		}
		return
	}
	if ee, ok := err.(*EvalError); ok {
		if ee.Token == nil || (ee.Token.Line == 0 && ee.Token.Col == 0) {
			ee.Token = fallbackTok
		}
		*errs = append(*errs, ee)
		return
	}
	if te, ok := err.(*typechecker.TypeError); ok {
		tok := te.Token
		if tok == nil || (tok.Line == 0 && tok.Col == 0) {
			tok = fallbackTok
		}
		*errs = append(*errs, &EvalError{Token: tok, ErrorMsg: te.ErrorMsg})
		return
	}
	*errs = append(*errs, &EvalError{Token: fallbackTok, ErrorMsg: err.Error()})
}

func expandBodySeqSandboxedWithDoc(
	elems []ast.Node,
	env *ast.Environment,
	module *ast.Module,
	caller ModuleContext,
	depth int,
	initialDoc *ast.String,
	opts SandboxOptions,
	errs *[]*EvalError,
) ([]ast.Node, bool) {
	out := make([]ast.Node, len(elems))
	curDoc := initialDoc
	for i, elem := range elems {
		if docStr, isDoc := extractPendingDoc(elem); isDoc {
			curDoc = docStr
			out[i] = elem
			continue
		}
		if isAnnoForm(elem) {
			out[i] = elem
			continue
		}
		out[i] = macroExpandSandboxedRec(elem, env, module, caller, depth, curDoc, opts, errs)
		curDoc = nil
		if !opts.CollectErrors && len(*errs) > 0 {
			return nil, false
		}
	}
	return out, true
}

func macroExpandSandboxedRec(
	node ast.Node,
	env *ast.Environment,
	module *ast.Module,
	caller ModuleContext,
	depth int,
	pendingDoc *ast.String,
	opts SandboxOptions,
	errs *[]*EvalError,
) ast.Node {
	if node == nil {
		return nil
	}
	if depth > maxMacroExpandDepth {
		*errs = append(*errs, &EvalError{
			Token:    nodeToken(node, nil),
			ErrorMsg: fmt.Sprintf("macro expansion exceeded maximum depth (%d)", maxMacroExpandDepth),
		})
		return node
	}

	switch n := node.(type) {
	case *ast.Vector:
		if n == nil {
			return nil
		}
		elems := make([]ast.Node, len(n.Value))
		for i, elem := range n.Value {
			elems[i] = macroExpandSandboxedRec(elem, env, module, caller, depth, nil, opts, errs)
			if !opts.CollectErrors && len(*errs) > 0 {
				return n
			}
		}
		return &ast.Vector{Token: n.Token, Value: elems, Type: n.Type}

	case *ast.Struct:
		if n == nil {
			return nil
		}
		entries := make(map[string]*ast.StructField, len(n.Entries))
		for k, field := range n.Entries {
			expVal := macroExpandSandboxedRec(field.Value, env, module, caller, depth, nil, opts, errs)
			if !opts.CollectErrors && len(*errs) > 0 {
				return n
			}
			entries[k] = &ast.StructField{Key: field.Key, Value: expVal, Doc: field.Doc, DocToken: field.DocToken}
		}
		return &ast.Struct{Token: n.Token, Entries: entries, Type: n.Type}

	case *ast.List:
		if n == nil || len(n.Value) == 0 {
			return n
		}
		first := ast.Car(n)
		rest := ast.Cdr(n)

		if _, isQuote := first.(*ast.Quote); isQuote {
			return n
		}
		if sym, isSym := first.(*ast.Symbol); isSym {
			switch sym.TokenLiteral() {
			case "quote", "type", "struct", "enum", "alias", "anno":
				return n
			case "`":
				return n

			case "defmacro":
				macro, err := buildMacroNode(n, env)
				if err != nil {
					appendSandboxErr(errs, err, first.GetToken())
					return n
				}
				normArgs, _, err := ast.ParseDefnParams(macro.Args, nil)
				if err != nil {
					appendSandboxErr(errs, err, macro.Args.GetToken())
					return n
				}
				bodyExpandEnv := ast.ExtendEnvironment(env)
				for _, pName := range normArgs {
					_, _ = bodyExpandEnv.Set(pName, ast.NilValue())
				}
				expandedBodyElems, ok := expandBodySeqSandboxedWithDoc(n.Value[3:], bodyExpandEnv, module, caller, depth, nil, opts, errs)
				if !ok {
					return n
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0]
				vals[2] = rest.Value[1]
				copy(vals[3:], expandedBodyElems)
				macro.Body = ast.Cons(
					&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}},
					&ast.List{Token: n.Token, Value: expandedBodyElems, Type: ast.AListType},
				)
				env.Unset(macro.Name.String())
				_, _ = env.Set(macro.Name.String(), macro)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

			case "import":
				if len(rest.Value) >= 1 {
					if err := importMacrosSandboxed(rest, env, caller, opts); err != nil {
						// Defer import failure diagnostics to Phase 2 so LSP doesn't duplicate
						// the exact same missing-module error in both Phase 1 and Phase 2.
						_ = err
					}
				}
				return n

			case "do":
				expandedElems, ok := expandBodySeqSandboxedWithDoc(rest.Value, env, module, caller, depth, pendingDoc, opts, errs)
				if !ok {
					return n
				}
				vals := make([]ast.Node, 1+len(expandedElems))
				vals[0] = first
				copy(vals[1:], expandedElems)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

			case "def":
				if len(rest.Value) < 2 {
					return n
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0]
				for i := 1; i < len(rest.Value); i++ {
					vals[i+1] = macroExpandSandboxedRec(rest.Value[i], env, module, caller, depth, nil, opts, errs)
				}
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

			case "let":
				if len(rest.Value) < 2 {
					return n
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				if bindVec, ok := rest.Value[0].(*ast.Vector); ok {
					newElems := make([]ast.Node, len(bindVec.Value))
					for i, elem := range bindVec.Value {
						if i%2 == 0 {
							newElems[i] = elem
						} else {
							newElems[i] = macroExpandSandboxedRec(elem, env, module, caller, depth, nil, opts, errs)
						}
					}
					vals[1] = &ast.Vector{Token: bindVec.Token, Value: newElems, Type: bindVec.Type}
				} else {
					vals[1] = rest.Value[0]
				}
				bodyExpanded, ok := expandBodySeqSandboxedWithDoc(rest.Value[1:], env, module, caller, depth, nil, opts, errs)
				if !ok {
					return n
				}
				copy(vals[2:], bodyExpanded)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

			case "fn":
				if len(rest.Value) < 2 {
					return n
				}
				bodyExpanded, ok := expandBodySeqSandboxedWithDoc(rest.Value[1:], env, module, caller, depth, nil, opts, errs)
				if !ok {
					return n
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0]
				copy(vals[2:], bodyExpanded)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

			case "defn":
				if len(rest.Value) < 3 {
					return n
				}
				bodyExpanded, ok := expandBodySeqSandboxedWithDoc(rest.Value[2:], env, module, caller, depth, nil, opts, errs)
				if !ok {
					return n
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0]
				vals[2] = rest.Value[1]
				copy(vals[3:], bodyExpanded)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

			case ".":
				if len(rest.Value) != 2 {
					return n
				}
				targetExp := macroExpandSandboxedRec(rest.Value[0], env, module, caller, depth, nil, opts, errs)
				return &ast.List{
					Token: n.Token,
					Value: []ast.Node{first, targetExp, rest.Value[1]},
					Type:  n.Type,
				}

			case "impl", "protocol":
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				for i, item := range rest.Value {
					if clause, ok := item.(*ast.List); ok && len(clause.Value) >= 4 {
						if headSym, isHeadSym := ast.Car(clause).(*ast.Symbol); isHeadSym && headSym.Value == "defn" {
							bodyExpanded, ok := expandBodySeqSandboxedWithDoc(clause.Value[3:], env, module, caller, depth, nil, opts, errs)
							if !ok {
								return n
							}
							cVals := make([]ast.Node, len(clause.Value))
							cVals[0] = clause.Value[0]
							cVals[1] = clause.Value[1]
							cVals[2] = clause.Value[2]
							copy(cVals[3:], bodyExpanded)
							vals[i+1] = &ast.List{Token: clause.Token, Value: cVals, Type: clause.Type}
							continue
						}
					}
					vals[i+1] = item
				}
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

			case "match":
				if len(rest.Value) < 2 {
					return n
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = macroExpandSandboxedRec(rest.Value[0], env, module, caller, depth, nil, opts, errs)
				for i := 1; i < len(rest.Value); i++ {
					clauseList, ok := rest.Value[i].(*ast.List)
					if !ok || len(clauseList.Value) < 2 {
						vals[i+1] = rest.Value[i]
						continue
					}
					bodyExpanded, ok := expandBodySeqSandboxedWithDoc(clauseList.Value[1:], env, module, caller, depth, nil, opts, errs)
					if !ok {
						return n
					}
					cVals := make([]ast.Node, len(clauseList.Value))
					cVals[0] = clauseList.Value[0]
					copy(cVals[1:], bodyExpanded)
					vals[i+1] = &ast.List{Token: clauseList.Token, Value: cVals, Type: clauseList.Type}
				}
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}
			}

			// Resolve macro call (plain or `mod/macro`).
			if bound, ownerMod, exists := resolveMacroWithOwner(sym, env); exists {
				if macro, isMacro := bound.(*ast.Macro); isMacro {
					if opts.OnMacroRef != nil {
						opts.OnMacroRef(sym.GetToken(), macro, ownerMod)
					}
					expanded, err := expandMacroOnceSandboxed(macro, n, rest, sym.GetToken(), env, caller, pendingDoc, opts)
					if err != nil {
						appendSandboxErr(errs, err, sym.GetToken())
						return n
					}
					recEnv := env
					macroName := macro.Name.String()
					if sym.Value != macroName {
						if _, already := env.Get(macroName); !already {
							recEnv = ast.ExtendEnvironment(env)
							_, _ = recEnv.Set(macroName, macro)
						}
					}
					return macroExpandSandboxedRec(expanded, recEnv, module, caller, depth+1, pendingDoc, opts, errs)
				}
			}
		}

		if n.Token.Type == tokens.INDENT && len(n.Value) == 1 {
			exp := macroExpandSandboxedRec(n.Value[0], env, module, caller, depth, pendingDoc, opts, errs)
			return &ast.List{Token: n.Token, Value: []ast.Node{exp}, Type: n.Type}
		}

		vals := make([]ast.Node, len(n.Value))
		for i, elem := range n.Value {
			vals[i] = macroExpandSandboxedRec(elem, env, module, caller, depth, nil, opts, errs)
			if !opts.CollectErrors && len(*errs) > 0 {
				return n
			}
		}
		return &ast.List{Token: n.Token, Value: vals, Type: n.Type}

	default:
		return node
	}
}

func resolveMacroWithOwner(sym *ast.Symbol, env *ast.Environment) (ast.Node, *ast.Module, bool) {
	if modName, member, ok := strings.Cut(sym.Value, "/"); ok && modName != "" && member != "" {
		modNode, exists := env.Get(modName)
		if !exists {
			return nil, nil, false
		}
		mod, isMod := modNode.(*ast.Module)
		if !isMod {
			return nil, nil, false
		}
		exp, ok := mod.Exports[member]
		return exp, mod, ok
	}
	bound, exists := env.Get(sym.Value)
	return bound, nil, exists
}

func importMacrosSandboxed(rest *ast.List, env *ast.Environment, caller ModuleContext, opts SandboxOptions) error {
	imp, _, err := ast.ParseImportForm(rest)
	if err != nil {
		return nil
	}
	loader := opts.LoadModule
	if loader == nil {
		loader = LoadModuleWithContext
	}
	mod, err := loader(imp.RawPath, caller)
	if err != nil {
		return &EvalError{Token: imp.PathNode.GetToken(), ErrorMsg: err.Error()}
	}
	if bindName := imp.BindingName(); bindName != "" {
		env.Unset(bindName)
		_, _ = env.Set(bindName, mod)
		return nil
	}
	for _, sym := range imp.Selective {
		name := sym.Value
		if exported, exists := mod.Exports[name]; exists {
			if _, isMacro := exported.(*ast.Macro); isMacro {
				env.Unset(name)
				_, _ = env.Set(name, exported)
			}
		}
	}
	return nil
}

func expandMacroOnceSandboxed(
	macro *ast.Macro,
	callForm *ast.List,
	params *ast.List,
	callTok *tokens.Token,
	env *ast.Environment,
	caller ModuleContext,
	pendingDoc *ast.String,
	opts SandboxOptions,
) (res ast.Node, retErr error) {
	errTok := callTok
	if errTok == nil || (errTok.Line == 0 && errTok.Col == 0) {
		errTok = macro.GetToken()
	}

	defer func() {
		if r := recover(); r != nil {
			res = nil
			retErr = &EvalError{
				Token:    errTok,
				ErrorMsg: fmt.Sprintf("macro %s panicked during LSP expansion: %v", macro.Name.String(), r),
			}
		}
	}()

	args, ok := macro.Args.(*ast.Vector)
	if !ok {
		return nil, &EvalError{
			Token:    errTok,
			ErrorMsg: fmt.Sprintf("macro %s has invalid parameter list", macro.Name.String()),
		}
	}
	normArgs, hasSpread, err := ast.ParseDefnParams(args, nil)
	if err != nil {
		return nil, &EvalError{Token: errTok, ErrorMsg: err.Error()}
	}
	minArgs := len(normArgs)
	if hasSpread {
		minArgs--
	}
	if len(params.Value) < minArgs || (!hasSpread && len(params.Value) != minArgs) {
		return nil, &EvalError{
			Token:    errTok,
			ErrorMsg: fmt.Sprintf("macro %s: expected %d argument(s), got %d", macro.Name.String(), minArgs, len(params.Value)),
		}
	}

	parentEnv := macro.Env
	if parentEnv == nil {
		parentEnv = env
	}
	if !macro.Lowered {
		typeEnv := typechecker.FromEnv(parentEnv)
		var modLoader typechecker.ModuleLoader
		if opts.LoadModule != nil {
			modLoader = func(rawPath string) (*ast.Module, error) {
				return opts.LoadModule(rawPath, caller)
			}
		} else {
			modLoader = MakeModuleLoader(caller)
		}
		checker := typechecker.New(modLoader)
		checker.CurrentPackageID = caller.CurrentPkg
		loweredBody, checkErr := checker.CheckMacroBody(macro.GetToken(), macro.Name.String(), macro.Args, macro.Body, typeEnv)
		if checkErr != nil {
			return nil, checkErr
		}
		macro.Body = loweredBody
		macro.Lowered = true
	}

	macroCallEnv := ast.ExtendEnvironment(parentEnv)
	bindEvaluatedArgs(macroCallEnv, normArgs, hasSpread, params.Value)
	if callForm != nil {
		_, _ = macroCallEnv.Set("&form", callForm)
	}
	var docVal ast.Node = ast.NoneValue()
	if pendingDoc != nil {
		docVal = ast.SomeValue(pendingDoc)
	}
	_, _ = macroCallEnv.Set("&doc", docVal)

	tc := NewTaskCtxWithTimeout(opts.Ctx, opts.effectiveTimeout())
	defer tc.Release()

	res, err = evalRuntime(macro.Body, macroCallEnv, nil, tc, false)
	if err != nil {
		if err == ErrTaskCancelled {
			return nil, &EvalError{
				Token:    errTok,
				ErrorMsg: fmt.Sprintf("macro %s timed out during LSP expansion (%s)", macro.Name.String(), opts.effectiveTimeout()),
			}
		}
		if evalErr, ok := err.(*EvalError); ok && (evalErr.Token == nil || (evalErr.Token.Line == 0 && evalErr.Token.Col == 0)) {
			evalErr.Token = errTok
		}
		return nil, err
	}
	return unwrapMacroResult(macro.Name.String(), res, errTok)
}

// IsTriviallyPureLiteral reports whether node is a side-effect-free constant
// literal (Int, Float, Str, Bool, Nil, Keyword, quoted form, or Vec/Struct/List
// containing only trivially pure literals) safe to evaluate in the LSP macro env.
func IsTriviallyPureLiteral(node ast.Node) bool {
	if node == nil {
		return true
	}
	switch n := node.(type) {
	case *ast.Number, *ast.Float, *ast.String, *ast.Bytes, *ast.Boolean, *ast.Nil, *ast.Keyword:
		return true
	case *ast.Vector:
		if n == nil {
			return false
		}
		for _, el := range n.Value {
			if !IsTriviallyPureLiteral(el) {
				return false
			}
		}
		return true
	case *ast.Struct:
		if n == nil {
			return false
		}
		for _, f := range n.Entries {
			if !IsTriviallyPureLiteral(f.Value) {
				return false
			}
		}
		return true
	case *ast.List:
		if n == nil || len(n.Value) == 0 {
			return true
		}
		if _, isQuote := n.Value[0].(*ast.Quote); isQuote {
			return true
		}
		if sym, ok := n.Value[0].(*ast.Symbol); ok {
			if sym.Value == "quote" {
				return true
			}
			if sym.Value == "list" {
				for _, el := range n.Value[1:] {
					if !IsTriviallyPureLiteral(el) {
						return false
					}
				}
				return true
			}
		}
		return false
	default:
		return false
	}
}

// EvalCoreSandboxed evaluates an already-expanded, Phase-2-lowered core stdlib AST
// inside an isolated sandbox environment (I/O natives stubbed, custom module loader,
// TaskCtx timeout). Used exclusively for `core/*` stdlib modules so macros like
// `derive`, `cond`, `->`, `json/__derive_ToJson`, and `cmd/$` work inside `sero lsp`.
func EvalCoreSandboxed(node ast.Node, env *ast.Environment, module *ast.Module, caller ModuleContext, opts SandboxOptions) error {
	return evalCoreFormSandboxed(node, env, module, caller, opts)
}

func evalCoreFormSandboxed(node ast.Node, env *ast.Environment, module *ast.Module, caller ModuleContext, opts SandboxOptions) error {
	form, ok := node.(*ast.List)
	if !ok || len(form.Value) == 0 {
		return nil
	}
	if sym, ok := form.Value[0].(*ast.Symbol); ok {
		switch sym.Value {
		case "do":
			for _, elem := range form.Value[1:] {
				if err := evalCoreFormSandboxed(elem, env, module, caller, opts); err != nil {
					return err
				}
			}
			return nil
		case "import":
			return evalImportSandboxed(&ast.List{Value: form.Value[1:], Type: ast.AListType}, env, caller, opts)
		}
	}
	tc := NewTaskCtxWithTimeout(opts.Ctx, 2*time.Second)
	defer tc.Release()
	_, err := evalRuntime(node, env, module, tc, false)
	return err
}

// EvalPureDeclarations registers top-level pure declarations (`defmacro`, `defn`
// closures, `anno`, `doc`, `struct`, `type`, `enum`, `alias`, `protocol`, `impl`,
// `import`, plus trivially pure literal `def` constants) into env & module without
// ever executing arbitrary user expressions or non-literal `def` initializers.
func EvalPureDeclarations(node ast.Node, env *ast.Environment, module *ast.Module, caller ModuleContext, opts SandboxOptions) {
	form, ok := node.(*ast.List)
	if !ok || form == nil || len(form.Value) == 0 {
		return
	}
	first := form.Value[0]
	args := form.Value[1:]
	sym, isSym := first.(*ast.Symbol)
	if !isSym {
		return
	}
	argList := &ast.List{Token: form.Token, Value: args, Type: ast.AListType}
	switch sym.Value {
	case "do":
		for _, elem := range args {
			EvalPureDeclarations(elem, env, module, caller, opts)
		}
	case "doc":
		_, _ = evalDoc(first, args, env)
	case "anno":
		_, _ = evalAnno(first, argList, env)
	case "struct":
		_, _ = evalStructDef(first, argList, env, module)
	case "type":
		_, _ = evalType(first, argList, env, module)
	case "enum":
		_, _ = evalEnum(first, argList, env, module)
	case "alias":
		_, _ = evalAlias(first, argList, env, module)
	case "protocol":
		_, _ = evalProtocol(first, argList, env, module)
	case "impl":
		_, _ = evalImpl(first, argList, env, module)
	case "defn":
		_, _ = evalDefn(first, argList, env, module)
	case "defmacro":
		_, _ = evalDefMacro(form, env, module)
	case "import":
		_ = evalImportSandboxed(argList, env, caller, opts)
	case "def":
		// Evaluate trivially pure literal constants (Int/Float/Str/Bool/Nil/Keyword/
		// quoted/literal Vec/Struct/List) so macros referencing module constants work.
		// Non-literal initializers are skipped completely; Phase 2 supplies their static types.
		if len(args) == 2 && IsTriviallyPureLiteral(args[1]) {
			_, _ = evalDef(args, env, module, nil)
		} else {
			env.ClearPendingDoc()
		}
	default:
		env.ClearPendingDoc()
	}
}

func evalImportSandboxed(l *ast.List, env *ast.Environment, caller ModuleContext, opts SandboxOptions) error {
	imp, errTok, err := ast.ParseImportForm(l)
	if err != nil {
		return &EvalError{Token: errTok, ErrorMsg: err.Error()}
	}
	loader := opts.LoadModule
	if loader == nil {
		loader = LoadModuleWithContext
	}
	mod, err := loader(imp.RawPath, caller)
	if err != nil {
		return err
	}
	MergeModuleProtocols(env, mod)
	if bindName := imp.BindingName(); bindName != "" {
		env.Unset(bindName)
		_, _ = env.Set(bindName, mod)
		return nil
	}
	for _, sym := range imp.Selective {
		variableName := sym.Value
		exported, exists := mod.Exports[variableName]
		if !exists {
			continue
		}
		if p, isProto := exported.(*ast.Protocol); isProto {
			exported = ensureLocalRuntimeProtocol(env, p)
		}
		env.Unset(variableName)
		_, _ = env.Set(variableName, exported)
		if doc, hasDoc := mod.Docs[variableName]; hasDoc {
			env.SetBindingDoc(variableName, doc)
		}
	}
	return nil
}
