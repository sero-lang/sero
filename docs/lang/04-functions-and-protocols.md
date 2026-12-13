# 4. Functions, Protocols & Polymorphism

Every `defn` must be preceded by an `anno` declaration specifying its signature (`anno name [ArgTypes...] ReturnType`, or 2-arg `anno name NamedFnType`). Function bodies and return types are **statically type-checked at definition time** (even before the function is called):

```lisp
anno add [Int Int] Int
defn add [x y]
    + x y

add 2 3
```

- **Single-definition & fixed-arity**: plain `defn` bindings cannot be redefined in the same scope (matching `let`), and each function has one fixed arity (or a trailing variadic parameter `[..xs]`).
- **Doc comments (`;;`)**: write `;;` lines above `anno` (recommended) or directly above `defn` to attach documentation to the function (including inside `protocol` and `impl` blocks). See [Syntax Fundamentals — Doc Comments](01-syntax.md#doc-comments-).
- **Parameter destructuring**: `defn` (both top-level and inside `impl`) and anonymous `fn` accept the exact same strictly irrefutable patterns as `let`/`local` — symbols, wildcards `_`, struct patterns `{:field pat ...}`, fixed-length tuple vectors `[a b]`, and nominal wrapper patterns `(Flags items)` / `(User {:name n})`. Inline parameter type annotations are not used in `defn` or `fn` — types always come from `anno` or bidirectional inference:

```lisp
anno full_name [User] Str
defn full_name [{:first f :last l}]
    " ".join [f l]

impl Flags
    anno count [Flags Str] Int
    defn count [(Flags items) name]
        ...
```

- **Lexical closures & anonymous `fn`**: both `defn` and anonymous `fn` capture their defining lexical environment. Parameter types in `fn` are inferred bidirectionally from the expected function type (e.g. `defn` return types, higher-order calls like `map`/`reduce`, protocol `fold`, struct/vector/list literals with expected types, or immediately invoked lambdas such as `->`/`->>` steps). For a standalone typed function, use `anno` + `defn` (top-level or local):

```lisp
anno make_adder [Int] (Fn [Int] Int)
defn make_adder [n]
    fn [x] (+ x n)

let add5 (make_adder 5)
add5 37

map (fn [{:name n}] n) users
-> user (fn [{:name n :age a}] (format "{}:{}" n a))
```

- **First-class functions**: functions, built-ins, closures, type functions, partial applications, and protocol functions live in the same lexical scope as variables and can be bound with `let` or passed as callbacks:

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

## Type Functions, Protocols & Implementations (`impl`, `protocol`)

Type functions and protocol functions attach to types via `impl` using standard `defn` declarations and are referenced or invoked using dot-selector syntax (`[<module>/]<Type>.<func>`, `<Protocol>.<func>`, or `<val>.<func>`, which parse to the plain Lisp list `(. target func)`), strictly separate from keyword-based struct field access (`u :field` / `u :field val`):

- **Qualified type / protocol function call**: `User.greet u "hello"`, `Int.= 3 4`, `Printable.show u`, `m/User.greet u "hello"`
- **Value-first call (dot sugar)**: `u.greet "hello"` (fuses directly to `(User.greet u "hello")` with zero closure allocation), `3.= 4` (fuses to `(Int.= 3 4)`)
- **0-arg bare-line / parenthesized call**: `u.show` at line start (indented form) or `(u.show)` inline; bare `u.show` in value position (e.g. `let f u.show`) binds a first-class partial application `(Fn [] Str)` that evaluates `u` once eagerly
- **First-class partial & unbound functions**: `u.greet` (`(Fn [Str] Str)`), `1.=` (`(Fn [Int] Bool)`), `xs.count` (`(Fn [] Int)`), `User.show` (`(Fn [User] Str)`), `Printable.show` (`(ProtocolFn Printable.show)`)

Phase 2 records a `DotResolutionTable` side-table mapping checked dot expressions directly to their static targets (and concrete `ExactKey` / `DispatchKey` impl keys), so Phase 3 dispatches type and protocol calls in O(1) without runtime protocol scans.

### Type Functions (`impl Type`)

Define functions directly on any nominal `struct`, `type`, or `enum` (concrete or generic) without needing a protocol. Each function inside `impl Type` is declared with `anno` + `defn` (taking `Type` as argument 0):

```lisp
struct User {:name Str :age Int}

impl User
    anno label [User] Str
    defn label [u]
        format "{}({})" (u :name) (u :age)
    anno greet [User Str] Str
    defn greet [u prefix]
        ", ".join [prefix (u.label)]

let u (User {:name "alice" :age 30})
u.greet "hello"
User.greet u "hello"
(list u).map User.label
```

### Protocols & Explicit Implementations (`protocol` / `impl Protocol Type`)

Polymorphism across types is provided through `protocol` and `impl`. A `protocol` declares one or more type parameters and function signatures via `anno` (target type always at argument 0). An `impl` block implements every declared function with `defn` without repeating `anno`. Protocol functions are scoped to their protocol and target types rather than polluting the flat lexical namespace:

```lisp
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        n.to_str
    defn describe [n prefix]
        format "{}: Int({})" prefix n

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        format "{}: Str({})" prefix s

42.show
"hello".describe "tag"
(list 1 2 3).map Printable.show
```

Multi-parameter protocols are also supported (dispatching on the argument positions that reference protocol type parameters, with the primary dispatch type at argument 0):

```lisp
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        s.concat (n.to_str)

"v".merge 2
```

- **Strict nominal dispatch & no collisions**: a nominal `type` wrapping another type (e.g., `type SecretId Int`) does **not** inherit the underlying type's protocol implementations — it must opt in explicitly with `impl Printable SecretId`. Because struct fields use `:keyword` access (`u :name`) while type/protocol functions use `.` (`u.name`), fields and functions live in separate namespaces and may share the same name; a type function and a protocol function on the same type may not collide, and if two *different* protocols implement the same function name on one type, disambiguate with `ProtoA.fn x`.
- **Blanket / generic `impl` & coherence**: protocols support parameterized `impl` blocks with optional `where` constraints and recursive constraint discharge under strict non-overlap coherence (for example, `impl Printable (List a)` cannot coexist with an overlapping `impl Printable (List Int)`):

```lisp
struct Box [t] {:value t}

impl Printable (Box a)
    where (Printable a)
    defn show [b]
        "".join ["Box(" ((b :value).show) ")"]

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        match (xs.first)
            None
                ""
            (Some head)
                " ".join [(head.show) ((xs.rest).show)]

(Box {:value (list 1 2 3)}).show
```

- **Completeness & static verification**: every `impl` must implement all methods declared in the protocol with matching arities and statically verified return types.
- **1-parameter protocols as existential types**: a single-parameter protocol like `Printable` can be used directly in `anno` and `match` for single-dispatch methods (multi-position methods like `combine [a a] a` require a constrained generic with `where`):

```lisp
anno render_labeled [Printable Str] Str
defn render_labeled [x label]
    x.describe label
```

## Generics & `where` Constraints

`sero` supports **Elm-style rank-1 erased generics** (checked statically in Phase 2 with zero runtime overhead):

- **Capitalization rule**: `type`, `struct`, `enum`, `alias`, and `protocol` names must start with an uppercase letter (`A-Z`); lowercase symbols (`a-z`) in `anno` automatically introduce generic type variables.
- **Protocol constraints (`where`)**: constrain type variables with one or more `(Protocol ...)` clauses (indented or inline):

```lisp
anno id [a] a
defn id [x]
    x

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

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

## Variadic Arguments

Spread syntax `..` represents a trailing variadic parameter in type signatures (`anno f [..T] R` / `(Fn [..T] R)`) and parameter vectors (`[..xs]`):

```lisp
anno join_tagged [Str ..Str] Str
defn join_tagged [tag ..parts]
    match (parts.first)
        (Some first)
            ":".join [tag first]
        None
            tag

+ 1 2 3 4
join_tagged "env" "prod" "us-east"
```
