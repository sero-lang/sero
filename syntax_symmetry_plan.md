# Syntax Symmetry Analysis & Roadmap

This document tracks the structural syntax symmetry audit of `lm` and the phased plan to address each area incrementally across separate tasks.

## Core Design Philosophy (Locked In)

- **Clean up parentheses `()`**: The aim of `lm` is for code to read cleanly like Python or Ruby — top-level expressions omit outer parens (`+ 1 2`, not `(+ 1 2)`).
- **Every indent level (`0, 1, 2, ...`) is a list `(...)`**: Indentation maps mechanically to lists (`quote\n\t1` intentionally parses as `(quote (1))` -> `( 1 )`).
- **Values evaluate to themselves**: A single value at an indent level (e.g., `u` inside `defn id [u]\n\tu`) parses as `(u)` and resolves to `u`.
- **AST is the runtime value**: No separate object layer; macros operate directly on plain AST lists.

### Strong Foundations to Preserve
- Shape-matching type & value literals (`[Int Str]` mirrors `[1 "a"]`, `{:name Str}` mirrors `{:name "a"}`).
- Uniform parameter vectors (`[...]`) across `defn`, `defmacro`, `typefn`, `anno`, and `Fn`.
- Constructor / pattern pairing (`(UserId 123)` pairs with `(UserId n)` in `match`).

---

## Status Tracker

