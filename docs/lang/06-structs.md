# 6. Structs (`struct` & `{...}`)

Declare named records with `struct` (concrete or parameterized) using `:keyword` fields. Bare `{:field Type}` describes an unnamed structural record.

```clojure
struct User {
    :name Str
    :age Int
}

struct Box [t] {:value t}

def u (User {:name "alice" :age 30})
def u2 (:name u "alicia")    ; immutable shallow copy; (:name u) is still "alice"
def b (Box {:value 42})

[ (:name u) (:name u2) (:value b) ] ; => [ "alice" "alicia" 42 ]
```

- **Read a field:** `:name u` / `(:name u)` (chains naturally in `->` pipelines: `(-> u (:profile) (:city))`).
- **Update a field:** `:name u "alicia"` / `(:name u "alicia")` returns an updated shallow copy without mutating `u` (unlike Clojure, the second argument sets the field rather than providing a fallback).
- **Static keys only:** Field keys must be compile-time `:keyword` literals on concrete structs (call-head position only).

## Nested Access & Updates (`get_in`, `assoc_in`, `update`, `update_in`)

Four prelude macros make nested reads and immutable transforms concise while staying fully type-checked and evaluating each intermediate struct once:

```clojure
struct Address {:city Str}
struct Profile {:name Str :age Int :address Address}

def p (Profile {:name "alice" :age 30 :address (Address {:city "sydney"})})
def p2
    -> p
        update :age (fn [a] (a.+ 1))
        assoc_in [:address :city] "melbourne"
        update_in [:address :city] Str.upper_case

[ (get_in p [:address :city]) (get_in p2 [:address :city]) (:age p2) ]
; => [ "sydney" "MELBOURNE" 31 ]
```

## Zero-Value Defaults & Required `enum` / Protocol Fields

Omitted primitive and collection fields initialize to their zero values (`0`, `0.0`, `""`, `false`, `Nil`, `[]`, `()`, `Map{}`). **`enum` fields (including `Option`, `Result`, `Ordering`) and existential protocol fields have no zero value** and must always be passed explicitly.

```clojure
struct Config {
    :name Str
    :port Int
    :tags (Vec Str)
    :debug Bool
    :env (Option Str)
}

def cfg (Config {:name "app" :env None})
[ (:port cfg) (:tags cfg) (:debug cfg) ] ; => [ 0 [] false ]
```

## Unnamed Structs & `unwrap`

- `{:x Int :y Int}` matches unnamed struct literals with the exact same field set and is assignable to bare `Struct` / `Expr` (when all field types are `Expr`).
- Nominal `struct` values only match their own type (or protocols they implement). Use `(unwrap u)` to unpack a nominal `struct` into its underlying immutable unnamed record in O(1) without copying:

```clojure
struct User {:name Str :age Int}

def u (User {:name "alice" :age 30})
def raw (unwrap u)           ; {:age 30 :name "alice"}
def rebuilt (User raw)       ; User
[ (raw.count) (:name rebuilt) ] ; => [ 2 "alice" ]
```

## Opt-In `derive [Eq Hash Ord ToStr]`

Nominal `struct`s, `type`s, and `enum`s do not inherit `Eq`, `Hash`, `Ord`, or `ToStr` automatically. Wrap any definition in `derive [...]` with any subset of `Eq`, `Hash`, `Ord`, `ToStr` (in any order — `Eq` is emitted first when present so `Hash`/`Ord` super-constraints are satisfied) to generate structural implementations with automatic `where` constraints for generic types:

```clojure
derive [Eq Hash Ord ToStr]
    struct Output {
        :code Int
        :stdout Str
    }

derive [Eq ToStr]
    struct Box [a] {:val a}

def a (Box {:val (Output {:code 0 :stdout "ok"})})
def b (Box {:val (Output {:code 0 :stdout "ok"})})
[ (a.= b) (a.to_str) ] ; => [ true "(Box {:val (Output {:code 0 :stdout ok})})" ]
```

`derive` is also extensible: any protocol entry outside the four built-ins dispatches to a companion derive macro by convention (`mod/Proto` → `mod/__derive_Proto`, `Proto` → `__derive_Proto`), e.g. `derive [Eq ToStr json/ToJson]`.
