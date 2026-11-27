# lm

A statically typed Lisp implemented in Go where **indentation replaces outer parentheses**.

- **Indentation-based syntax**: tabs create nested lists; inline `(...)` lists are still allowed.
- **Simple, Elm-inspired types**: nominal type aliases, structs, type unions, and parameterized `typefn` definitions.
- **No OOP**: data lives in keyword-keyed structs and collections, operated on by functions with first-argument multi-dispatch.
- **Lisp macros**: macros operate directly on plain AST lists using quasiquote and unquote.

For ongoing design rationale and TODOs, see [note.txt](note.txt).

---

## Getting Started

```bash
# Run the interactive REPL
make run        # or: go run main.go

# Build the binary (outputs ./lisp-pic)
make build

# Run tests
make test       # or: go test ./...
```

> **Note:** Run commands from inside the repository so the interpreter can locate `core/` modules relative to `main.go`. The REPL evaluates one line at a time, so omit outer parentheses at the top level (e.g. `+ 1 (+ 2 3)`) and use inline `(...)` only for nested sub-expressions; multi-line indented forms work in `.x` source files and tests.

---

## 1. Syntax Fundamentals

### Top-Level Expressions

Any expression starting at column 1 (no leading whitespace) begins a new top-level list:

```lisp
+ 1 2
concat "Hello " "world"
```

### Indentation and Nested Lists

Each increase in indentation opens a nested list inside the enclosing form. **Only tab characters (`\t`) are valid indentation**, and indentation may only increase by one level at a time:

```lisp
anno greet [Str] Str
defn greet [name]
	let greeting
		if (= name "alice") "Yo" "Hello"
	concat greeting " " name
```

The block above parses equivalently to:

```lisp
(anno greet [Str] Str)
(defn greet [name]
  (let greeting
    (if (= name "alice") "Yo" "Hello"))
  (concat greeting " " name))
```

### Inline Classic Lists

Standard Lisp parentheses `(...)` can be used anywhere inline for nested lists:

```lisp
+ 1 2 (+ 3 4)
```

### Line Continuation

Spaces and commas (`,`) are treated as whitespace, so starting a subsequent line with `,` or a space continues the current expression without starting a new top-level list:

```lisp
[ 1 2
, 3 4 ]
```

> **Note:** Comment syntax (`;`) and explicit `\` line breaks are not implemented yet.

---

## 2. Literals & Collections

| Kind | Examples | Type |
|---|---|---|
| Integer | `0`, `42` | `Int` |
| String | `"hello world"` | `Str` |
| Boolean | `true`, `false` | `Bool` |
| Nil | `nil` | `Nil` |
| Keyword | `:name`, `:age` | `Keyword` |
| Symbol | `add`, `my_var`, `+` (`snake_case` by convention) | `Symbol` |
| Vector | `[1 2 3]` | `Vec` / tuple `[T1 T2]` |
| List | `'(1 2 3)`, `(list 1 2 3)` | `List` |
| Struct | `{:name "alice" :age 30}` | `Struct` |

---

## 3. Variables & Control Flow

### `let`

Binds a symbol in the current scope (and exports it automatically when at module top level):

```lisp
let name "alice"
let greeting
	if (= name "alice") "Yo" "Hello"
```

### `do`

Evaluates a sequence of expressions in order and returns the last value:

```lisp
do
	let x 10
	+ x 5
```

### `if`

Evaluates the predicate and branches. Only `false` and `nil` are falsy; all other values (including `0` and `""`) are truthy. The else branch is optional (returns `nil` when omitted):

```lisp
if (= 1 2) "yes" "no"
if nil "only-when-truthy"
```

### `cond`

Multi-branch conditional provided as a macro in [core/macros.x](core/macros.x) (auto-imported in the REPL):

```lisp
cond
	(= 1 2) "first"
	(= 1 3) "second"
	(= 1 1) "matched"
```

---

## 4. Functions & Multi-Dispatch

Every `defn` must be preceded by an `anno` declaration specifying its signature (`anno name [ArgTypes...] ReturnType`, or 2-arg `anno name NamedFnType`):

