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
// ProtocolFn, PartialFn, struct getters/setters (user :name / user :name v),
// and type construction (MyInt 1, User {...}).
//
// Modules: LoadModule loads every non-test .sr file (skipping *_test.sr) into one
// shared env (invoking any registered NativeModulePreloader first to inject
// module-private native primitives) and caches the result in moduleRegistery.
// Non-core imports search (1) the active script's symlink-resolved directory
// (ProcessContext.ScriptDir), (2) GetProjectRoot() (walking up from cwd to
// pkg.xdn), and (3) cwd. core/... imports check SERO_CORE_DIR / core/embed.go
// on disk first and fall back to embedded core/ sources. WithIsolatedModules runs a
// callback with a fresh temporary cache.
//
// Errors are *EvalError, printed as "Eval: L:C: msg\n". match panics when no
// clause matches.
//
// File map:
//
//	eval.go          EvalError, Eval, EvalExpanded, evalRuntime dispatch, do/if/list/vector/struct
//	destructure.go   let, local, irrefutable deep destructuring at runtime
//	apply.go         Apply, applyForm, applyResolved, struct field access, type construction
//	eval_defs.go     anno, unwrap, fn, defn, defmacro, struct, type, enum, alias runtime definitions
//	module.go        GetProjectRoot, LoadModule, LoadModuleWithContext, RegisterNativeModulePreloader, WithIsolatedModules, import
//	module_resolve.go ModuleContext, LoadProjectGraph, MakeModuleLoader, caller-scoped / relative / internal/ module resolution
//	quasiquote.go    evalSyntaxQuote (quasiquote lowering for lists, vectors, and structs)
//	match.go         matchPattern, evalMatch
//	macro_expand.go  Phase 1: MacroExpand, defmacro registration, macro application
//	dispatch.go      applyFn (TCO trampoline) / applyBuiltIn / applyProtocolFn / applyCallable
//	task_ctx.go      TaskCtx, ErrTaskCancelled, EvalWithTaskCtx (per-task cancellation & shielding)
//	protocol.go      protocol and impl forms at runtime
//	selector.go      dot selectors, type function impls, partial functions, ResolvedDots fast-path dispatch
//	builtin.go       LoadBuiltins: Eq ToStr = + source_loc gensym bytes and built-in methods
//	gensym.go        Gensym atomic unique lowercase symbol generator
//	eq.go            Go handlers for the built-in Eq protocol, MergeModuleProtocols, core preset isolation
//	tostr.go         Go handlers for the built-in ToStr protocol and core private __macro_error preloader
//	list.go          Go handlers for built-in List messages (count, nth, first, rest, last, conj, peek, pop, concat, reverse, take, drop, to_vec, map, filter, reduce, each)
//	vec.go           Go handlers for built-in Vec messages (count, nth, assoc, conj, first, rest, last, peek, pop, concat, reverse, take, drop, subvec, to_list, map, filter, reduce, each)
//	str.go           Go handlers for built-in Str messages (count, starts_with?, includes?, blank?, split_lines, subs, join, index_of, to_bytes, ...)
//	bytes.go         Go handlers for built-in Bytes messages (count, nth, slice, concat, index_of, to_utf8, to_utf8_lossy), bytes constructor, and Utf8Error.message
//	int.go           Go handlers for built-in Int messages (+, -, *, quot, rem, mod, <, <=, >, >=, abs, neg)
//	bool.go          Go handlers for built-in Bool messages (not)
//	symbol_keyword.go Go handlers for built-in Symbol and Keyword messages (name)
//	struct_methods.go Go handlers for built-in unnamed Struct messages (entries, count) and Struct constructor from pairs
//	option_result.go  Go handlers for built-in Option (some?, none?, unwrap_or, map, and_then, ok_or) and Result (ok?, error?, unwrap_or, map, and_then, map_err) messages
//	cmd.go           Native module preloader for core/cmd (concurrent OS-pipe __cmd_exec / __cmd_exec_stream primitives, Bytes stdio, pipefail + SIGPIPE handling)
//	conc_scope.go    Structured concurrency runtime (with_scope, with_scope_timeout, Scope.spawn/cancel, Task.await, with_finally)
//	conc_chan.go     Safe non-panicking typed channel runtime (chan, Chan.send/recv/close, cancellation-aware sleep)
//	conc_select.go   Cancellation-aware select runtime (on_recv, on_send, on_after, select_run via reflect.Select)
//	conc_preload.go  Native module preloader and type exports for core/conc
//	fs.go            Native module preloader for core/fs (__fs_read_file, __fs_exists)
//	io.go            Native module preloader for core/io (print, println, eprint, eprintln)
//	os.go            ProcessContext, ExitSignal, and native module preloader for core/os (args, env, exit)
//	parse.go         Native module preloader for core/parser (__parser_parse)
package evaluator
