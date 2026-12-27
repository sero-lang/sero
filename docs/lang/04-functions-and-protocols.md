# 4. Functions & Protocols

## `anno` & `defn`

Every `defn` requires an immediately preceding `anno` declaring its parameter and return types (`anno name [ArgTypes...] ReturnType`). Bodies are statically type-checked at definition time.

- **Single-definition, fixed-arity:** a `defn` cannot be redefined in the same scope (except interactively in the REPL). Trailing variadic `[..xs]` is supported.
- **Uniform parameter destructuring:** `defn` and `fn` accept the same irrefutable patterns as `def` and `let` (`_`, `{:k pat}`, `[a b]`, `(Wrapper pat)`). Never write inline types on parameters.
- **Tail-call optimization (TCO):** tail-recursive `defn` calls run in O(1) stack space.

```clojure
struct User {:first Str :last Str}

anno full_name [User] Str
defn full_name [{:first f :last l}]
    " ".join [f l]

full_name (User {:first "Ada" :last "Lovelace"}) ; => "Ada Lovelace"
```

## Closures & Anonymous `fn`

Both `defn` and `fn` capture their lexical environment. `fn` infers parameter types bidirectionally from context (return types, higher-order calls like `.map`/`.reduce`, or `->` steps).

```clojure
anno make_adder [Int] (Fn [Int] Int)
defn make_adder [n]
    fn [x] (x.+ n)

def add5 (make_adder 5)
def nums [1 2 3]
nums.map add5 ; => [ 6 7 8 ]
```

## Variadic Parameters (`..`)

Prefix the last parameter type and name with `..` to accept zero or more trailing arguments as a `(List T)`:

```clojure
anno join_tagged [Str ..Str] Str
defn join_tagged [tag ..parts]
    format "{}: {}" tag (", ".join (parts.to_vec))

join_tagged "env" "prod" "us-east" ; => "env: prod, us-east"
```

## Dot Selectors: Calling vs. Partial Application

Sero has five callable kinds (with zero classes or OOP inheritance — under the hood, all methods are plain first-class `Fn`s):

| Kind | Where defined | How called |
|---|---|---|
| **function** | Standalone `defn` / `fn` | `full_name u` |
| **method** | `impl Type` (receiver `Type` at arg 0) | `u.greet "hi"` or `User.greet u "hi"` |
| **static method** | `impl Type` (no `Type` receiver at arg 0) | `User.new "alice" 30`, `Map.empty`, `((Map Str Int).empty)` |
| **protocol method** | `protocol` / `impl Proto Type` (type param at arg 0) | `x.show`, `Printable.show x`, `Int.to_str 42` |
| **static protocol method** | `protocol` / `impl Proto Type` (no type param in args) | `Int.zero`, `((Box Int).zero)`, `a.zero` (with `where`) |

Methods and protocol methods are invoked or referenced with `.` (strictly separate from `:keyword` struct fields):

- **Value-first call:** `u.greet "hello"`, `10.- 3`, `3.= 4`
- **Qualified call:** `User.greet u "hello"`, `Int.- 10 3`, `Printable.show u`, `m/User.greet u "hello"`
- **0-arg calls:** `xs.count` at line start or `(xs.count)` inline **calls** the method. Bare `xs.count` in argument/value position creates a first-class `(Fn [] Int)` closure (evaluating `xs` once eagerly).
- **First-class partials & unbound methods:** `u.greet : (Fn [Str] Str)`, `1.= : (Fn [Int] Bool)`, `User.label : (Fn [User] Str)`, `Printable.show`.

```clojure
def xs [1 2 3]
def get_count xs.count       ; (Fn [] Int)
def eq1 1.=                  ; (Fn [Int] Bool)
[(get_count) (eq1 1) (xs.count)] ; => [ 3 true 3 ]
```

## Methods & Static Methods (`impl Type`)

Attach **methods** or **static methods** directly to any nominal `struct`, `type`, or `enum` (concrete or generic). Each definition needs `anno` + `defn`: when parameter 0 is the target type, it is a **method** callable on a value (`u.greet "Hello"`) or qualified (`User.greet u "Hello"`); otherwise it is a **static method** called only via `Type.fn` or `((Type Args...).fn)` (never on a value).

