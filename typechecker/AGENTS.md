# `typechecker/` Agent Notes

Architecture & file map: see [doc.go](doc.go) (`go doc ./typechecker`).

## Rules & don'ts
- **Pure static phase:** `Check` must never mutate runtime `ast.Environment` state or execute runtime side effects.
- **Protocol cloning (`FromEnv` vs `FromEnvDirect`):** `FromEnv` snapshots bindings and clones `*ast.Protocol` instances so checking an `impl` cannot leak into the runtime env. Use `FromEnvDirect` only when sharing protocol tables intentionally (e.g., REPL staging).
- **3-switch sync:** changing any special form in `Checker.Check` (`checker.go`) usually requires matching updates in `evaluator/eval.go` (`evalRuntime`) and `evaluator/macro_expand.go` (`macroExpandRec`).
- **Coherence & overlap:** `impl` header validation and overlap detection live in `coherence.go` (`ParseImplHeader`, `dispatchTuplesOverlap`). Keep `impl` rollback (`restoreProtocol` / `SnapshotNominalTable`) intact when an `impl` fails mid-block.
- **Exact error strings:** tests assert `TypeError.Error()` (`TypeError: L:C: msg\n`) verbatim, including line/col via `nodeToken` / `argToken`.
- **Builtins in standalone tests:** `evaluator.LoadBuiltins` flows into `FromEnv` automatically, but standalone typechecker tests build their env in `newTestTypeEnv()` (`checker_test.go`) — register new builtins there if typechecker tests call them.

## Test map
- `checker_test.go` — core forms, calls, `anno`/`defn`, `if`, `let`, `match`, `newTestTypeEnv`, `checkCode`
- `alias_nominal_test.go` — `struct`, `type`, `alias`, `unwrap`, nominal isolation, recursive aliases
- `closure_test.go` — `fn` bidirectional inference & lexical capture
- `generics_test.go` — rank-1 generics, unification, `where` constraints
- `protocol_test.go`, `blanket_impl_test.go`, `eq_test.go` — `protocol`, `impl`, coherence, blanket impls, `Eq`/`=`
- `selector_test.go` — dot selectors, inherent `impl Type`, struct field access, module members
- `vec_methods_test.go` — built-in `Vec` type functions (`count`, `nth`, `assoc`, `conj`, ...) and `Empty.empty?`
- `location_test.go` — `line:col` diagnostic accuracy & custom start lines
