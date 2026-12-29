// Package typechecker implements Phase 2 of the sero pipeline: a static checker
// that runs after macro expansion (evaluator.MacroExpand) and before runtime
// evaluation. It maps names to static types and never executes side effects.
//
// Entry point:
//
//	typeEnv := typechecker.FromEnv(env)            // snapshot runtime env → TypeEnv
//	lowered, _, err := typechecker.New(loader).Check(node, typeEnv)
//
// FromEnv derives bindings from runtime values (builtins contribute their
// BuiltIn.Type signatures) and clones protocols so checking cannot mutate the
// runtime env; FromEnvDirect shares them.
//
// Check dispatches special forms by head symbol. Keep that switch in sync with
// evaluator/eval.go evalRuntime and evaluator/macro_expand.go macroExpandRec.
//
// It validates: anno/defn signatures and bodies, defmacro bodies (implicitly typed
// over Expr / (List Expr) -> Expr or (Result Expr (Vec MacroError))), fn (bidirectional parameter inference),
// struct/type/alias definitions, protocol/impl completeness and coherence
// (including blanket impls with where constraints), Elm-style rank-1 generics via
// unification, dot selectors (methods, static methods, protocol methods, module
// members, struct field access), match patterns with union narrowing, calls, and
// type construction. Via single-pass copy-on-write, it lowers dot selectors and
// immutable module exports into *ast.ResolvedRef and *ast.PartialExpr nodes for Phase 3.
//
// Errors are *TypeError, printed as "TypeError: L:C: msg\n"; tests compare these
// strings exactly.
//
// File map:
//
//	checker.go           Checker, New, Check dispatch, atoms, simple forms (do/if/import/defn/defmacro/anno/quote)
//	observer.go          CheckObserver interface, CollectErrors helpers, TypeEnv snapshots, and static module export for LSP
//	lower.go             copy-on-write AST rebuild helpers and *ast.ResolvedRef constructors
//	doc_form.go          `doc` special form checking, pending-doc attachment/dangling rules, struct field doc guards
//	destructure.go       def, let, irrefutable deep destructuring, struct match field resolution
//	call.go              function calls, argument checking, type & generic nominal construction
//	env.go               TypeError, Binding, TypeEnv (scopes, annos, protocols, nominal tables, constraints)
//	env_from_runtime.go  FromEnv / FromEnvDirect snapshot, BindingFromNode, runtime value type inference
//	type_expr.go         type expression evaluation, Fn types, where clauses, type-var grounding
//	type_defs.go         struct / type / alias definition headers and binding
//	enum.go              enum definition building, binding, and variant resolution
//	fn.go                fn and expected-type (bidirectional) checking
//	unify.go             InstantiateFnType, structural unification
//	generic_call.go      checkGenericCall (two-pass generic call unification & instantiation)
//	constraints.go       where-constraint verification, recursive discharge, output-var solving
//	subst.go             substitution map helpers & empty-container return resolution
//	coherence.go         impl header parsing and overlap (coherence) checks
//	protocol.go          protocol block checking, method anno parsing, and default protocol method checking
//	impl.go              impl Protocol checking, default method inheritance/override, and rollback
//	dict.go              Phase 2→3 witness dictionary lowering (static protocol methods, DictExpr/DictMethodExpr/BoundArgsExpr synthesis)
//	protocol_call.go     protocol method call resolution, cross-variant Eq/Ord, union dispatch expansion
//	selector.go          dot selectors (value, Type.fn, parameterized (Type Args...).fn, static methods), module members, partials
//	field_access.go      keyword-first struct field access (`(:field s)` get and `(:field s val)` immutable copy-on-update)
//	builtin_methods.go   built-in method tag resolution, method & static method instantiation
//	inherent_impl.go     inherent impl Type checking (`anno` + `defn`, methods & static methods) and signature instantiation
//	receiver_lookup.go   protocol method lookup & matching by receiver type
//	match.go             match patterns, union narrowing, and compile-time exhaustiveness checking
//	match_list.go        (list ...) destructuring, quoted atom/'() match patterns, and list length exhaustiveness
package typechecker
