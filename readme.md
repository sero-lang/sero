# lm

A statically typed Lisp implemented in Go where **indentation replaces outer parentheses**.

- **Indentation-based syntax**: 4-space indentation creates nested lists; inline `(...)` lists are still allowed.
- **3-phase static pipeline**: macro expansion (`MacroExpand`) → separate static evaluator (`typechecker/`) → lean runtime evaluator (`evaluator/`).
- **Clean nominal/structural type system**:
  - `struct` for named nominal records (`struct User {:name Str :age Int}`, `struct Box [t] {:value t}`)
  - `{}` for unnamed structural records (`{:x Int :y Int}`)
  - `type` for nominal single-value wrappers (`type UserId Int`, `type Ok [t] t`) with explicit `unwrap` and destructuring in `match`
  - `alias` for transparent type aliases and parameterized unions (`alias Maybe [t] (Union Nil t)`, `alias Result [e t] (Union (Err e) (Ok t))`)
  - Separate universal `Any` (Go's `any`) and Lisp S-expression `Expr` (for macros), rank-1 erased generics with `where` constraints, lexical closures (`fn`), and coherent blanket `protocol`/`impl` polymorphism.
- **Keyword-separated struct access vs. dot-selector messages**: struct fields use `:keyword` keys (`u :name`, `u :name "bob"`), cleanly separated from `x.y` dot-selectors (desugared to `(. x y)`) which handle inherent messages (`impl User` with `msg`), explicit protocol messages (`impl Printable User` with `msg`), first-class bound/unbound message values (`u.greet`, `User.show`, `Printable.show`), and module member selectors (`mod.User`, `mod.fn`) — eliminating field/message collisions with zero OOP inheritance or flat-namespace pollution.
- **Lisp macros**: macros operate directly on plain AST lists using quasiquote and unquote, and their expanded output is statically type-checked. Includes `cond`, `->`, and `->>` in [core/macros.x](core/macros.x).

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

### Line Continuation & Comma Formatting

`,` is purely a formatting and grouping character:

- **Leading `,` (line continuation):** Outside delimiters (`(...)`, `[...]`, `{...}`), a line whose first non-space character is `,` swallows all whitespace before it (including newlines, blank/comment-only lines, and leading spaces), continuing the innermost open list of the previous logical line without starting a new indented list. Leading spaces before `,` are free-form for visual alignment:

```lisp
type Atom
    Union Int
               , Str
               , Bool
               , Keyword

+ 1,000
  , 2,500
  , 500
```

- **Mid-line `,` (whitespace):** Outside strings and adjacent digits, `,` is whitespace (`[1, 2, 3]`, `{:name "a", :age 3}`). A trailing `,` at the end of a line does **not** continue onto the next line.
- **Digit grouping `,`:** A `,` directly between two digits groups digits inside an integer literal (`1,000,000` is `1000000`, `[1,000, 2,000]` is `[1000 2000]`, `[1,2,3]` is `[123]`).
- **Inside delimiters (`(...)`, `[...]`, `{...}`):** Leading spaces on subsequent lines are treated as whitespace for free alignment.

```lisp
[ 1 2
, 3 4 ]
```

### Comments

A `;` outside a string literal starts a comment that runs to the end of the line. Everything after `;` on that line is ignored, closing delimiters included. A comment-only line counts as a blank line: it never opens or closes an indented block, whatever its indentation.

```lisp
; this is a comment
; this is another line
anno add [Int Int] Int ; trailing comment
defn add [x y]
    ; comment inside the body
    + x y
```

Because the comment swallows the rest of the line, `(+ 1 2 ; add)` is a syntax error (`Expected ).`). Close the delimiter on a later line instead:

```lisp
(+ 1 2 ; add
)
```

`;` cannot appear inside a symbol name (`x;y` is the symbol `x` followed by a comment). A `;` inside a string (`"a;b"`) is part of the string.

---

## 2. Literals & Collections

| Kind | Examples | Type |
|---|---|---|
| Integer | `0`, `42` | `Int` |
| String | `"hello world"` | `Str` |
| Boolean | `true`, `false` | `Bool` |
| Nil | `nil` | `Nil` |
| Symbol | `add`, `my_var`, `+` (`snake_case` by convention) | `Symbol` |
| Keyword | `:id`, `:username` | `Keyword` |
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

### `cond`, `->`, and `->>`

Multi-branch `cond` and pipeline threading macros `->` (thread-first) and `->>` (thread-last) are provided in [core/macros.x](core/macros.x) (auto-imported in the REPL):

```lisp
cond
    (= 1 2) "first"
    (= 1 3) "second"
    (= 1 1) "matched"

-> u
    :id 2
    :username "alice"
    User.greet "hello"
    shout

-> u
    :profile
    :city

->> (list 1 2 3)
    map Int.show
    reduce concat ""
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
- **Lexical closures & anonymous `fn`**: both `defn` and anonymous `fn` capture their defining lexical environment. Parameter types in `fn` are inferred bidirectionally from the expected function type (e.g. `defn` return types, higher-order calls like `map`/`reduce`, or protocol `fold`), and standalone lambdas accept explicit `(Type name)` parameter annotations:

```lisp
anno make_adder [Int] (Fn [Int] Int)
defn make_adder [n]
    fn [x] (+ x n)

let add5 (make_adder 5)
add5 37

let add_pair (fn [(Int a) (Int b)] (+ a b))
add_pair 20 22
```

- **First-class functions**: functions, built-ins, closures, and protocol methods live in the same lexical scope as variables and can be bound with `let` or passed as callbacks:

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

### Messages, Protocols & Implementations (`impl`, `msg`, `protocol`)

Messages attach directly to types and are sent using dot-selector syntax `x.msg` (which parses to the plain Lisp list `(. x msg)`), strictly separate from keyword-based struct field access (`u :field` / `u :field val`):

- **Message send with arguments**: `u.greet "hello"` (parses as `((. u greet) "hello")`)
- **0-arg message send**: `u.show` at line start (indented form) or `(u.show)` inline; bare `u.show` in argument position produces a bound first-class `(Fn [] Str)` value
- **Bound & unbound first-class messages**: `u.greet` (`(Fn [Str] Str)`), `1.=` (`(Fn [Int] Bool)`), `User.show` (`(Fn [User] Str)`), `Printable.show` (`(ProtocolMethod Printable.show)`)

#### Inherent Messages (`impl Type`)

Define messages directly on any nominal `struct` or `type` (concrete or generic) without needing a protocol. Each message inside `impl` is declared with `anno` + `msg` (receiver at argument 0):

```lisp
struct User {:name Str :age Int}

impl User
    anno label [User] Str
    msg label [u]
        concat (u :name) "(" (str (u :age)) ")"
    anno greet [User Str] Str
    msg greet [u prefix]
        concat prefix ", " (u.label)

let u (User {:name "alice" :age 30})
u.greet "hello"
map User.label (list u)
```

#### Protocols & Explicit Implementations (`protocol` / `impl Protocol Type`)

Polymorphism across types is provided through `protocol` and `impl`. A `protocol` declares one or more type parameters and method signatures via `anno` (receiver always at argument 0). An `impl` block implements every declared message with `msg` without repeating `anno`. Protocol messages are scoped to their protocol and target types rather than polluting the flat lexical namespace:

```lisp
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    msg show [n]
        str n
    msg describe [n prefix]
        concat prefix ": Int(" (str n) ")"

impl Printable Str
    msg show [s]
        s
    msg describe [s prefix]
        concat prefix ": Str(" s ")"

42.show
"hello".describe "msg"
map Printable.show (list 1 2 3)
```

Multi-parameter protocols are also supported (dispatching on the argument positions that reference protocol type parameters, with receiver at argument 0):

```lisp
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    msg merge [s n]
        concat s (str n)

"v".merge 2
```

- **Strict nominal dispatch & no collisions**: a nominal `type` wrapping another type (e.g., `type SecretId Int`) does **not** inherit the underlying type's protocol implementations — it must opt in explicitly with `impl Printable SecretId`. Because struct fields use `:keyword` access (`u :name`) while messages use `.` (`u.name`), fields and messages live in separate namespaces and may share the same name; inherent messages and protocol messages still may not collide with each other, and if two *different* protocols implement the same message name on one type, disambiguate with `ProtoA.msg x`.
- **Blanket / generic `impl` & coherence**: protocols support parameterized `impl` blocks with optional `where` constraints and recursive constraint discharge under strict non-overlap coherence (for example, `impl Printable (List a)` cannot coexist with an overlapping `impl Printable (List Int)`):

```lisp
struct Box [t] {:value t}

impl Printable (Box a)
    where (Printable a)
    msg show [b]
        concat "Box(" ((b :value).show) ")"

impl Printable (List a)
    where (Printable a)
    msg show [xs]
        match (car xs)
            Nil
                ""
            head
                concat (head.show) " " ((cdr xs).show)

(Box {:value (list 1 2 3)}).show
```

- **Completeness & static verification**: every `impl` must implement all methods declared in the protocol with matching arities and statically verified return types.
- **1-parameter protocols as existential types**: a single-parameter protocol like `Printable` can be used directly in `anno` and `match` for single-dispatch methods (multi-position methods like `combine [a a] a` require a constrained generic with `where`):

```lisp
anno render_labeled [Printable Str] Str
defn render_labeled [x label]
    x.describe label
```

### Generics & `where` Constraints

`lm` supports **Elm-style rank-1 erased generics** (checked statically in Phase 2 with zero runtime overhead):

- **Capitalization rule**: `type`, `struct`, `alias`, and `protocol` names must start with an uppercase letter (`A-Z`); lowercase symbols (`a-z`) in `anno` automatically introduce generic type variables.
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
    x.combine x

anno merge_and_show [a b] Str
    where (Merge a b out) (Printable out)
defn merge_and_show [x y]
    (x.merge y).show
```

Protocols also support **super-constraints** (`where`) and **method-level generic type variables**:

```lisp
protocol Ord [a]
    where (Eq a)
    anno cmp [a a] Int

protocol Foldable [c a]
    anno fold [c b (Fn [b a] b)] b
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

Built-in types are capitalized: `Any`, `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Struct`, `Map`, `Fn`, and `Union`.

- **`Any`**: the universal top type (maps to Go's `any`), accepting primitives, collections, structs, functions, and nominal `struct`/`type` values.
- **`Expr`**: the closed Lisp S-expression union (`Nil | Int | Str | Bool | Symbol | Keyword | List | Vec | Struct`) used by macros and `eval`. Nominal `struct`/`type` values do **not** silently decay into `Expr`.

### Nominal Wrapper Types (`type`) & `unwrap`

`type` creates a distinct nominal single-value wrapper (like a Rust tuple newtype). Wrappers are strictly isolated from their underlying type — they do **not** auto-coerce or implicitly unwrap. Extract the inner value via `match` destructuring (`(MyInt n)`) or explicit `(unwrap x)`:

```lisp
type MyInt Int
type YourInt Int

anno inc [MyInt] MyInt
defn inc [num]
    MyInt (+ (unwrap num) 1)

inc (MyInt 1)
```

Passing `(YourInt 1)` to `inc` fails **static type checking** because `YourInt` is distinct from `MyInt`. Parameterized wrappers work the same way and infer type arguments at construction (`Ok 42 : (Ok Int)`) or accept explicit type instantiation (`((Ok Int) 42)`):

```lisp
type Ok [t] t
type Err [e] e
```

### Type Aliases (`alias`) & Recursive Unions

`alias` creates a transparent, compile-time-only name for any type expression (unions, function types, unnamed structs, or guarded recursive unions). `Maybe`, `Result`, `Ok`, and `Err` are defined in [core/types.x](core/types.x) and auto-imported in the REPL:

```lisp
alias Maybe [t] (Union Nil t)
alias Result [e t] (Union (Err e) (Ok t))
alias Handler (Fn [Str] Bool)
alias Tree [a] (Union a (List (Tree a)))
```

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

> **Note:** `Map` is currently supported as a type definition only; runtime map literals are not yet implemented. Use `struct` / `{...}` for named-field records.

---

## 6. Structs (`struct` & `{...}`)

Named records are declared with `struct` (concrete or parameterized) using `:keyword` field names. Bare `{:field Type}` describes an unnamed structural record (useful for ad-hoc data and macro ASTs):

```lisp
struct User {
    :name Str
    :age Int
}

struct Box [t] {:value t}

anno get_name [User] Str
defn get_name [user]
    user :name

let user (User {:name "alice" :age 30})
user :name
user :name "alicia"
get_name user

let b (Box {:value 42})
b :value
```

- **Get a field**: `user :name` (supports threading like `(-> user :profile :city)`)
- **Set a field**: `user :name "alicia"` (mutates the field in place and returns the struct, enabling chaining like `((user :name "alicia") :age 31)` and `->` cascades)
- **Static keyword literals only**: field keys must be compile-time `:keyword` literals on concrete structs; dynamic keyword variables and field access on untyped `Struct` are rejected statically.
- **Zero-value defaults**: any field omitted during construction is automatically populated with its type's zero value (`0` for `Int`, `""` for `Str`, `false` for `Bool`, `[]` for `Vec`, `()` for `List`):

```lisp
struct Config {
    :name Str
    :count Int
    :items (Vec Str)
    :active Bool
}

let cfg (Config {:name "app"})
cfg :count
```

- **Exact field sets for unnamed structs**: `{:x Int :y Int}` matches unnamed struct literals with the exact same field set and is assignable to `Struct` / `Expr`, while nominal `struct` values only match their own nominal type (or `Any` / protocols they `impl`).

---

## 7. Pattern Matching (`match`)

`match` tests a value against clauses in order and evaluates the body of the first matching clause. Supported patterns include:

- **Literals**: integers (`1`), strings (`"hello"`), booleans (`true`/`false`), keywords (`:ok`), `nil`
- **Bare types**: `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, custom type names, or 1-parameter protocols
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

Matching on a `Result` union (using built-in `Ok`/`Err` wrappers — matching a `type` wrapper destructures one wrapper layer, while matching a `struct` binds the struct value directly):

```lisp
anno check_status [Str] (Result Str Str)
defn check_status [status]
    if (= status "ok") (Ok "success") (Err "something went wrong")

match (check_status "ok")
    (Err e)
        concat "error: " e
    (Ok val)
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
        (msg show [x] (concat ~prefix (str (unwrap x))))
        (msg describe [x label] (concat label "=" ~prefix (str (unwrap x)))))
```

---

## 9. Modules

Modules are directory-based and resolved relative to the project root (the directory containing `main.go`). Every `.x` file in a module directory is loaded into a shared lexical environment when imported, so exported functions can lexically capture sibling helpers. Top-level `let`, `defn`, `struct`, `type`, `alias`, `protocol`, and `defmacro` definitions are exported automatically. Messages implemented on a nominal `struct`/`type` travel automatically with the type when imported, and aliased modules expose their exports via dot selectors (`m.User`, `m.fn`):

```lisp
import core my_core
import core [Maybe Result Ok Err -> ->>]
```

---

## 10. Built-in Reference

### Built-in Functions & Types (`LoadBuiltins`)

| Name | Signature / Purpose |
|---|---|
| `+` | `(Fn [..Int] Int)` — integer addition |
| `Eq` | Built-in `protocol Eq [a]` declaring `anno = [a a] Bool`, pre-implemented for `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, unnamed `Struct`, `Expr`, and unions whose variants satisfy `Eq` (`Ok`/`Err` impls in [core/types.x](core/types.x)); extensible via `impl Eq MyType` |
| `=` | `(Fn [a a ..a] Bool where (Eq a))` — variadic (2+-arg) constrained polymorphic equality delegating pairwise to `Eq.=` (`= 1 1 1`, message `x.= y`, bound `1.=`, unbound `Int.=` / `Eq.=`, and passing `=` to 2+-arg or variadic higher-order functions) |
| `concat` | `(Fn [..Str] Str)` — string concatenation |
| `str` | `(Fn [..Any] Str)` — stringify and concatenate values |
| `car` | `(Fn [(List a)] (Maybe a))` — first element of a list (or `nil` if empty) |
| `cdr` | `(Fn [(List a)] (List a))` — rest of a list |
| `cons` | `(Fn [a (List a)] (List a))` — prepend element to a list |
| `append` | `(Fn [..(List a)] (List a))` — concatenate lists |
| `print` | `(Fn [..Any] Nil)` — print values without a trailing newline |
| `println` | `(Fn [..Any] Nil)` — print values with a trailing newline |
| `Any` | Universal top type accepting all runtime values |
| `Expr` | Union of `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct` |

### Auto-Imported from `core/` in the REPL

- **Macros** ([core/macros.x](core/macros.x)): `cond`, `->`, `->>`
- **Types & Aliases** ([core/types.x](core/types.x)): `Maybe`, `Result`, `Ok`, `Err`

---

## Planned / Work-in-Progress

The following ideas appear in [note.txt](note.txt) and earlier syntax drafts, and are **not yet implemented**:

- `match` exhaustiveness checking on `Union` types
- Deep destructuring in `defn`, `let`, and `match`
- Runtime `Map` literals and operations (`Map` is currently type-only)
- CLI `.x` file execution & Go transpilation backend
