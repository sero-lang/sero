# Sero Cheat Sheet

A complete, single-page reference for writing idiomatic Sero (`.sr`) — built for both humans and LLMs.

---

## 1. Syntax Rules

- **4 spaces per indent level** (tabs are rejected). Each indent level opens a nested list.
- **No outer parens at top level:** write `1.+ 2`, not `(1.+ 2)`. Inline `(...)` works anywhere.
- **Leading `,`** continues the previous logical line without opening a new list (free alignment). Mid-line `,` is whitespace. `,` between digits groups numbers (`1,000,000`).
- **`;`** starts a line comment (swallows to EOL, including closing parens). **`;;`** (exact double semicolon at line start) is a **doc comment** attached to the next declaration or struct field.

```sero
;; Greets a person by name.
anno greet [Str] Str
defn greet [name]
    def prefix
        if (name.= "alice") "Yo" "Hello"
    format "{}, {}!" prefix name

greet "alice" ; => "Yo, alice!"
```

---

## 2. Three Separate Namespaces

| Syntax | Meaning | Examples |
|---|---|---|
| `:field x` / `:field x val` | Struct field read / immutable update (`get_in`, `assoc_in`, `update`, `update_in` for nested/transforms) | `(:name u)`, `(:age u 31)` |
| `x.fn` / `Type.fn` / `Proto.fn` | Method, static method, or protocol method | `u.greet "hi"`, `(xs.count)`, `Map.empty`, `((Map Str Int).empty)`, `Int.- 10 3` |
| `mod/member` | Module export | `os/args`, `m/User`, `m/User.greet` |

**0-arg dot call rule:** At the start of a line or inside parens, `xs.count` / `(xs.count)` **calls** `count`. In argument/value position, bare `xs.count` is a first-class `(Fn [] Int)` closure — wrap it in parens `(xs.count)` to invoke it!

---

## 3. Types, Structs, Enums & Wrappers

Capitalized names are types/protocols (`User`, `Option`, `Eq`); lowercase names in `anno` are generic type variables (`a`, `t`).

```sero
;; Nominal struct (derive [Eq ToStr] generates structural Eq & ToStr impls)
derive [Eq ToStr]
    struct User {:name Str :age Int}

;; Parameterized struct
struct Box [a] {:value a}

;; Tagged enum (variants are module-scoped; match is exhaustively checked)
derive [Eq ToStr]
    enum Status
        Pending
        Done Int
        Failed Str

;; Nominal single-value wrapper (distinct from Int; never auto-unwraps)
type UserId Int

;; Transparent type alias (compile-time only; supports recursive unions)
alias Tree [a] (Union a (List (Tree a)))

def u (User {:name "alice" :age 30})
def u2 (:age u 31)                   ; immutable copy; (:age u) is still 30
def raw (unwrap u)                   ; {:age 30 :name "alice"} (unnamed struct)
def id (UserId 7)
def n (unwrap id)                    ; 7 : Int
format "{} {}" (:age u2) n
```

- **Zero values:** Omitted primitive/collection fields default to `0`, `0.0`, `""`, `false`, `Nil`, `[]`, `()`, `Map{}`. **`enum` fields (including `Option`/`Result`/`Ordering`) and existential protocol fields have no zero value** and must be passed explicitly.
- **Prelude enums (always in scope):** `Option [a]` (`None`, `Some a`), `Result [t e]` (`Ok t`, `Error e`), and `Ordering` (`Less`, `Equal`, `Greater`).
- **No `Any` top type:** Use `enum` (closed sum), `Union` (ad-hoc sum), `Expr` (Lisp ASTs), or a 1-parameter `protocol` (existential).

---

## 4. Bindings, Control Flow & Pipelines

```sero
;; def: irrefutable lexical binding in current scope (exports at module top level)
def [x y] [10 20]
def {:name n} {:name "sero"}

;; let: scoped sequential bindings (shadows outer names, no leak)
def sum
    let [a (x.+ 1)
         b (a.+ y)]
        b

;; if: strict Bool condition; 1-armed if allowed only when body is Nil
def sign
    if (sum.> 0) "pos" "non-pos"

;; cond, and, or (strict Bool), -> (thread-first), ->> (thread-last)
def label
    cond
        (and (sum.> 0) (sum.< 100)) "small"
        true "other"

def v
    -> [1 2]
        .conj 3
        .map (fn [k] (k.* 10))
        .count

format "{} {} {} {}" n sign label v
```

**`try` — short-circuiting `Result` bindings (same `[pat expr ...]` shape as `let`):**