```lisp
anno add [Int Int] Int
defn add [x y]
	+ x y

add 2 3
```

### First-Argument Type Dispatch

Multiple functions may share the same name as long as their first argument types differ. Calls dispatch based on the type of the first evaluated argument:

```lisp
anno describe [Int] Str
defn describe [x]
	"an int"

anno describe [Str] Str
defn describe [x]
	"a str"

describe 42
describe "hello"
```

### Variadic Arguments

Spread syntax `..` represents variadic parameters in type signatures `anno f [..T] R` / `(Fn [..T] R)` and parameter vectors `[..xs]` (used by built-in variadic functions like `+`, `concat`, `append`, `println`, and by variadic macros such as `defmacro cond [..body]`):

```lisp
+ 1 2 3 4
concat "a" "b" "c"
```

---

## 5. Type System

Built-in types are capitalized: `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Struct`, `Map`, `Fn`, and `Union`.

### Type Aliases & Construction

`type` creates a distinct nominal type wrapping another type. Calling the type name as a function constructs and tags a value with that type:

```lisp
type MyInt Int
type YourInt Int

anno inc [MyInt] MyInt
defn inc [num]
	MyInt (+ num 1)

inc (MyInt 1)
```

Passing `(YourInt 1)` to `inc` fails type dispatch because `YourInt` is distinct from `MyInt`.

### Collection & Tuple Types

```lisp
type Names (List Str)
let ns (Names (list "alice" "bob"))

type Scores (Vec Int)
let scores (Scores [10 20 30])

type Point [Int Int]
let p (Point [1 2])

type Lookup (Map Str Int)
```

> **Note:** `Map` is currently supported as a type definition only; runtime map literals are not yet implemented. Use `Struct` (`{...}`) for keyword-keyed records.

### Type Unions

`Union` combines multiple types into a single union type. Unions may be recursive:

```lisp
type Id (Union Int Str)
let a (Id 1)
let b (Id "abc")

type ExprTree
	Union Int Str (List ExprTree)
```

### Parameterized Types (`typefn`)

`typefn` defines generic type constructors. `Maybe` and `Result` are defined in [core/types.x](core/types.x) and auto-imported in the REPL:

```lisp
typefn Maybe [t]
	Union Nil t

typefn Result [e t]
	Union e t

type MaybeInt (Maybe Int)
let none (MaybeInt nil)
let some (MaybeInt 42)
```

---

## 6. Structs

Structs are keyword-keyed records defined with `{:field Type}`:

```lisp
type User {
	:name Str
	:age Int
}

anno get_name [User] Str
defn get_name [user]
	user :name

let user (User {:name "alice" :age 30})
user :name
user :name "alicia"
get_name user
```

- **Get a field**: `user :name`
- **Set a field**: `user :name "alicia"` (mutates the field and returns the struct)
- **Zero-value defaults**: any field omitted during construction is automatically populated with its type's zero value (`0` for `Int`, `""` for `Str`, `false` for `Bool`, `[]` for `Vec`, `()` for `List`):

```lisp
type Config {
	:name Str
	:count Int
	:items (Vec Str)
	:active Bool
}

let cfg (Config {:name "app"})
cfg :count
```

---

## 7. Pattern Matching (`match`)

`match` tests a value against clauses in order and evaluates the body of the first matching clause. Supported patterns include:

- **Literals**: integers (`1`), strings (`"hello"`), keywords (`:ok`), booleans (`true`/`false`), `nil`
- **Bare types**: `Nil`, `Int`, `Str`, `Bool`, or custom type names
- **Typed bindings**: `(Int n)`, `(Str s)`, `(User u)`, `(Err e)`
- **Vector destructuring**: `[a b]`

```lisp
let v 42
match v
	1
		"one"
	(Int n)
		+ n 1
	(Str s)
		concat "str: " s
```

Vector destructuring:

```lisp
let pair [10 20]
match pair
	[a b]
		+ a b
```

