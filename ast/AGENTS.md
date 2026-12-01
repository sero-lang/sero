# `ast/` Agent Notes

Architecture & file map: see [doc.go](doc.go) (`go doc ./ast`).

## Rules & don'ts
- **AST = runtime value = type:** there is no separate object layer. Keep one node/feature per file.
- **New value node checklist:** implement `Node` (`TokenLiteral`, `String`, `GetToken`, `SetType`, `GetType`) in its own file; update `type_assign.go` (`MatchesValue`, `DescribeValueType`) and `type_key.go` (`RuntimeTypeTag`) if it participates in dispatch or type checks.
- **New `TypeAsserter` checklist:** implement `Node` + `TypeAsserter` (`AssertType`, `ConstructType`, `ZeroValue`); add singleton in `helpers.go` and register in `NewEnvironment` (`env.go`); update `type_assign.go` (`IsAssignableTo`, `MatchesValue`), `type_key.go` (`TypeName`, `TypeKey`, `ExactTagForType`, `TypeSpecificity`), and — if parameterized — `generics.go` (`SubstituteType`, `CollectTypeVarsInto`).
- **Cycle safety:** `ExpType` (`Expr`) and recursive `alias` unions are cyclic graphs. Every recursive walker (`TypeName`, `TypeKey`, `IsAssignableTo`, `SubstituteType`, `CollectTypeVarsInto`) must track visited pointers.
- **Circular init:** `ConnectCircularReferences()` is `sync.Once`-guarded and wires `List`/`Vec`/`Struct` into `ExpType`; call it in standalone `ast` tests that inspect `ExpType`.
- **Printing contract:** `Node.String()` is asserted directly by evaluator tests (e.g., lists print as `( a b c )`). Do **not** alter formatting for REPL niceties — put display formatting in `repl/format.go` instead.
- **No redefinition:** `Environment.Set` rejects redefining a symbol in the same frame; keep it strict (REPL redefinition is handled in `repl/redefine.go`).

## Tests
- `type_test.go` — `TypeKey`, cycle safety, assignability, specificity, `MatchesValue`, `ParseDefnParams`.
