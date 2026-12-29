// Package ast defines sero's syntax tree, which is also its runtime value model and
// its type model: there is no separate object layer.
//
//   - Node (TokenLiteral, String, GetToken, SetType, GetType) is implemented by
//     every syntax node and runtime value. Values carry their type (SetType/GetType).
//   - TypeAsserter (AssertType, ConstructType, ZeroValue) is implemented by every
//     type. Type asserters are Nodes too, so types live in the Environment like
//     any other binding.
//
// Environment is the runtime scope chain: a single store per frame (values,
// functions, builtins, types, protocols, macros, modules; Set rejects
// redefinition in the same frame), a separate pending-annotation map for anno
// (SetAnno / PopAnno), and a protocol registry. NewEnvironment pre-registers the
// built-in type singletons from helpers.go. Module holds a module's Exports.
//
// Shared singletons (AIntType, AStrType, AListType, ExpType, ...) live
// in helpers.go. ConnectCircularReferences adds List/Vec/Struct to ExpType
// (Expr); it is sync.Once-guarded and called by NewEnvironment, the parser and
// LoadBuiltins.
//
// File map (one file per node type where possible):
//
//	ast.go                   Node and TypeAsserter interfaces
//	type_primitive.go        IntType, StrType, BoolType, NilType
//	type_struct.go           FieldType, StructType
//	type_collection.go       ListType, VecType, VecLiteralType, MapType
//	type_union.go            Union
//	type_fn.go               FnType, VariadicType
//	type_symbol.go           SymbolType, KeywordType
//	alias.go                 TypeAlias (`alias`, transparent, erased at runtime)
//	nominal.go               NominalDef / NominalType / NominalValue (`struct` and `type`)
//	enum.go                  EnumDef / EnumType / EnumValue / EnumConstructor / MethodHost (`enum`)
//	prelude_enums.go         built-in prelude Option (None/Some), Result (Ok/Error), and Ordering (Less/Equal/Greater) enums
//	option_result_methods.go built-in Option (`some?`, `none?`, `unwrap_or`, `map`, `and_then`, `ok_or`) and Result (`ok?`, `error?`, `unwrap_or`, `map`, `and_then`, `map_err`) methods
//	float.go                 built-in IEEE 754 Float (`float64`) value/type and canonical FormatFloat
//	float_methods.go         built-in Float inherent method signatures (`+`, `-`, `*`, `/`, `abs`, `neg`, `floor`, `ceil`, `round`, `nan?`, `inf?`, `to_int`)
//	bytes.go                 built-in immutable Bytes value/type and prelude Utf8Error struct
//	bytes_methods.go         built-in Bytes (`from_vec`, `count`, `nth`, `slice`, `concat`, `index_of`, `to_utf8`, `to_utf8_lossy`) and Utf8Error (`message`) method signatures
//	macro_error.go           built-in prelude MacroError struct (`{:msg Str :at Expr}`) for structured Phase 1 macro diagnostics
//	map.go                   built-in immutable hash-bucketed Map runtime value (`Buckets`, `Size`)
//	map_methods.go           built-in Map method & static method signatures (`empty`, `from`, `get`, `has?`, `assoc`, `dissoc`, `entries`, `keys`, `values`, `count`, `merge`)
//	conc.go                  built-in parameterized concurrency types (Scope, Task, Chan, Atom, SelectCase), runtime handles, and SendError/TimeoutError enums
//	conc_methods.go          built-in Scope (`spawn`, `cancel`), Task (`await`), Chan (`send`, `recv`, `close`), and Atom (`deref`, `reset`, `swap`) inherent method signatures
//	handle.go                module-private opaque native resource handle type (`__Handle`) backing File, TcpConn, TcpListener, TlsConn, TlsListener, HttpHeaders, HttpBody, and HttpClient
//	generics.go              TypeVar, TypeConstraint (`where`), substitution, type-var collection
//	error_type.go            internal ErrorType recovery sentinel (used only by LSP CollectErrors mode)
//	type_assign.go           IsAssignableTo, MatchesDispatchPattern, CombineTypes, MatchesValue
//	type_key.go              TypeName, TypeKey, runtime dispatch tags, specificity, ParseDefnParams
//	protocol.go              Protocol, ProtocolMethodSpec (incl. default methods), ProtocolImplRule (incl. blanket impls)
//	protocol_fn.go           ProtocolFn, ProtocolImpl, ProtocolNativeFn, runtime/static dispatch
//	protocol_fn_type.go      ProtocolFnType, FindDispatchIndices
//	type_fn_def.go           TypeFn (`impl Type` + `defn`, method or static method), PartialFn (`x.fn` partial values)
//	resolved_ref.go          ResolvedRef, PartialExpr, RemapResolvedProtocols (Phase 2→3 lowered AST nodes)
//	dict.go                  ProtocolDict, BoundArgsFn, DictExpr, DictMethodExpr, BoundArgsExpr (witness dictionary passing)
//	eq.go                    built-in Eq protocol signatures and impl rules
//	ord.go                   built-in Ord protocol signatures (`cmp` + defaulted `<`/`<=`/`>`/`>=`/`min`/`max`) and impl rules
//	hash.go                  built-in Hash protocol signatures (`hash`) and impl rules
//	tostr.go                 built-in ToStr protocol signatures and impl rules
//	list_methods.go          built-in List inherent method signatures (`count`, `nth`, `first`, `rest`, `last`, `conj`, `peek`, `pop`, `concat`, `reverse`, `take`, `drop`, `to_vec`, `map`, `filter`, `reduce`, `each`)
//	vec_methods.go           built-in Vec inherent method signatures (`count`, `nth`, `assoc`, `conj`, `first`, `rest`, `last`, `peek`, `pop`, `concat`, `reverse`, `take`, `drop`, `subvec`, `to_list`, `map`, `filter`, `reduce`, `each`, `sort`, `sort_by`)
//	str_methods.go           built-in Str method & static method signatures (`count`, `starts_with?`, `includes?`, `blank?`, `split_lines`, `subs`, `join`, `index_of`, `parse_int`, `parse_float`, `from_codepoint`, ...)
//	int_methods.go           built-in Int inherent method signatures (`+`, `-`, `*`, `quot`, `rem`, `mod`, `<`, `<=`, `>`, `>=`, `abs`, `neg`, `to_float`)
//	bool_methods.go          built-in Bool inherent method signatures (`not`)
//	symbol_keyword_methods.go built-in Symbol and Keyword inherent method signatures (`name`)
//	struct_methods.go        built-in unnamed Struct inherent method signatures (`entries`, `count`)
//	builtin.go               BuiltIn (Go-implemented functions)
//	builtin_docs.go          concise documentation strings for built-in types, protocols, and methods
//	fn.go macro.go           Fn (closures from defn/fn), Macro
//	env.go                   Environment, Module
//	helpers.go               type singletons, ConnectCircularReferences
//	special_forms.go         canonical SpecialForms and MacroExpandPassThroughForms lists
//	list.go vector.go struct.go symbol.go keyword.go string.go number.go
//	boolean.go nil.go quote.go unquote.go spread.go
//	                value / syntax nodes
//	do.go if.go let.go import.go
//	                unused legacy form nodes (forms are plain Lists dispatched by head symbol)
package ast