```sero
anno parse_sum [Str Str] (Result Int Str)
defn parse_sum [a b]
    try [x ((a.parse_int).ok_or "bad a")
         y ((b.parse_int).ok_or "bad b")]
        Ok (x.+ y)

parse_sum "10" "32" ; => (Ok 42)
```

---

## 5. Functions, Methods, Protocols & Generics

- Standalone `defn` / `fn` = **function**; `impl Type` with receiver at arg 0 = **method**; `impl Type` without receiver = **static method**; `protocol` / `impl Protocol Type` = **protocol method** (or **static protocol method** without receiver). Under the hood, all methods are first-class `Fn`s.
- Every `defn` needs an `anno` directly above it (except `defn` inside `impl Protocol Type`).
- `defn` is single-definition and fixed-arity (trailing `[..xs]` variadic allowed).
- `fn` infers parameter types bidirectionally from context (callbacks, return types, `->`).
- Parameter destructuring works uniformly in `def`, `let`, `defn`, `fn`: `_`, `{:k pat}`, `[a b]`, `(Wrapper pat)`.

```sero
struct Counter {:n Int}

; Methods & static methods (anno + defn; receiver at arg 0 = method)
impl Counter
    anno inc [Counter Int] Counter
    defn inc [{:n n} step]
        Counter {:n (n.+ step)}

; Protocol + impl + constrained generic
protocol Label [a]
    anno label [a] Str

impl Label Counter
    defn label [{:n n}]
        format "count={}" n

anno show_twice [a] Str
    where (Label a)
defn show_twice [x]
    format "{}/{}" (x.label) (x.label)

def c ((Counter {:n 1}).inc 4)
show_twice c ; => "count=5/count=5"
```

---

## 6. Pattern Matching (`match`)

Compile-time exhaustive on `enum`, `Union`, `Bool`, `List`, and open types (open types require `_` or a lowercase binding).

| Pattern | Matches |
|---|---|
| `1`, `"hi"`, `true`, `:ok`, `Nil`, `'sym`, `'()` | Literals & quoted atoms |
| `None`, `(Some x)`, `(Ok v)`, `(Rect w h)` | Enum variants (nested patterns allowed) |
| `(Int n)`, `(User u)`, `(Label x)` | Typed / nominal / 1-param protocol patterns |
| `(list)`, `(list a b)`, `(list h ..t)` | List destructuring (`..t` strictly trailing; `match` only) |
| `[a b]`, `[0 _]` | Fixed-length `Vec` destructuring |
| `{:k v}`, `{:code 0 :stdout s}` | Partial struct matching (nominal or unnamed) |
| `_` / `x` | Wildcard / catch-all (narrows residual `Union` type) |

```sero
anno sum_list [(List Int)] Int
defn sum_list [xs]
    match xs
        (list)
            0
        (list h ..t)
            h.+ (sum_list t)

sum_list (list 1 2 3 4) ; => 10
```

---

## 7. Macros (`defmacro`)

Macros expand before type checking and return either `Expr` (infallible) or `(Result Expr (Vec MacroError))` (fallible, returning `(Ok expr)` or `(Error [(MacroError {:msg Str :at Expr}) ...])`; omitting `:at` pins the call site `&form`). Use classic `(...)` inside quasiquote `` `(...) `` templates (`~x` unquotes, `~..xs` splices lists/vecs, `&form` holds the call list, `&doc` holds any preceding `;;` doc as `(Option Str)`, `source_loc` gives `{:line :col}`, `gensym` makes unique symbols).

```sero
defmacro unless [cond_expr ..body]
    `(if ~cond_expr Nil (do ~..body))

unless true Nil
```

---

## 8. Modules & Packages

<!-- doc:skip -->
```sero
import core/io [println]             ; selective import
import core/os                       ; binds final segment `os` -> os/args
import core/os sys                   ; explicit alias `sys` -> sys/args
import "./helpers" [fmt_err]         ; file-relative import (quoted ./ or ../)
```

`pkg.xdn` (pure XDN data, never evaluated; library modules live in `src/`, CLI entrypoint is root `main.sr`):

<!-- doc:skip -->
```sero
name "my_app"
uri "https://github.com/alice/my_app"

deps
    web {:git "github.com/bob/sero-web" :version "v0.2.1"}
    util {:path "../util"}
```

CLI: `sero` (REPL) · `sero file.sr [args]` · `sero run [file.sr|alias]` · `sero test [-v] [-run re]` · `sero pkg init|add|remove|sync|update|list` · `sero install <target>` · `sero uninstall <name>`.

---