| Area | Severity | Status | Summary |
|---|---|---|---|
| **Break 5 (Q4): `anno` for function annotations** | High | **Done** | Replaced `type name (Fn ...)` before `defn` with `anno name [Args] Ret` / `anno name TypeExpr` in a dedicated `Environment` annotation store. |
| **Break 5 (Q5): Unified built-in type symbols** | High | **Done** | Lex `Int`/`Str`/`Bool`/`Nil` as plain `SYMBOL`s, added `KeywordType`, pre-registered built-in types in `ast.NewEnvironment()`. |
| **Break 1 (Q1): Enforce indent & self-eval axiom in `Eval`/`Apply` + lexer indent reset** | Critical | **Planned (Next)** | Evaluate head `*ast.List`/`*ast.Vector`/`*ast.Struct` in `Eval`; make 0-arg `Struct`/`Vector`/`TypeAsserter` self-evaluate in `Apply`; reset `lexer.indentLevel` at col 1; handle `\t \n` and `\r`. |
| **Break 2 (Q2): Quasiquote (`\``), quote (`'`), unquote (`~`, `~..`) & macro double-eval** | Critical | **Planned (Open Q2)** | Fix line-start `` `(...) `` double-wrapping + duplicate `Eval` in `expandMacro`; decide full datum/vector/struct traversal & wrapped `~` AST nodes (Option A) vs minimal fix (Option B). |
| **Break 3: Container (`[]` vs `()`/`{}`), `isSymbol` boundaries & read/print symmetry** | High | **Planned** | Skip `INDENT` in `parseVector`; stop `isSymbol` on opening delimiters `([{"'\`~:\t\r`; fix `Struct.String()`, `ListType.String()`, `Macro.String()`. |
| **Break 4: Special forms, `match` patterns & module exports/aliases** | High | **Planned** | Wildcard `_`, nested vector & struct patterns in `match`; wrap `cond` clause bodies in `do`; return `*ast.Nil` from `evalIf`; export `defn` functions and add module alias access. |
| **Break 5 (Remaining): Type checks & nominal/union consistency** | High | **Planned** | `VecLiteralType` length check, `defn` return-type assertion, preserving variant tags in `Union` `CustomType`, struct unknown-field validation. |
| **Break 6 (Q3): Struct field access syntax** | Medium | **Planned (Open Q3)** | Decide Clojure-style prefix `(:name user)` alongside `(user :name)` (Option A) vs keeping `user :name` only (Option B); type-check struct field mutations. |
| **Break 7: Spread (`..`), variadic `defn` & unregistered builtins** | Medium | **Planned** | Fix `Apply(*ast.Fn)` to pass `normalizedParams`/`normalizedArgs`; give `str` and `print` proper `FnType` signatures; fix `cons` token literal. |

---

## Detailed Symmetry Audit

### Break 1 (Critical): Evaluator & Lexer Violate the "Every Indent Is a List + Values Self-Evaluate" Axiom
1. **List in head position is never evaluated (`evaluator/eval.go`)**:
   - In `Eval`, when `first` is `*ast.List`, it falls straight to `Apply` without evaluating `first`.
   - Clean paren-free higher-order calls like `(make_adder 1) 2` (`((make_adder 1) 2)`) fail, and any parenthesized expression at line start returns its unevaluated AST.
2. **"Values evaluate to themselves" breaks for `Struct`, `Vector`, and `TypeAsserter` (`evaluator/eval.go`)**:
   - Returning a struct on an indented line (`defn id [u]\n\tu` or `let c\n\t{:dir "/tmp"}`) parses as `(u)` / `({:dir "/tmp"})` and fails in `Apply(*ast.Struct)` with `"A struct takes 1 or 2 arguments."`
   - Returning a vector variable holding quoted symbols `['a]` on an indented line double-evaluates its elements in `Apply(*ast.Vector)` and crashes.
   - Returning a `TypeAsserter` on an indented line falls into `ConstructType(Nil)` instead of returning itself.
3. **Lexer `indentLevel` never resets on column-1 dedent (`lexer/lexer.go`)**:
   - `l.indentLevel` is only modified inside `else if l.ch == '\t'`. After dedenting back to column 1, a subsequent form can illegally jump from 0 directly to 2+ tabs without error.
4. **Whitespace continuation edge cases (`lexer/lexer.go`)**:
   - Leading spaces silently continue the previous line without error; `NewLexer`'s `\t+\n` regex misses `\t \n`, emitting a phantom `INDENT`.

### Break 2 (Critical): Quoting (`quote`, `'`), Quasiquote (`` ` ``), and Unquote (`~`, `~..`)
- **Line-start `` `(a b) `` double-wraps**: `parseIndentList` wraps `` `(exec ~cmd {}) `` into `` (` ((exec ~cmd {}))) ``, whereas inline `let x `(a b)` produces `` (` (a b)) ``.
- **Accidental bug cancellation in macros**: `expandMacro` evaluates the expanded form AND `Apply(*ast.Macro)` evaluates it again. `core/macros.x` (`cond`, `$`) only works because the parser's double-wrapping absorbs the extra `Eval`. Macros returning quoted symbols via `list` double-evaluate and crash.
- **Incomplete quasiquote/unquote**: Inline `` ` `` rejects anything except `(` (no `` `x ``, `` `[~x] ``, `` `{:dir ~d} ``); `~` is parsed as a flat sibling `Symbol("~")` instead of a wrapper AST node; `evalSyntaxQuote` ignores `*ast.Vector` and `*ast.Struct`; `` ` `` leaves `Symbol.Value` empty.
- **Open Question Q2**:
  - *Option A (Recommended)*: Full quasiquote symmetry across datums/vectors/structs + paren-free indented macros + proper `~` AST wrapper nodes.
  - *Option B (Minimal)*: Fix `` `(...) `` double-wrap, macro double-eval, and `[...]` multi-line parsing only.

### Break 3 (High): Container Delimiters, Lexical Boundaries & Read/Print Symmetry
1. **`parseVector` ignores `tokens.INDENT` (`parser/parser.go`)**: `parseClassicList` and `parseStruct` skip `INDENT`, but `parseVector` does not — breaking multi-line vectors and even `[ 1 2\n, 3 4\n]`.
2. **`isSymbol` opening vs. closing delimiter asymmetry (`lexer/lexer.go`)**: `isSymbol` stops on `)]}` but not `([{"'\`~:\t\r`, so `a(b)`, `a[0]`, `a"b"`, and `a\tb` lex as single malformed symbols.
3. **Read/print round-trip mismatches**: `Struct.String()` outputs `{:name: alice:age: 30}` (invalid syntax), `ListType.String()` prints `List List`, `Macro.String()` prints `"fn"`, and `String.String()` omits quotes inside collections.

### Break 4 (High): Special Forms, Pattern Matching & Modules
1. **`match` limitations (`evaluator/eval.go`)**: Forces `(Type bind)` parens in indentation mode; hijacks list syntax so lists cannot be destructured; vector patterns `[a b]` disallow nested patterns/literals/`..rest`; no struct patterns `{:name n}`; no wildcard `_`.
2. **Control-flow inconsistencies**: `cond` in `core/macros.x` splices `~..(cdr first)` directly into `if` (corrupting multi-expression clauses instead of wrapping in `do`); `evalIf` returns Go `nil` instead of `*ast.Nil` when `else` is omitted; `evalDo` leaks `let` bindings into outer scope.
3. **Module asymmetries**: `evalDefn` never exports functions to `module.Exports` (needs multi-dispatch export design); `import mod alias` binds `*ast.Module` with no member-access syntax.

### Break 5 (High): Type-Level ↔ Value-Level Asymmetry
1. **Built-in primitive types split across lexer/parser/evaluator (Q5 — Done)**:
   - Unified `Int`, `Str`, `Bool`, `Nil` as plain `SYMBOL` tokens pre-registered alongside `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Struct` in `ast.NewEnvironment()`.
   - Fixes `(= 'Int 'Int)` returning `false`, adds `KeywordType` (including in `ExpType`), and removes duplicated branches across `tokens`, `lexer`, `parser`, `matchPattern`, and `EvalBuiltInType`.
2. **Overloading `type` for nominal types and function annotations (Q4 — Done)**:
   - Introduced `anno` (`anno name [Args] Ret` and `anno name TypeExpr`) stored in a dedicated `Environment` annotation map so `type` defines reusable types exclusively and never collides with `defn`.
3. **Remaining type-system checks (Planned)**:
   - `VecLiteralType.AssertType` lacks a length check.
   - `defn` never checks its return type.
   - `CustomType.ConstructType` on a `Union` overwrites the inner variant tag (breaking `match` on variants).
   - `StructType` allows implicit structural casts from `{}` and does not reject unknown extra keys.

### Break 6 (Medium): Struct Field Access Symmetry
- Struct access (`user :name`, `user :name "bob"`) flips Lisp prefix order and mutates in-place without type-checking the new value.
- **Open Question Q3**:
  - *Option A (Recommended)*: Support Clojure-style prefix `(:name user)` alongside `(user :name)` with type-checked field updates.
  - *Option B*: Keep `user :name` only and add type-checking on updates.

### Break 7 (Medium): Spread (`..`), Variadic `defn` & Unregistered Builtins
- `Apply(*ast.Fn)` passes un-normalized `params` to `AssertType` and un-normalized `args` (containing `*ast.Spread`) to `assignArgs`, causing user-defined variadic `defn` to fail/panic.
- `str` and `print` in `evaluator/builtin.go` have `Type: nil`, so `Environment.Set` silently drops them; `cons` has `Token.Literal: "cdr"`; `Print`/`Println` return `ast.ANilType` instead of `&ast.Nil{}`.
- `..` is not yet supported at call sites (`+ ..nums`) or in pattern destructuring (`[head ..tail]`).
