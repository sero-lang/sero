# Sero JSON Redesign & Extensible `derive` (`alias Json`, `ToJson`, Go Shims, & Planned `FromJson`)

**Status:** Implemented (Phase 1 & Phase 2 completed 2026-12-22).

This document records the redesign of `core/json` — replacing the tagged `enum Json` (`JsonObject`, `JsonStr`, ...) with an untagged recursive `alias Json`, adding direct-to-`Str` `protocol ToJson`, introducing an open Rust-style `derive` dispatcher in `core/macros.sr`, backing `core/json` with native Go shims per [performance.md](performance.md), and laying out Phase 2 (`FromJson` via associated protocol methods and dictionary passing).

---

## Motivation & Problem Statement

The initial Stage 3 `core/json` implementation ([web-core.md](web-core.md)) shipped a pure-Sero RFC 8259 parser and serializer over a tagged 7-variant `enum Json`:

```lisp
enum Json
    JsonNull
    JsonBool Bool
    JsonInt Int
    JsonFloat Float
    JsonStr Str
    JsonArray (Vec Json)
    JsonObject (Map Str Json)
```

Real-world API usage and benchmarking ([performance.md](performance.md)) exposed three issues:

1. **Verbose outbound construction:** Even a tiny API response required manually building a `Map` and wrapping every value in `Json*` constructors (`JsonObject (Map.from [["name" (JsonStr "sero")] ["stage" (JsonInt 3)]])`) rather than serializing domain `struct`s or `(Map Str v)` directly.
2. **Unnecessary runtime overhead & allocations:**
   - Pure-Sero byte scanning, string escaping, and `Map` key sorting made 46-byte `GET /health` JSON (21.1k req/s) **2.3× slower** than rendering a full HTML page (48.6k req/s, which uses Go-backed `format` and `Str.join`).
   - Building an intermediate `JsonObject` `Map` + `Json*` wrappers just to serialize a known `struct` allocates, hashes, and sorts keys that were already statically known at compile time.
3. **Redundant wrappers on dynamic JSON:** Unlike Rust (which lacks untagged unions and therefore *must* wrap `serde_json::Value` in an `enum`), Sero already has **untagged recursive `Union` aliases** (e.g. `alias Tree [a] (Union a (List (Tree a)))`). Plain `(Map Str Json)`, `(Vec Json)`, and primitives can represent dynamic JSON directly without `JsonObject` / `JsonStr` / `JsonInt` / `JsonFloat` / `JsonBool` / `JsonArray`.

### Why `Struct` + `Map` Alone Don't Replace Dynamic `Json`
- **No `Any`:** Sero has no universal top type ([remove-any.md](remove-any.md)).
- **`Struct` has static `:keyword` keys** and bare `Struct` only accepts `Expr`-valued fields — it cannot represent arbitrary runtime JSON string keys (e.g. `"content-type"`, `"first name"`, `""`) or unknown schemas.
- **`(Map Str v)` is homogeneous in `v`** — it can hold mixed JSON value types (`{"name": "sero", "age": 3}`) only when `v` is a sum type (`Json`).

Combining **untagged `alias Json`** (for dynamic JSON & parsing) with **`protocol ToJson`** (for direct `struct` and `(Map Str v)` serialization) eliminates `JsonObject` and all value wrappers while keeping both typed and dynamic JSON first-class.

---

## Core Design Decisions

### 1. Untagged `alias Json` + Dedicated `enum JsonNull`
Replace `enum Json` in `core/json` with a dedicated 1-variant `JsonNull` and a transparent recursive `Union` alias:

```lisp
derive [Eq Hash Ord ToStr]
    enum JsonNull
        Null

alias Json (Union JsonNull Bool Int Float Str (Vec Json) (Map Str Json))
```

