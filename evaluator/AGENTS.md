# `evaluator/` Agent Notes

Architecture & file map: see [doc.go](doc.go) (`go doc ./evaluator`).

## Rules & don'ts
- **Keep Phase 1 / Phase 2 / Phase 3 separate:**
  - Macros expand only in `macro_expand.go` (`MacroExpand`).
  - Do **not** add per-call static type checks in Phase 3 (`dispatch.go` / `evalRuntime`); those belong in `typechecker/`.
  - `evalRuntime` handles special forms; `Apply` / `applyForm` handles calls, struct field access, and type construction.
- **3-switch sync:** changing any special form in `evalRuntime` (`eval.go`) requires checking `macroExpandRec` (`macro_expand.go`) and `typechecker/checker.go` (`Check`).
- **Keep error format stable:** `EvalError.Error()` (`Eval: L:C: msg\n`) is asserted verbatim by tests. `match` intentionally panics when no clause matches.
- **Module cache:** `LoadModule` caches modules in package-level `moduleRegistery`, shared across tests, and resolves paths via `ProcessContext.ScriptDir`, `GetProjectRoot()` (walks up from cwd to `pkg.xdn`), and cwd (`core/...` checks `SERO_CORE_DIR` / `core/embed.go` then embedded `core.FS`).

## Test helpers & test map
- Helpers in `test_helpers_test.go`: `mustLoadBuiltins(t, env)` (no core; includes prelude `Option`/`Result` and `Nil`) or `setupTestEnv(t)` (loads `core`: `cond`, `Empty` + `Empty` impls).
- `eval_test.go` — core forms, literals, `quote`, quasiquote, `if`, `def`, `do`, builtins
- `eval_anno_test.go` — `anno`, `defn`, signatures
- `eval_closure_test.go` — `fn`, lexical closures
- `eval_generics_test.go` — rank-1 generics & `where`
- `eval_protocol_test.go`, `eval_blanket_impl_test.go`, `eval_dispatch_test.go`, `eval_eq_test.go` — protocols, blanket impls, dispatch, `Eq`/`=`
- `eval_selector_test.go`, `eval_dot_resolution_test.go`, `eval_vec_test.go`, `eval_struct_test.go`, `eval_nominal_test.go`, `eval_type_symbols_test.go`, `eval_param_type_test.go`, `eval_map_test.go` — dot selectors, `*ast.ResolvedRef` / `*ast.PartialExpr` O(1) dispatch, `Vec` type functions, `struct`, `type`, `alias`, `unwrap`, parameterized types, `Map`
- `eval_match_test.go`, `eval_macro_test.go`, `eval_threading_test.go`, `eval_module_test.go`, `eval_comment_test.go`, `eval_continuation_test.go` — `match`, macros, `->`/`->>`, modules, comments, `,` continuation
- `special_forms_test.go` — drift guard asserting `evalRuntime`, `typechecker.Check`, and `macroExpandRec` stay in sync with `ast.SpecialForms`