## 9. Built-in Prelude & Standard Library Quick Table

### Always in Scope (Every `.sr` File & REPL)

- **Globals & Printing:** `print`/`println`/`eprint`/`eprintln [a] Nil where (ToStr a)` (also re-exported from `core/io`), `hash_combine [Int Int] Int`, `source_loc [Expr] {:line Int :col Int}`, `gensym [Str] Symbol`
- **Macros:** `cond`, `->`, `->>`, `and`, `or`, `derive [Eq Hash Ord ToStr ...]` (open dispatcher: unknown `Proto` / `mod/Proto` calls `__derive_Proto` / `mod/__derive_Proto`), `format`, `try`, `dbg` (`dbg expr` or `dbg expr label` -> stderr `[line:col] ... = val`, returns `val`)
- **Protocols:** `Eq` (`=`), `Ord` (`cmp`, defaulted `<`/`<=`/`>`/`>=`/`min`/`max`), `Hash` (`hash`), `ToStr` (`to_str`), `Empty` (`empty?`)
- **Prelude Enums & Error Structs:** `Option` (`None`, `Some`), `Result` (`Ok`, `Error`), `Ordering` (`Less`, `Equal`, `Greater`), `Utf8Error` (`:offset`, `.message`), `MacroError` (`:msg`, `:at`)
- **`Int`:** `.+`, `.-`, `.*`, `.quot`, `.rem`, `.mod` (`Option Int`), `.<`, `.<=`, `.>`, `.>=`, `.abs`, `.neg`, `.to_float`
- **`Float`:** `.+`, `.-`, `.*`, `./`, `.abs`, `.neg`, `.floor`, `.ceil`, `.round`, `.nan?`, `.inf?`, `.to_int` (`Option Int`)
- **`Bool`:** `.not`
- **`Str`:** `.count` (runes), `.empty?`, `.starts_with?`, `.ends_with?`, `.includes?`, `.blank?`, `.trim`, `.trim_prefix`, `.trim_suffix`, `.replace`, `.split`, `.split_once`, `.split_lines`, `.subs`, `.upper_case`, `.lower_case`, `.concat`, `.index_of`, `.join` (`",".join xs`), `.reverse`, `.parse_int`, `.parse_float`, `Str.from_codepoint`, `.to_bytes`
- **`Bytes`:** `Bytes.from_vec`, `.count`, `.empty?`, `.nth`, `.slice`, `.concat`, `.index_of`, `.to_utf8` (`Result Str Utf8Error`), `.to_utf8_lossy`
- **`Vec`:** `.count`, `.empty?`, `.nth`, `.assoc`, `.conj` *(appends)*, `.first`, `.rest`, `.last`, `.peek`, `.pop`, `.concat`, `.reverse`, `.take`, `.drop`, `.subvec`, `.sort` *(requires `Ord`)*, `.sort_by`, `.to_list`, `.map`, `.filter`, `.reduce`, `.each`
- **`List`:** `.count`, `.empty?`, `.nth`, `.first`, `.rest`, `.last`, `.conj` *(prepends)*, `.peek`, `.pop`, `.concat`, `.reverse`, `.take`, `.drop`, `.to_vec`, `.map`, `.filter`, `.reduce`, `.each`
- **`Map`:** `Map.empty`, `((Map K V).empty)`, `Map.from`, `.count`, `.empty?`, `.get`, `.has?`, `.assoc`, `.dissoc`, `.entries`, `.keys`, `.values`, `.merge` *(requires `Hash K`)*
- **`Option`:** `.some?`, `.none?`, `.unwrap_or`, `.map`, `.and_then`, `.ok_or`
- **`Result`:** `.ok?`, `.error?`, `.unwrap_or`, `.map`, `.and_then`, `.map_err`
- **`Symbol` / `Keyword` / `Struct`:** `Symbol.name`, `Keyword.name`, `Struct.entries`, `Struct.count`

### Standard Library Modules (`import core/<name>`)

