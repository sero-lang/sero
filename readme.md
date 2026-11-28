# lm

A statically typed Lisp implemented in Go where **indentation replaces outer parentheses**.

- **Indentation-based syntax**: 4-space indentation creates nested lists; inline `(...)` lists are still allowed.
- **3-phase static pipeline**: macro expansion (`MacroExpand`) → separate static evaluator (`typechecker/`) → lean runtime evaluator (`evaluator/`).
- **Simple, Elm-inspired types**: unified `type` for nominal wrappers and parameterized types (`type Maybe [t]`), structs, type unions, rank-1 erased generics with `where` constraints, and `protocol`/`impl` polymorphism.
- **No OOP**: data lives in keyword-keyed structs and collections, operated on by single-definition functions and protocols with strict nominal dispatch.
- **Lisp macros**: macros operate directly on plain AST lists using quasiquote and unquote, and their expanded output is statically type-checked.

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

> **Note:** Run commands from inside the repository so the interpreter can locate `core/` modules relative to `main.go`. The interactive REPL supports multi-line 4-space-indented forms with cumulative `[line]` prompts (`[1] `, `[2] `, ...) matching diagnostic `line:col` locations.

---

## 1. Syntax Fundamentals

### Top-Level Expressions

Any expression starting at column 1 (no leading whitespace) begins a new top-level list:

```lisp
+ 1 2
concat "Hello " "world"
```

### Indentation and Nested Lists

Each increase in indentation opens a nested list inside the enclosing form. **Indentation uses 4 spaces per level** (tabs outside string literals are not allowed), and indentation may only increase by one level at a time:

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

Inside delimiters (`(...)`, `[...]`, `{...}`), leading spaces on subsequent lines are treated as whitespace for free alignment. Outside delimiters, starting a line with `,` (optionally preceded by spaces) continues the previous expression without starting a new top-level list:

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

## 4. Functions, Protocols & Polymorphism

Every `defn` must be preceded by an `anno` declaration specifying its signature (`anno name [ArgTypes...] ReturnType`, or 2-arg `anno name NamedFnType`). Function bodies and return types are **statically type-checked at definition time** (even before the function is called):

```lisp
anno add [Int Int] Int
defn add [x y]
    + x y

add 2 3
```

- **Single-definition & fixed-arity**: plain `defn` bindings cannot be redefined in the same scope (matching `let`), and each function has one fixed arity (or a trailing variadic parameter `[..xs]`).
- **First-class functions**: functions, built-ins, and protocol methods live in the same lexical scope as variables and can be bound with `let` or passed as callbacks:

```lisp
anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x

anno inc [Int] Int
defn inc [n]
    + n 1

let f inc
apply_int f 41
```

### Protocols & Implementations (`protocol` / `impl`)

Polymorphism is provided through `protocol` and `impl`. A `protocol` declares one or more type parameters and one or more method signatures via `anno`. An `impl` block binds concrete type(s) to those parameters and implements every declared method without repeating `anno`:

```lisp
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        str n
    defn describe [n prefix]
        concat prefix ": Int(" (str n) ")"

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        concat prefix ": Str(" s ")"

show 42
describe "hello" "msg"
```

Multi-parameter protocols are also supported (dispatching on the argument positions that reference protocol type parameters):

```lisp
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        concat s (str n)

merge "v" 2
```

- **Strict nominal dispatch**: a nominal `type` wrapping another type (e.g., `type SecretId Int`) does **not** inherit the underlying type's protocol implementations — it must opt in explicitly with `impl Printable SecretId`.
- **Completeness & static verification**: every `impl` must implement all methods declared in the protocol with matching arities and statically verified return types.
- **1-parameter protocols as existential types**: a single-parameter protocol like `Printable` can be used directly in `anno` and `match` for single-dispatch methods (multi-position methods like `combine [a a] a` require a constrained generic with `where`):

```lisp
anno render_labeled [Printable Str] Str
defn render_labeled [x label]
    describe x label
```

### Generics & `where` Constraints

`lm` supports **Elm-style rank-1 erased generics** (checked statically in Phase 2 with zero runtime overhead):

- **Capitalization rule**: `type` and `protocol` names must start with an uppercase letter (`A-Z`); lowercase symbols (`a-z`) in `anno` automatically introduce generic type variables.
- **Protocol constraints (`where`)**: constrain type variables with one or more `(Protocol ...)` clauses (indented or inline):

```lisp
anno id [a] a
defn id [x]
    x

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        Nil
            '()
        head
            cons (f head) (map f (cdr xs))

anno double [a] a
    where (Combinable a)
defn double [x]
    combine x x

anno merge_and_show [a b] Str
    where (Merge a b out) (Printable out)
defn merge_and_show [x y]
    show (merge x y)
```

