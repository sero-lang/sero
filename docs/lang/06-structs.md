# 6. Structs (`struct` & `{...}`)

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
let updated (user :name "alicia")
get_name updated

let b (Box {:value 42})
b :value
```

- **Get a field**: `user :name` (supports threading like `(-> user :profile :city)`)
- **Set a field**: `user :name "alicia"` (returns an updated shallow copy without mutating `user`, enabling immutable chaining like `((user :name "alicia") :age 31)` and `->` pipelines)
- **Static keyword literals only**: field keys must be compile-time `:keyword` literals on concrete structs; dynamic keyword variables and field access on untyped `Struct` are rejected statically.
- **Zero-value defaults & required `enum` fields**: primitive/collection fields omitted during construction are populated with their type's zero value (`0` for `Int`, `""` for `Str`, `false` for `Bool`, `Nil` for `Nil`, `[]` for `Vec`, `()` for `List`). `enum` types (including `Option` and `Result`) have **no implicit zero value** and must be explicitly provided when constructing a struct:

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

- **Exact field sets for unnamed structs**: `{:x Int :y Int}` matches unnamed struct literals with the exact same field set and is assignable to bare `Struct` / `Expr` (when all field types are assignable to `Expr`), while nominal `struct` values only match their own nominal type (or protocols they `impl`).
- **Unpacking to an unnamed struct (`unwrap`)**: `(unwrap u)` extracts a nominal `struct`'s underlying immutable unnamed record (`{:name Str :age Int}` for `User`, or `{:value Int}` for `(Box Int)`) in O(1) without copying — useful for passing `Expr`-valued records to `Struct`-accepting primitives, inspecting `.entries`, or structural `Eq` / `ToStr`:

```lisp
let u (User {:name "alice" :age 30})
let raw (unwrap u)        ; {:age 30 :name "alice"} : {:age Int :name Str}
let rebuilt (User raw)    ; User
```

- **Opt-in structural equality & string formatting (`derive [Eq ToStr]`)**: nominal `struct`s, `type`s, and `enum`s do not inherit `Eq` or `ToStr` automatically. Wrap a definition in `derive [Eq]`, `derive [ToStr]`, or `derive [Eq ToStr]` (from `core/macros.sr`, auto-imported in the REPL) to generate structural `impl` blocks (with `where (Eq a)` / `where (ToStr a)` constraints for parameterized types):

```lisp
import core [derive]

derive [Eq ToStr]
    struct Output {
        :code Int
        :stdout Str
    }

derive [Eq ToStr]
    struct Box [a] {:val a}
```
