# `repl/` Agent Notes

Architecture & file map: see [doc.go](doc.go) (`go doc ./repl`).

## Rules & don'ts
- **Keep core strict:** top-level redefinition (`def`, `defn`, `type`, `struct`, `alias`, `protocol`, `impl`) lives solely in `redefine.go` (`evalStaged` → `commitStage`). Never add redefinition flags to `ast.Environment`, `typechecker/`, or `evaluator/`.
- **Flat session env & rollback:** failed inputs must leave `Session.Env` untouched; committed inputs must keep `Session.Env` a single flat frame and reparent committed closures onto the live frame (`reparentClosures`). Never mutate `core` module exports.
- **Display formatting stays here:** customize REPL output in `format.go` (`FormatValue`/`FormatResult`), never by changing `ast.Node.String()`.
- **Line numbering:** `Session.NextLine()` advances by physical input lines so `EvalInputAt` diagnostics match `[N] ` prompts. Keep `indent.go` aligned with lexer rules (`;`, `,`, 4-space indents).

## Testing without a TTY
- Create a `Session` with `NewSession()` and call `session.EvalInput(code, &buf)` or `session.EvalInputAt(code, startLine, &buf)` — no terminal required.
- `session_test.go` — end-to-end REPL session, formatting, auto-imported `core`
- `redefine_test.go` — staged top-level redefinition, rollback on errors, flat env
- `location_test.go`, `comment_test.go`, `eq_test.go`, `vec_test.go` — line numbers, `;` comments, `Eq`/`=`, `Vec` type functions & `Empty` isolation
- `buffer_test.go`, `indent_test.go`, `keys_test.go`, `history_test.go` — editor units (pure Go, no TTY)