```clojure
struct User {:name Str :age Int}

impl User
    anno new [Str Int] User
    defn new [name age]
        User {:name name :age age}

    anno label [User] Str
    defn label [u]
        format "{}({})" (:name u) (:age u)

    anno greet [User Str] Str
    defn greet [u prefix]
        format "{}, {}" prefix (u.label)

def u (User.new "alice" 30)
def users [u]
[(u.greet "Hello") (users.map User.label)]
; => [ "Hello, alice(30)" [ "alice(30)" ] ]
```

## Protocols (`protocol` & `impl Protocol Type`)

`protocol` declares polymorphic signatures (primary dispatch type at argument 0), and may optionally include **default method implementations** (`defn` directly after an `anno` inside `protocol`). `impl Protocol Type` implements every required method with `defn` (without repeating `anno`) and inherits defaults unless overridden.

```clojure
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str
    defn describe [x prefix]
        format "{}: {}" prefix (x.show)

impl Printable Int
    defn show [n]
        n.to_str

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        format "{}: Str({})" prefix s

[ (42.show) (42.describe "tag") ("hi".describe "tag") ([1 2 3].map Printable.show) ]
; => [ "42" "tag: 42" "tag: Str(hi)" [ "1" "2" "3" ] ]
```

Multi-parameter protocols dispatch on all positions referencing protocol type parameters:

```clojure
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        s.concat (n.to_str)

"v".merge 2 ; => "v2"
```

### Blanket `impl`s, Coherence & Nominal Isolation

- **Blanket `impl`:** Parameterized impls support `where` constraints and recursive discharge under strict non-overlap coherence (e.g. `impl Printable (List a)` cannot coexist with an overlapping `impl Printable (List Int)`).
- **Nominal isolation:** `type SecretId Int` never inherits `Int`'s impls — opt in explicitly via `impl`.
- **Disambiguation:** If two protocols define the same method name on one type, qualify with `ProtoA.fn x`.
- **Existential 1-parameter protocols:** Use a 1-parameter protocol directly as a type in `anno` or `match` for single-dispatch methods (multi-position methods like `combine [a a] a` require a `where`-constrained generic).

```clojure
struct Box [t] {:value t}

protocol Render [a]
    anno render [a] Str

impl Render Int
    defn render [n]
        n.to_str

impl Render (Box a)
    where (Render a)
    defn render [{:value v}]
        format "Box({})" (v.render)

anno show_any [Render] Str
defn show_any [x]
    x.render

show_any (Box {:value 7}) ; => "Box(7)"
```

## Generics & `where` Constraints

Types and protocols start with an uppercase letter (`A-Z`); lowercase symbols (`a-z`) in `anno` introduce rank-1 erased generic type variables. Constrain them with `where`. Protocols also support super-constraints (`where`) and method-level generics.

```clojure
anno id [a] a
defn id [x]
    x

protocol Combinable [a]
    anno combine [a a] a

impl Combinable Str
    defn combine [a b]
        a.concat b

anno double_val [a] a
    where (Combinable a)
defn double_val [x]
    x.combine x

protocol Sortable [a]
    where (Eq a)
    anno sort_key [a] Int

[ (id 42) (double_val "ha") ] ; => [ 42 "haha" ]
```

### Static Protocol Methods

1-parameter protocols can also declare **static protocol methods** whose argument list does not mention the protocol type parameter `a` (for example `Default` or `core/json.FromJson`). Invoke them via `Type.fn`, `(Container Arg).fn`, or `a.fn` inside `where`-constrained generics and blanket `impl`s (Phase 2 automatically passes witness dictionaries to Phase 3):

```clojure
derive [Eq ToStr]
    struct Box [a] {:val a}

protocol Default [a]
    anno zero [] a

impl Default Int
    defn zero []
        0

impl Default (Box a)
    where (Default a)
    defn zero []
        Box {:val (a.zero)}

[ (Int.zero) (((Box Int).zero).to_str) ] ; => [ 0 "(Box {:val 0})" ]
```
