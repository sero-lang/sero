# OpenCode / AI Agent Instructions

- do not automatically commit, leave commits to the user

## Commands
- **Run REPL**: `go run main.go`
- **Run Tests**: `go test ./...` 
  - *Note: Some tests in `lexer` and `evaluator` currently panic or fail. Do not assume a green CI baseline.*

## Architecture & Design Constraints
- **Lisp Paradigm**: "Lisp AST is combination of List, Symbol, Values. End of it. Lisp is a different language! Do not try to make it look like other langauges." (from `evaluator/eval.go`).
- **AST vs. Object**: Unlike typical interpreters (e.g., *Writing an Interpreter in Go*), `eval` works directly with AST nodes, not separate "object" wrappers, for simplicity.
- **Type System**:
  - Runtime associates variables with values; compile time associates variables with types.
  - Follow Elm lang for type design.
  - Type unions are preferred over OCaml-like enums.
- **Data Structures**: No structs or OOP. Use `maps` instead.
- **Syntax Quirks**: `\` is used to break a line into a new line. Use `snake_case` for both variables and types.
- **Module System**: Directory-based. Module resolution starts at the project root (e.g., `import core/int [add sub]`).

## Critical Context Files
- `note.txt`: This is the primary design document and source of truth for the language's ongoing decisions, rationale, and TODOs. **Always** review `note.txt` before proposing fundamental changes to the lexer, parser, or evaluator.