- **Preserves `Nil`-is-void invariant ([decisions.md](decisions.md)):** `Nil` stays strictly for side-effecting/void expressions and never represents JSON `null` or data absence. All other 6 JSON types (`Bool`, `Int`, `Float`, `Str`, `(Vec Json)`, `(Map Str Json)`) stay completely unwrapped. Because Sero's `enum` variant names cannot equal the `enum` type name, the type is `JsonNull` and its single unit variant is `Null` (`json/Null`).
- **Preserves missing-key vs explicit `null` distinction:** Because `Map.get` returns `(Option Json)` (never nullable `Nil`), dynamic object lookups remain unambiguous:
  ```lisp
  ; Input JSON: {"name": "alice", "email": null}
  ; m : (Map Str Json)
  m.get "name"   ; => (Some "alice")
  m.get "email"  ; => (Some Null)   ; key exists, value is null
  m.get "phone"  ; => None          ; key is missing
  ```
- **Small typechecker enablers for `alias Json`:**
  1. **`(Map m)` pattern narrowing in `match` (`typechecker/match.go`):** Extend `narrowContainerPattern` (which already handles `(List xs)` and `(Vec xs)` on unions like `Tree`) to also narrow `(Map m)` against `*ast.MapType` variants in a `Union`, so `(Map m)` on `Json` binds `m : (Map Str Json)` directly and counts toward exhaustiveness.
  2. **Single-parameter `Union` protocol call dispatch (`typechecker/protocol_call.go`):** `typechecker/constraints.go` already discharges any 1-parameter protocol coinductively across `Union` variants when every variant implements the protocol. Relaxing `typechecker/protocol_call.go` (currently restricted to built-in `ToStr`/`Hash`) so any 1-parameter single-dispatch protocol with a consistent return type can be called directly on a `Union` lets `j.to_json` work directly on `Json` (and on user `Union`s).

### 2. Direct-to-`Str` `protocol ToJson [a]` in `core/json`
Define `ToJson` in `core/json` returning `Str` directly rather than an intermediate `Json` tree:

```lisp
protocol ToJson [a]
    anno to_json [a] Str
```

- **Why `Str` instead of `Json`:**
  - Serializing a nominal `struct` writes straight into a single flat `"".join [...]` with compile-time-sorted literal keys and Go-backed string quoting — **zero intermediate `Map` allocation, zero key hashing, zero runtime key sorting**.
  - Compiles cleanly in Stage 3 (VM) and Stage 4 (Go transpiler) to direct struct field reads without reflection.
  - `stringify : (Fn [Json] Str)` and `stringify_pretty : (Fn [Json Int] Str)` remain in `core/json` for formatting dynamic `Json` values (including pretty-printing).
- **Standard `core/json` implementations:**
  - `JsonNull` → `"null"`
  - `Bool` → `"true"` / `"false"`
  - `Int` → `n.to_str`
  - `Float` → `"null"` when `NaN` or `±Inf`, else `f.to_str` (preserving existing RFC 8259 behavior)
  - `Str` → Go-backed RFC 8259 string quoting (`__json_quote_str`)
  - `(Vec a) where (ToJson a)` → `"[...]"`
  - `(Option a) where (ToJson a)` → `None` emits `"null"`, `(Some x)` emits `x.to_json`
  - **`(Map Str v) where (ToJson v)`** → sorted-key JSON object `"{...}"`
- **Strict `Str` keys on `Map`:** Only `(Map Str v)` implements `ToJson`. Non-string-keyed maps like `(Map Int User)` are rejected at compile time (JSON object keys must be strings).
- **No unnamed `{:k v}` struct JSON serialization:** Unnamed ad-hoc structs do **not** implement `ToJson`. Callers use either a nominal `struct` (with `derive [json/ToJson]`) or `(Map Str v)`. This keeps `typechecker/` free of JSON-specific unnamed-struct hooks and encourages explicit domain schemas.
- **`Option` default (`None` → `"null"`) & future `omitempty`:**
  - Defaulting `None` to `"null"` matches Rust `serde_json`, works uniformly inside `Vec` and `Map`, and keeps derived `struct` serialization a branchless `"".join [...]`.
  - Users needing key omission for sparse/PATCH payloads can write a manual `impl json/ToJson PatchUser` today; an additive wrapper (e.g. `OmitNone [a]`) or macro option can be added later without breaking existing wire formats.

### 3. Open Rust-Style `derive` Dispatcher (`core/macros.sr`) + `json/__derive_ToJson`
Instead of hardcoding JSON knowledge inside `core/macros.sr`, generalize [`derive`](../../core/macros.sr) into an open dispatcher modeled on Rust's extensible `#[derive(...)]`:

- **Existing `(Symbol s)` constructor:** Sero already provides the dynamic `(Symbol s)` AST constructor (`evaluator/apply.go` + `typechecker/call.go`), so `core/macros.sr` builds derived macro symbols directly without adding a redundant `Symbol.from_str` method.
- **Open dispatch rule in `core/macros.sr`:**
  - Built-in prelude protocols (`Eq`, `Hash`, `Ord`, `ToStr`) keep their existing handlers (still emitting `Eq` first when present for super-constraint ordering).
  - Any other entry in `derive [...]` dispatches to a companion derive macro by convention, passing the exact protocol symbol written by the user (`proto_sym`) so aliased imports (`import core/json j` + `derive [j/ToJson]`) work cleanly:
    - Qualified `mod/Proto` (e.g. `json/ToJson`, `j/ToJson`, `core/json/ToJson`) → expands to `(mod/__derive_Proto mod/Proto def_form)`
    - Unqualified `Proto` (e.g. `ToJson` in the defining module or explicitly imported) → expands to `(__derive_Proto Proto def_form)`
  - `core` remains 100% JSON-free, and any stdlib or external package (`toml`, `yaml`, `sql`, `validator`) can plug into `derive [Eq ToStr pkg/MyProto]` automatically.
- **`core/json`'s `__derive_ToJson` macro:**
  - **Nominal `struct`** (concrete and parameterized `struct Page [a]`): inspects the compile-time field map `{:k Type ...}`, strips `:`, sorts keys lexicographically at Phase 1, pre-escapes key literals, and emits `impl json/ToJson Target [where (json/ToJson a) ...]` with a single flat `"".join [...]` calling `((. json/ToJson to_json) (v :field))`.
  - **Nominal `type`** (concrete and parameterized `type UserId Int`): emits a transparent wrapper impl delegating to `((. json/ToJson to_json) (unwrap v))`.
  - **User `enum`s:** Not auto-derived in Phase 1 — `__derive_ToJson` rejects `enum` with a clear macro error directing users to write an explicit `impl json/ToJson MyEnum`, avoiding locking in an opinionated tagged-enum JSON wire format before real-world usage settles it.

### 4. Native Go Shims for `core/json` ([performance.md](performance.md) Stage 1)
Move hot RFC 8259 byte scanning and string escaping behind private Go native shims registered via `evaluator.RegisterNativeModulePreloader` (matching `core/http`, `core/crypto`, `core/fs`, `core/conc`), keeping the public `.sr` API 100% host-agnostic:

- `__json_parse_bytes : (Fn [Bytes] (Result Json ParseError))`
  - Dedicated lightweight Go RFC 8259 scanner (preserving exact `int64` `Int` vs `float64` `Float` without Go `json.Unmarshal`'s lossy `float64` coercion).
  - Preserves strict UTF-8 / UTF-16 surrogate pair decoding, exact `ParseError` (`:message`, `:offset`, `:line`, `:col`), and max nesting depth 512.
  - Constructs plain Sero AST nodes (`JsonNull`, `*ast.Boolean`, `*ast.Number`, `*ast.Float`, `*ast.String`, `*ast.Vector`, `*ast.Map`) directly — zero `Json*` enum wrapper allocations.
- `__json_quote_str : (Fn [Str] Str)` — fast-path Go RFC 8259 string escaping used by `impl ToJson Str`.
- `__json_stringify : (Fn [Json] Str)` and `__json_stringify_pretty : (Fn [Json Int] Str)` — Go-backed deterministic sorted-key serialization for dynamic `Json` (with `NaN`/`±Inf` → `"null"`).

`parse : (Fn [Str] (Result Json ParseError))` delegates directly to `__json_parse_bytes (s.to_bytes)`.

### 5. Phase 2 Preview — Associated Protocol Methods, Dictionary Passing, & `FromJson`
Typed JSON decoding (`FromJson`) is intentionally sequenced as **Phase 2** rather than shipping an Elm-style manual `Decoder` combinator API we would later want to replace:

- **Why not Elm-style `Decoder` combinators:** For nested types like `(Map Str (Page User))`, manual combinators force call-site boilerplate (`D.decodeString (D.dict (pageDecoder userDecoder)) s`) that exists in Elm only because Elm lacks macros and protocols.
- **Why Rust-style `protocol FromJson [a]` requires Phase 2 core work:**
  ```lisp
  protocol FromJson [a]
      anno from_json [Json] (Result a DecodeError)
  ```
  1. **Associated (receiver-less) protocol methods:** Today `typechecker/protocol.go` requires the protocol type parameter `a` in argument 0. Allowing `len(dispatchIndices) == 0` (callable via `User.from_json j` and `((Map Str (Page User)).from_json j)`, disallowed on existential protocols) enables constructor/factory protocols.
  2. **Phase 2→3 dictionary passing (witness tables):** Because Sero currently erases generics after Phase 2, `impl FromJson (Vec a) where (FromJson a)` has no runtime value of type `a` to dispatch on. Lowering `where (Proto a)` constraints into hidden runtime dictionary parameters (already planned for `ir/` in [performance.md](performance.md#L108)) solves `FromJson` cleanly and also unlocks `Default`, `FromStr`, `Monoid`, and faster static dispatch for `Eq`/`Ord`/`Hash`/`ToStr`.
- **Clean decoupling with Phase 1 Go `parse`:** Layer 1 (`__json_parse_bytes`) parses raw bytes into untagged `Json` at native Go speed without knowing anything about protocols or dictionaries; Layer 2 (`FromJson.from_json`) validates and constructs typed `struct`/`Map`/`Vec` values on top of that `Json` (with a convenience `json/decode_str` chaining `parse` → `from_json`).

---

## Surface Examples

### Phase 1: `derive [json/ToJson]`, `(Map Str v)`, and Untagged `alias Json`

```lisp
import core/json

derive [Eq ToStr json/ToJson]
    struct User {
        :name Str
        :age Int
        :email (Option Str)
        :tags (Vec Str)
    }

derive [Eq ToStr json/ToJson]
    struct Page [a] {
        :items (Vec a)
        :total Int
    }

def alice (User {:name "alice" :age 30 :email None :tags ["admin"]})
alice.to_json
; => "{\"age\":30,\"email\":null,\"name\":\"alice\",\"tags\":[\"admin\"]}"

def pages (Map.from [["admins" (Page {:items [alice] :total 1})]])
pages.to_json
; => "{\"admins\":{\"items\":[{\"age\":30,\"email\":null,\"name\":\"alice\",\"tags\":[\"admin\"]}],\"total\":1}}"

; Dynamic / untyped JSON — zero JsonObject / JsonStr / JsonInt wrappers:
def parsed (json/parse "{\"name\":\"sero\",\"stage\":3,\"email\":null}")
match parsed
    (Ok (Map m))
        ; m : (Map Str Json)
        [(m.get "name") (m.get "email") (m.get "missing")]
        ; => [ (Some "sero") (Some Null) None ]
    _
        []
```

### Phase 2 Preview: `protocol FromJson [a]` (After Associated Protocol Methods + Dictionary Passing)

```lisp
import core/json

derive [Eq ToStr json/ToJson json/FromJson]
    struct User {:name Str :age Int :email (Option Str) :tags (Vec Str)}

derive [Eq ToStr json/ToJson json/FromJson]
    struct Page [a] {:items (Vec a) :total Int}

; Type-directed nested decoding:
try [raw (json/parse body)]
    (Map Str (Page User)).from_json raw
```

---

## Staged Implementation Plan

### Phase 1 — `alias Json`, Go Shims, `ToJson`, & Open `derive` *(Completed)*
1. **Small language & typechecker enablers:**
   - [x] Reused existing `(Symbol s)` dynamic AST constructor (no redundant `Symbol.from_str` needed).
   - [x] Added `(Map m)` container narrowing in `typechecker/match.go` (plus exhaustiveness tests).
   - [x] Generalized single-parameter `Union` protocol call & selector resolution in `typechecker/selector.go` (`resolveUnionProtocolSig`), added coinductive cycle guard in `typechecker/unify.go` (`unifyUnion`), and fixed coinductive union boundary `visited` reset in `typechecker/constraints.go`.
2. **Open `derive` dispatcher (`core/macros.sr`):**
   - [x] Updated `derive` in `core/macros.sr` to keep `Eq`/`Hash`/`Ord`/`ToStr` built in and dispatch unknown entries (`mod/Proto` → `mod/__derive_Proto mod/Proto def_form`, `Proto` → `__derive_Proto Proto def_form`).
   - [x] Added tests in `core/macros_test.sr` and `evaluator/eval_tostr_test.go` for custom local and unknown derive macros.
3. **Go-backed native `core/json` shims (`evaluator/json.go`, `evaluator/json_parse.go`):**
   - [x] Implemented RFC 8259 Go parser (`__json_parse_bytes` returning `Result Json [Str Int Int Int]` with `Int`/`Float` fidelity, surrogate pairs, strict UTF-8, depth 512, exact line/col/offset) constructing plain Sero AST nodes + `Null`.
   - [x] Implemented `__json_quote_str`, `__json_stringify`, `__json_stringify_pretty`, and `__json_macro_error` in Go with deterministic sorted keys and `NaN`/`±Inf` → `"null"`.
   - [x] Registered the native preloader for `core/json` alongside `core/http` / `core/crypto` / `core/fs`.
4. **Redesign `core/json/*.sr`:**
   - [x] Replaced `enum Json` with `enum JsonNull` (`Null`) + `alias Json (Union JsonNull Bool Int Float Str (Vec Json) (Map Str Json))` in `core/json/json.sr`.
   - [x] Defined `protocol ToJson [a]` (`anno to_json [a] Str`) and impls for `JsonNull`, `Bool`, `Int`, `Float`, `Str`, `(Vec a)`, `(Option a)`, and `(Map Str v)` in `core/json/to_json.sr`.
   - [x] Implemented `defmacro __derive_ToJson [proto_sym def_form]` for concrete/generic nominal `struct` (compile-time-sorted keys → flat `"".join [...]`) and nominal `type` (rejecting `enum` with a clear message).
   - [x] Kept `parse`, `parse_bytes`, `stringify`, `stringify_pretty`, and `ParseError` wired to the Go shims (removing legacy `core/json/parse.sr` and `core/json/stringify.sr`).
5. **Update callers, tests, and docs:**
   - [x] Migrated `core/json/json_test.sr`, `core/http/http_test.sr`, `evaluator/eval_json_test.go`, `docs/std/web.md`, `docs/cheatsheet.md`, `docs/lang/06-structs.md`, `readme.md`, and `llms.txt`.
   - [x] Verified full `lake check` (`gofmt`, `go vet`, `go test ./...`, `sero test`) and `go test . -run TestDocExamples`.

### Phase 2 — Associated Protocol Methods, Dictionary Passing, & `FromJson` *(Completed)*
- [x] Relaxed `typechecker/protocol.go` & `evaluator/protocol.go` to allow associated (receiver-less) protocol methods on 1-parameter protocols (`len(dispatchIndices) == 0`, disallowed on existential protocols and value receivers), resolved via `Type.fn` / `(Type Args...).fn` / `a.fn` in `typechecker/selector.go` & `typechecker/dict.go`, and preserved defining-module types across qualified imports via `ProtocolMethodSpec.TemplateSig`.
- [x] Implemented Phase 2→3 witness dictionary passing (`ast/dict.go`, `typechecker/dict.go`, `evaluator/dict.go`) for `where (Proto a)` generic functions, blanket `impl`s, super-constraints, and higher-order uses (`BoundArgsExpr`/`BoundArgsFn`, `DictExpr`, `DictMethodExpr`).
- [x] Added `DecodeError` (`.message`, `.at_field`, `.at_index`), `protocol FromJson [a]` (`anno from_json [Json] (Result a DecodeError)`), built-in `core/json` impls (`JsonNull`, `Bool`, `Int`, `Float`, `Str`, `Json`, `(Vec a)`, `(Option a)`, `(Map Str v)`), `json/__derive_FromJson` (for nominal `struct` & `type`, with missing `(Option t)` defaulting to `None`), and convenience `decode` / `decode_bytes` helpers in `core/json/json_from.sr`.