Matching on a `Result` union:

```lisp
type Err Str

anno check_status [Str] (Result Err Str)
defn check_status [status]
	if (= status "ok") "success" (Err "something went wrong")

match (check_status "ok")
	(Err e)
		concat "error: " e
	(Str val)
		val
```

> **Note:** `match` panics at runtime if no clause matches.

---

## 8. Quoting & Macros

### Quotes, Quasiquote & `eval`

- `quote expr` or `'expr`: returns `expr` unevaluated.
- `` `(...) ``: quasiquote — builds a list template where `~expr` unquotes a single value and `~..expr` splices a list into the surrounding list.
- `eval expr`: evaluates an AST expression dynamically.

```lisp
quote (1 2 (a b))
car '(1 2 3)

let x 5
`+ ~x 1
`a ~..(list 1 2) c

eval '(+ 1 2)
```

### Defining Macros (`defmacro`)

Macros receive their arguments unevaluated, run their body to construct a new AST form, and then evaluate the resulting form. Inside quasiquoted macro templates, use classic parentheses `(...)`:

```lisp
defmacro unless [condition ..body]
	`(if ~condition nil (do ~..body))

unless false (+ 1 2)
```

---

## 9. Modules

Modules are directory-based and resolved relative to the project root (the directory containing `main.go`). Every `.x` file in a module directory is loaded when imported, and top-level `let`, `type`, `typefn`, and `defmacro` definitions are exported automatically.

```lisp
import core/types my_types
import core/types [ExecConfig ExecErr]
```

---

## 10. Shell Execution (`exec` & `$`)

`exec` runs a shell command via `sh -c` and takes a command string plus an `ExecConfig` struct (`{:dir Str :env (Vec Str)}`), where `:env` is a flat vector of `["KEY" "VALUE" ...]` pairs. Its types are defined in [core/types/exec.x](core/types/exec.x):

```lisp
exec "echo hello" {}
exec "pwd" {:dir "/tmp"}
exec "echo $GREETING" {:env ["GREETING" "hi"]}
```

- On success (exit code 0), `exec` returns `StdOut` (`Str`).
- On failure (non-zero exit code), `exec` returns `ExecErr` (`[ExitCode StdErr]`).

The `$` macro (from [core/macros.x](core/macros.x), auto-imported in the REPL) is shorthand for `exec cmd {}`:

```lisp
$ "echo hello"
```

---

## 11. Built-in Reference

### Built-in Functions & Types (`LoadBuiltins`)

| Name | Signature / Purpose |
|---|---|
| `+` | `(Fn [..Int] Int)` — integer addition |
| `=` | `(Fn [Expr Expr] Bool)` — equality comparison |
| `concat` | `(Fn [..Str] Str)` — string concatenation |
| `car` | `(Fn [List] List)` — first element of a list |
| `cdr` | `(Fn [List] List)` — rest of a list |
| `cons` | `(Fn [Expr List] List)` — prepend element to a list |
| `append` | `(Fn [..(List Expr)] (List Str))` — concatenate lists |
| `println` | `(Fn [..Expr] Nil)` — print values with a trailing newline |
| `exec` | `(Fn [Str ExecConfig] ExecResult)` — execute a shell command |
| `Expr` | Union of `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct` |

### Auto-Imported from `core/` in the REPL

- **Macros** ([core/macros.x](core/macros.x)): `cond`, `$`
- **Type functions** ([core/types.x](core/types.x)): `Maybe`, `Result`
- **Exec types** ([core/types/exec.x](core/types/exec.x)): `ExecConfig`, `ExecResult`, `StdOut`, `StdErr`, `ExitCode`, `ExecErr`

---

## Planned / Work-in-Progress

The following ideas appear in [note.txt](note.txt) and earlier syntax drafts, and are **not yet implemented**:

- `;` comment syntax
- `\` explicit line-continuation operator
- Runtime `Map` literals and operations (`Map` is currently type-only)
- Multi-line indented input in the interactive REPL
- Extended shell interpolation syntax for the `$` macro