Protocols also support **super-constraints** (`where`) and **method-level generic type variables**:

```lisp
protocol Ord [a]
    where (Eq a)
    anno cmp [a a] Int

protocol Foldable [c a]
    anno fold [(Fn [b a] b) b c] b
```

### Variadic Arguments

Spread syntax `..` represents a trailing variadic parameter in type signatures (`anno f [..T] R` / `(Fn [..T] R)`) and parameter vectors (`[..xs]`):

```lisp
anno join_tagged [Str ..Str] Str
defn join_tagged [tag ..parts]
    match (car parts)
        (Str first)
            concat tag ":" first
        Nil
            tag

+ 1 2 3 4
concat "a" "b" "c"
```

---

## 5. Type System

Built-in types are capitalized: `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Struct`, `Map`, `Fn`, and `Union`.

### Nominal Types & Construction

`type` creates a distinct nominal (concrete) type wrapping another type (like Rust newtypes or Go named types — not a transparent alias). Calling the type name as a function constructs and tags a value with that type:

```lisp
type MyInt Int
type YourInt Int

anno inc [MyInt] MyInt
defn inc [num]
    MyInt (+ num 1)

inc (MyInt 1)
```

Passing `(YourInt 1)` to `inc` fails **static type checking** because `YourInt` is distinct from `MyInt`. Static checking runs before execution and also validates uncalled function bodies, return types, both branches of `if`, struct field access, and unmatched `Union`/`Result`/`Maybe` values.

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

### Parameterized Types

`type` also defines parameterized type constructors by adding a lowercase type parameter vector `[...]`. `Maybe` and `Result` are defined in [core/types.x](core/types.x) and auto-imported in the REPL:

```lisp
type Maybe [t]
    Union Nil t

type Result [e t]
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
- **Bare types**: `Nil`, `Int`, `Str`, `Bool`, custom type names, or 1-parameter protocols
- **Typed bindings**: `(Int n)`, `(Str s)`, `(User u)`, `(Err e)`, `(Printable p)`
- **Wildcard & catch-all bindings**: `_` ignores the value; a bare lowercase symbol (`val`) binds the value with its **narrowed residual union type** (for example, matching `Nil` then `val` on `(Maybe a)` gives `val : a`)
- **Vector destructuring**: `[a b]` (supports `_` to ignore elements)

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

Macros expand in **Phase 1** (before static type checking and runtime evaluation). They receive their arguments unevaluated, run their body to construct a new AST form, and expand recursively until only core forms remain — which are then statically type-checked in Phase 2. Inside quasiquoted macro templates, use classic parentheses `(...)`:

```lisp
defmacro unless [condition ..body]
    `(if ~condition nil (do ~..body))

unless false (+ 1 2)
```

Macros work seamlessly with `protocol` and `impl` (for example, generating boilerplate `impl` blocks that are automatically verified by the static type checker):

```lisp
defmacro derive_printable [type_name prefix]
    `(impl Printable ~type_name
        (defn show [x] (concat ~prefix (str x)))
        (defn describe [x label] (concat label "=" ~prefix (str x))))
```

---

## 9. Modules

Modules are directory-based and resolved relative to the project root (the directory containing `main.go`). Every `.x` file in a module directory is loaded when imported, and top-level `let`, `defn`, `type` (concrete or parameterized), `protocol` (including its methods), and `defmacro` definitions are exported automatically.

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
| `str` | `(Fn [..Expr] Str)` — stringify and concatenate values |
| `car` | `(Fn [(List a)] (Maybe a))` — first element of a list (or `nil` if empty) |
| `cdr` | `(Fn [(List a)] (List a))` — rest of a list |
| `cons` | `(Fn [a (List a)] (List a))` — prepend element to a list |
| `append` | `(Fn [..(List a)] (List a))` — concatenate lists |
| `print` | `(Fn [..Expr] Nil)` — print values without a trailing newline |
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

- Blanket / generic `impl` (e.g. `impl Printable (List a)` with `where (Printable a)`)
- Tightening `=` from `[Expr Expr] Bool` to an `Eq` protocol / generic `[a a] Bool`
- Anonymous functions (`fn`) and lexical closures
- `match` exhaustiveness checking on `Union` types
- Deep destructuring in `defn`, `let`, and `match`
- `;` comment syntax
- `\` explicit line-continuation operator
- Runtime `Map` literals and operations (`Map` is currently type-only)
- Multi-line indented input in the interactive REPL and CLI `.x` file execution
- Extended shell interpolation syntax for the `$` macro