| Module | Key Exports |
|---|---|
| `core/io` | `print`, `println`, `eprint`, `eprintln`, `IoError` (`.message`), `Reader`/`Writer`/`Closer`, `read_all`, `write_all`, `copy` (`src dst`), `BytesReader`, `BytesWriter` |
| `core/os` | `args [] (Vec Str)`, `env [Str] (Option Str)`, `Signal` (`SigInt`, `SigTerm`), `on_signal [(Vec Signal)] (Chan Signal)`, `exit [Int] Nil` |
| `core/fs` | `read_file`, `read_bytes`, `write_file`, `write_bytes`, `open`, `create` (`File` = `Reader`/`Writer`/`Closer`), `stat` (`FileInfo`), `exists?` (errors: `IoError`) |
| `core/time` | `now`, `monotonic_now`, `Duration` (`nanos`/`micros`/`millis`/`secs`, `.as_*`, `.add`/`.sub`/`.neg`/`.abs`), `Instant` (`from_unix_*`, `parse_rfc3339`/`parse_http_date`, `.format_*`, `.add`/`.sub`/`.diff`), `Mono` (`.elapsed`/`.diff`/`.add`) |
| `core/crypto` | `CryptoError` (`InvalidLength`, `EntropyFailed`, `.message`), `random_bytes`, `sha256`, `sha1`, `hmac_sha256`, `constant_time_eq` |
| `core/net` | `listen`, `dial`, `TcpListener` (`.accept`/`.addr`/`Closer`), `TcpConn` (`Reader`/`Writer`/`Closer`, `.remote_addr`/`.local_addr`, `.set_*_deadline`) |
| `core/tls` | `TlsClientConfig` (`default`), `TlsServerConfig`, `dial`, `wrap_client`, `listen`, `TlsListener`, `TlsConn` |
| `core/http` | `Headers`, `Body` (`EmptyBody`/`BytesBody`/`StreamBody`), `HttpError`, `Request`, `Response` (`text`/`bytes`/`stream`), `ServerConfig`, `serve`, `serve_listener`, `Client` (`default`/`new`/`.send`), `ClientConfig`, `ClientRequest`, `ClientResponse` |
| `core/json` | `JsonNull`/`Null`, untagged `alias Json`, `ToJson`/`FromJson` (`.to_json`, `Type.from_json`, `derive [json/ToJson json/FromJson]`), `ParseError`/`DecodeError`, `parse`/`parse_bytes`, `decode`/`decode_bytes`, `stringify`/`stringify_pretty` |
| `core/cli` | `parse_args`, `args`, `flags`, `kwargs`, `Flags` (`.has?`, `.count`, `.all`), `Kwargs` (`.get`, `.get_all`, `.keys`, `.entries`) |
| `core/cmd` | `$` (live stream), `$!` (capture `Result Output ExecError`), `command`, `run`, `exec`, `Command`, `Stdin`, `Output`, `ExecError` |
| `core/testing` | `describe`, `test`, `all`, `label`, `eq`, `neq`, `ok`, `is_false`, `is_none`, `pass`, `fail`, `run`, `report` |
| `core/conc` | `scope`, `spawn`, `try_spawn`, `spawn_ok`, `ensure`, `select`, `chan`, `atom`, `sleep`, `Scope`, `Task`, `Chan`, `Atom` (`.deref`/`.reset`/`.swap`), `SendError`, `TimeoutError`, `settle`, `all_or_errors`, `first_ok`, `race`, `timeout`, `retry`, `pmap` |
| `core/parser` | `parse [Str] (Result (List Expr) Str)` |

---

## 10. Common Mistakes (Especially for LLMs)

| Wrong | Right | Why |
|---|---|---|
| `(1.+ 2)` at top level | `1.+ 2` | Top-level forms omit outer parens |
| `defn add [x: Int] Int` | `anno add [Int] Int` then `defn add [x]` | Types go in `anno`, never inline on params |
| `user.name` or `user :name` for a struct field | `:name user` / `(:name user)` | Fields use keyword-first `:keyword`; `.` is for methods/protocols |
| `if x ...` where `x : Option` | `match x` or `if (x.some?) ...` | `if`, `and`, `or` require strict `Bool` |
| `map f xs`, `(+ a b)`, `(= a b)` | `xs.map f`, `a.+ b`, `a.= b` | Collection ops and `+`/`-`/`*`/`<`/`=` are methods / protocol methods |
| `format "{}" xs.count` | `format "{}" (xs.count)` | 0-arg dot calls in value position need parens |
| `def x (if flag 1)` | `if flag (println "hi")` | 1-armed `if` is only valid when body has type `Nil` |
| `User {:name "a"}` with `enum` field | Pass every `enum` / `Option` field explicitly | `enum` types have no implicit zero value |
| `'(1 2)` in `match` | `(list 1 2)` | Non-empty list patterns use `(list ...)`, not `'()` |
| `def (Some x) opt` | `match opt` | `def`/`let`/`defn` only accept irrefutable patterns |
| `;;` above `impl` / `if` / calls | `;` for ordinary comments | Exact `;;` is a doc comment checked against declarations |
| Tabs for indentation | 4 spaces per level | Tabs outside strings are a lexer error |
