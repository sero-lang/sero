// Package evaluator runs Phase 1 (macro expansion) and Phase 3 (runtime) of the
// sero pipeline, and hosts builtins and module loading.
//
//	Eval(node, env, module)          MacroExpand → typechecker.Check → evalRuntime
//	EvalExpanded(node, env, module)  evalRuntime only (input already expanded + checked)
//
// Phase 3 is lean: Phase 2 has already verified types, so plain function calls do
// no per-call type validation. Values are ast.Nodes; there is no object layer.
//
// evalRuntime handles special forms (switch on the head symbol; keep it in sync
// with typechecker/checker.go Check and macro_expand.go macroExpandRec) and
// passes everything else to Apply/applyForm, which handles calls to Fn, BuiltIn,
// ProtocolFn, PartialFn, keyword-first struct getters/setters ((:name user) /
// (:name user v)), and type construction (MyInt 1, User {...}).
//
// Modules: LoadModule loads every non-test .sr file (skipping *_test.sr) into one
// shared env (invoking any registered NativeModulePreloader first to inject
// module-private native primitives) and caches the result in moduleRegistery.
// Non-core imports search (1) the active script's symlink-resolved directory
// (ProcessContext.ScriptDir), (2) GetProjectRoot() (walking up from cwd to
// pkg.xdn), and (3) cwd. core/... imports always load from embedded core.FS so
// compiled binaries stay self-contained (while `go run`/`go test` automatically
// re-embed local core/*.sr). WithIsolatedModules runs a callback with a fresh
// temporary cache.
//
// Errors are *EvalError, printed as "Eval: L:C: msg\n". match panics when no
// clause matches.
//
// File map:
//
//	eval.go          EvalError, Eval, EvalExpanded, evalRuntime dispatch, do/if/list/vector/struct
//	env_freeze.go    EvalScript, EvalScriptWithTaskCtx, exprMutatesEnv (read-only frame freezing for modules, scripts, and pure call frames)
//	destructure.go   def, let, irrefutable deep destructuring at runtime
//	apply.go         Apply, applyForm, applyResolved, type construction
//	field_access.go  keyword-first struct field access (`(:k s)` get and `(:k s v)` immutable shallow copy-on-update)
//	eval_defs.go     anno, unwrap, fn, defn, defmacro, struct, type, enum, alias runtime definitions
//	module.go        GetProjectRoot, LoadModule, LoadModuleWithContext, RegisterNativeModulePreloader, RegisterEmbeddedModule, WithIsolatedModules, import
//	module_resolve.go ModuleContext, LoadProjectGraph, MakeModuleLoader, caller-scoped / relative / internal/ module resolution
//	quasiquote.go    evalSyntaxQuote (quasiquote lowering for lists, vectors, and structs)
//	match.go         matchPattern, evalMatch
//	macro_expand.go  Phase 1: MacroExpand, defmacro registration, macro application
//	macro_error.go   MultiEvalError, Phase 1 Result/MacroError unwrapping, span calculation, MacroError Eq/ToStr handlers
//	sandbox.go       Pure capability sandbox for LSP Phase 1 macro expansion & pure declaration loading
//	dispatch.go      applyFn (TCO trampoline) / applyBuiltIn / applyProtocolFn / applyCallable
//	task_ctx.go      TaskCtx, ErrTaskCancelled, EvalWithTaskCtx (per-task cancellation & shielding)
//	protocol.go      protocol and impl forms at runtime
//	dict.go          runtime witness dictionary evaluation (DictExpr, DictMethodExpr, BoundArgsExpr, BoundArgsFn)
//	selector.go      impl Type methods, *ast.ResolvedRef / *ast.PartialExpr O(1) dispatch, partial functions
//	builtin.go       LoadBuiltins: Eq Ord Hash ToStr hash_combine source_loc gensym and built-in methods
//	gensym.go        Gensym atomic unique lowercase symbol generator
//	eq.go            Go handlers for the built-in Eq protocol, MergeModuleProtocols, core preset isolation
//	ord.go           Go handlers for the built-in Ord protocol (`cmp` + defaulted `<`/`<=`/`>`/`>=`/`min`/`max`)
//	hash.go          Go handlers for the built-in Hash protocol (per-process random-seeded maphash) and `hash_combine`
//	tostr.go         Go handlers for the built-in ToStr protocol
//	list.go          Go handlers for built-in List methods (count, nth, first, rest, last, conj, peek, pop, concat, reverse, take, drop, to_vec, map, filter, reduce, each)
//	vec.go           Go handlers for built-in Vec methods (count, nth, assoc, conj, first, rest, last, peek, pop, concat, reverse, take, drop, subvec, to_list, map, filter, reduce, each, sort, sort_by)
//	map.go           Go handlers for built-in immutable Map methods & static methods (empty, from, get, has?, assoc, dissoc, entries, keys, values, count, merge)
//	str.go           Go handlers for built-in Str methods & static methods (count, starts_with?, includes?, blank?, split_lines, subs, join, index_of, parse_int, parse_float, from_codepoint, to_bytes, ...)
//	bytes.go         Go handlers for built-in Bytes methods & static methods (from_vec, count, nth, slice, concat, index_of, to_utf8, to_utf8_lossy) and Utf8Error.message
//	int.go           Go handlers for built-in Int methods (+, -, *, quot, rem, mod, <, <=, >, >=, abs, neg, to_float)
//	float.go         Go handlers for built-in Float methods (+, -, *, /, abs, neg, floor, ceil, round, nan?, inf?, to_int)
//	bool.go          Go handlers for built-in Bool methods (not)
//	symbol_keyword.go Go handlers for built-in Symbol and Keyword methods (name)
//	struct_methods.go Go handlers for built-in unnamed Struct methods (entries, count) and Struct constructor from pairs
//	option_result.go  Go handlers for built-in Option (some?, none?, unwrap_or, map, and_then, ok_or) and Result (ok?, error?, unwrap_or, map, and_then, map_err) methods
//	cmd.go           Native module preloader for core/cmd (concurrent OS-pipe __cmd_exec / __cmd_exec_stream primitives, Bytes stdio, pipefail + SIGPIPE handling)
//	conc_scope.go    Structured concurrency runtime (with_scope, with_scope_timeout, Scope.spawn/cancel, Task.await, with_finally, panic isolation & ExitSignal drain)
//	conc_chan.go     Safe non-panicking typed channel runtime (chan, Chan.send/recv/close, cancellation-aware sleep)
//	conc_atom.go     Lock-free atomic reference runtime (atom, Atom.deref/reset/swap via atomic.Pointer CAS)
//	conc_select.go   Cancellation-aware select runtime (on_recv, on_send, on_after, select_run via reflect.Select)
//	conc_preload.go  Native module preloader and type exports for core/conc
//	crypto.go        Native module preloader for core/crypto (__crypto_random_bytes, __crypto_sha256, __crypto_sha1, __crypto_hmac_sha256, __crypto_constant_time_eq)
//	fs.go            Native module preloader for core/fs (read_bytes, write_bytes, open, create, File Reader/Writer/Closer, stat, exists?)
//	http_bridge.go   Go HTTP body/client shims (__http_body_*, __http_client_*) and stream adapters for core/http
//	http_headers.go  Pure-Go immutable HTTP Headers implementation (zero-copy raw view + inline/map storage) and __http_headers_* shims
//	http_server.go   Native module preloader and Go net/http server bridge (__http_serve, __http_serve_listener, panic isolation, graceful TaskCtx shutdown)
//	io.go            Native module preloader for core/io (print, println, eprint, eprintln, __io_concat_bytes)
//	io_errors.go     Shared Go I/O & network error classifier mapping OS/net errors to core/io.IoError tags
//	json.go          Native module preloader for core/json (__json_parse_bytes, __json_quote_str, __json_stringify, __json_stringify_pretty)
//	json_parse.go    RFC 8259 byte scanner constructing untagged Sero JSON AST values with exact line/col ParseError reporting
//	net.go           Native module preloader for core/net (TcpListener, TcpConn, absolute deadlines, TaskCtx cancellation)
//	os.go            ProcessContext, ExitSignal, and native module preloader for core/os (args, env, on_signal, exit)
//	parse.go         Native module preloader for core/parser (__parser_parse)
//	time.go          Native module preloader for core/time (UTC Instant, monotonic Mono, Duration formatting/parsing)
//	tls.go           Native module preloader for core/tls (TlsListener, TlsConn, PEM-bytes TLS config, dial/wrap_client/listen)
package evaluator
