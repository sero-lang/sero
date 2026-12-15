# `sero` Web, HTTP & Networking Core Foundations

**Status:** Implemented (All 4 stages complete).

This document defines the minimal language-core primitives and `core/*` stdlib contracts required to run web applications, make HTTP requests, and let external `sero` packages and web frameworks live cleanly outside `core/`.

---

## Goals & Non-Goals

### Goals
- Provide the **minimal, host-agnostic primitives** needed to build web servers, HTTP clients, and network protocols (DB drivers, WebSockets, SSE) in `sero`.
- Keep **all web frameworks, routers, templates, sessions, and ecosystem packages strictly outside `core/`**, distributed as independent git-backed `sero` modules.
- Preserve `sero`'s core guarantees throughout: **no `Any`**, **immutable values by default**, **colorless structured concurrency (`TaskCtx`)**, **zero Go FFI leaking into user `.sr` code**, and **clean future self-hosting** (Go transpiler or native OS syscalls).

### Non-Goals (Strictly Outside `core/`)
- Web frameworks, HTTP routers, middleware stacks, HTML templating/escaping, sessions, cookies, CSRF, JWTs, OAuth, URL/query/form/multipart parsers, Base64/Hex encodings, WebSockets, SSE helpers, database drivers, ORMs, and schema-level JSON decoders / `derive [FromJson ToJson]`.

---

## Architectural Principles

### 1. Host-Agnostic `core/*` Boundary (No User-Facing Go FFI)
- User `.sr` code never calls Go methods or imports Go packages directly.
- OS/host heavy lifting sits strictly behind private `__...` Go shims injected via `evaluator.RegisterNativeModulePreloader`, wrapped in idiomatic, immutable-at-the-boundary `sero` types and `Result` APIs (the pattern already used by `core/fs`, `core/os`, `core/cmd`, and `core/conc`).
- Everything pure (JSON, URLs, routing, middleware, cookies, query strings, HTML) is written in pure `sero`.
- When `sero` later self-hosts (compiling `.sr` to Go or native code), private host shims can be swapped out without breaking user code or external frameworks.

### 2. Layered Bottom-Up Networking Foundation
Following Go's layered networking architecture (`io` → `net` → `crypto/tls` → `net/http`):
1. **`core/io` streams (`Reader`, `Writer`, `Closer`) + `Bytes`:** Universal byte-stream glue for sockets, TLS, files, and HTTP bodies.
2. **`core/net` (TCP sockets) + `core/tls` (TLS over sockets):** Universal transport foundation so external packages can also build non-HTTP protocols (Postgres, Redis, WebSockets, custom TCP) in pure `sero`.
3. **Thin Go-backed `core/http` shim:** Exposes minimal, framework-free HTTP/1.1 + HTTP/2 client and server transport immediately (reusing Go's `net/http`, TLS, and connection pooling) behind a host-agnostic `sero` contract that can later be reimplemented in pure `sero` over `core/net` + `core/tls`.

### 3. Immutability by Default for Concurrency & Web Security
- Unlike single-threaded Node.js, `sero` executes concurrent requests on multi-threaded Go goroutines (`core/conc`). Keeping `Bytes`, `Vec`, `Map`, and `Struct` 100% immutable eliminates concurrent data races, TOCTOU bugs after middleware validation, and cross-request header/cache poisoning.
- `Bytes` supports O(1) zero-copy slicing over shared immutable backing buffers; a scoped `ByteBuilder` will only be added if profiling later demonstrates a hot-loop bottleneck. Future compiled/refcounted backends can apply COW/FBIP without changing `.sr` semantics (see [decisions.md](decisions.md)).

### 4. Typed Middleware Without `Any`
- `sero`'s existing type system (lexical closures, bidirectional `fn` inference, rank-1 generics with `where`, nominal types, existential 1-parameter protocols) already supports typed web middleware without `Any` or untyped request bags (`req.locals` / `context.WithValue`).
- External frameworks pass app dependencies via closures and type request-scoped context via generic wrappers (e.g. `struct Context [a] {:req Request :state a}`) and handler transforms `(Fn [(Context b)] Response) -> (Fn [(Context a)] Response)` (Gleam Wisp / Axum style).

---

## Core Design Decisions

### 1. Immutable `Bytes` Core Type & Fast Byte-Level Parsing *(Implemented)*
Today `sero` includes rune-indexed UTF-8 `Str` (`Str.subs` is O(n) rune scanning) alongside the immutable `Bytes` primitive:

- Built-in immutable `Bytes` type in `ast/`, `typechecker/`, `evaluator/` with Go-backed inherent methods:
  - `Bytes.count : (Fn [Bytes] Int)`
  - `Bytes.nth : (Fn [Bytes Int] (Option Int))` (O(1) byte `0..255`)
  - `Bytes.slice : (Fn [Bytes Int Int] (Option Bytes))` (O(1) half-open `[start, end)`)
  - `Bytes.concat : (Fn [Bytes Bytes] Bytes)`
  - `Bytes.index_of : (Fn [Bytes Bytes] (Option Int))`
  - `Bytes.to_utf8 : (Fn [Bytes] (Result Str Utf8Error))` (strict UTF-8 validation)
  - `Bytes.to_utf8_lossy : (Fn [Bytes] Str)` (replaces invalid sequences with `U+FFFD`)
  - `bytes : (Fn [(Vec Int)] (Result Bytes Str))` (validates `0..255`)
- `Str` interop helpers:
  - `Str.to_bytes : (Fn [Str] Bytes)`
  - `Str.from_codepoint : (Fn [Int] (Option Str))` (associated function; validates Unicode scalar values `0..0x10FFFF` excluding UTF-16 surrogates, needed for pure-`sero` JSON `\uXXXX` escapes)
- Built-in protocol impls on `Bytes`: `Eq`, `Hash`, `Ord`, `ToStr`, `Empty`.
- O(1) `Bytes.nth` and `Bytes.slice` allow pure-`sero` parsers (JSON, URLs, query strings, multipart, HTTP) to run in O(n) time instead of O(n²).

### 2. Default Protocol Methods, Associated `Type.fn`, `Hash`/`Ord` Protocols, & Runtime `(Map k v)`
- **Default protocol methods (`protocol`):**
  - `protocol` blocks support optional default `defn` bodies immediately following `anno` method declarations (checked generically against the protocol's type parameters, super-constraints, and self-constraint). Any `impl` block inherits omitted default methods automatically and may override them.
- **Associated (receiver-less) `Type.fn` & parameterized `(T ...).fn`:**
  - Built-in types and user `impl Type` blocks may define associated functions whose first argument is not `Type` (e.g. `Map.empty`, `Map.from`, `Str.from_codepoint`, `Email.from_str`, `Headers.empty`). Associated functions are callable only via `Type.fn` or parameterized `(Type Args...).fn` (e.g. `((Map Str Int).empty)`), and are rejected on value receivers (`val.fn`).
- **Built-in `Hash` protocol (`where (Eq a)`):**
  - `protocol Hash [a] where (Eq a)` with `anno hash [a] Int`, backed by Go's `hash/maphash` with a per-process randomized seed (HashDoS-safe for untrusted HTTP query/header/JSON keys), plus a pure `hash_combine : (Fn [Int Int] Int)` helper.
  - Pre-implemented for `Int`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Utf8Error`, `Ordering`, `SendError`, `(List a)`, `(Vec a)`, `(Option a)`, `(Result t e)`, `(TimeoutError e)`, tuples, unnamed structs of hashable fields, and hashable unions (intentionally omitted on `Float` and `Map`).
  - Extensible via `impl Hash MyType` or `derive [Eq Hash]`.
- **Built-in `Ord` protocol (`where (Eq a)`):**
  - Prelude `enum Ordering` (`Less`, `Equal`, `Greater` — avoiding collision with `protocol Eq`) and `protocol Ord [a] where (Eq a)` with required `anno cmp [a a] Ordering` and defaulted `<`, `<=`, `>`, `>=`, `min`, `max` (keeping comparisons dot-first without adding top-level `<`/`<=`/`>`/`>=`), plus `Vec.sort : (Fn [(Vec a)] (Vec a) where (Ord a))` and `Vec.sort_by : (Fn [(Vec a) (Fn [a a] Ordering)] (Vec a))`.
  - Pre-implemented for `Int`, `Float` (total order: `NaN < -Inf < ... < +Inf`, `NaN.cmp NaN = Equal`), `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Ordering`, `Utf8Error`, `SendError`, and containers/tuples/unnamed structs/unions of ordered elements; extensible via `impl Ord MyType` or `derive [Eq Ord]`.
- **Single core immutable `(Map k v)` container (backed by `Hash`):**
  - Requires `(Hash k)` (which implies `(Eq k)`) on key operations — works for both primitives and nominal keys (`UserId`, `HeaderName`).
  - No separate `OrdMap` in core and **no new lexer literal syntax** (keeping `{...}` strictly for `Struct`).
  - Construction & methods: `Map.empty` (returns wildcard empty `(Map _ _)` or concrete `(Map K V)` via `((Map K V).empty)` / `anno`), `Map.from : (Fn [(Vec [k v])] (Map k v) where (Hash k))` (last duplicate wins), `get : [(Map k v) k] (Option v)`, `has?`, `assoc : [(Map k v) k v] (Map k v)`, `dissoc : [(Map k v) k] (Map k v)`, `entries : [(Map k v)] (Vec [k v])` (unspecified hash-bucket order; sort via `Vec.sort` when order matters), `keys`, `values`, `count`, `merge` (right wins), empty `Map` struct zero value, plus `Eq`, `ToStr` (sorted `Map{...}` display), and `Empty` (`core/map.sr`).

### 3. `Float` Core Primitive & Pure-`sero` `core/json`
- **`Float` (`float64`) core primitive & negative numeric literals:**
  - Negative numeric literals for both `Int` and `Float` (`-5`, `-0.5`, `-1e-5`) whenever `-` immediately precedes a digit; digits required on both sides of `.` (`0.5`, `3.0`) so prefix-dot `.fn` and `3.+` stay unambiguous; scientific notation (`1e5`, `1e-5`, `1.5E+3`); `Float` added to `Expr`.
  - `Float` AST/type node, arithmetic/math methods (`+`, `-`, `*`, `/` IEEE 754 `Float`, `abs`, `neg`, `floor`, `ceil`, `round`, `nan?`, `inf?`, safe `to_int : [Float] (Option Int)`), `Str.parse_float : (Fn [Str] (Option Float))`, `Int.to_float : (Fn [Int] Float)`, IEEE `Eq` (`NaN = NaN` is false), Go-style total `Ord` (`NaN < -Inf`, `NaN.cmp NaN = Equal`), and `ToStr` (no `Hash` on `Float`).
- **Pure-`sero` `core/json` (zero Go shims):**
  - Closed `enum Json` ADT (`JsonNull`, `JsonBool Bool`, `JsonInt Int`, `JsonFloat Float`, `JsonStr Str`, `JsonArray (Vec Json)`, `JsonObject (Map Str Json)`) per [remove-any.md](remove-any.md).
  - `parse : (Fn [Str] (Result Json ParseError))`, `parse_bytes : (Fn [Bytes] (Result Json ParseError))`, and `stringify : (Fn [Json] Str)`.
  - Typed schema decoders and `derive [FromJson ToJson]` can live as external packages (or opt-in helpers later) on top of `core/json`.

### 4. `Option`/`Result` Combinators & Pure Phase 1 `try` Macro
Zero new syntax or special forms in the lexer/parser/typechecker/evaluator:

- **Inherent methods** (`ast/option_result_methods.go`, `evaluator/option_result.go`):
  - `Option.map : (Fn [(Option a) (Fn [a] b)] (Option b))`
  - `Option.and_then : (Fn [(Option a) (Fn [a] (Option b))] (Option b))`
  - `Option.ok_or : (Fn [(Option a) e] (Result a e))`
  - `Result.map : (Fn [(Result t e) (Fn [t] u)] (Result u e))`
  - `Result.and_then : (Fn [(Result t e) (Fn [t] (Result u e))] (Result u e))`
- **Pure Phase 1 `try` macro (`core/macros.sr`):**
  Mirrors `local [pat expr ...] body...` and expands at Phase 1 into nested `match` forms that short-circuit on the first `(Error e)` while remaining 100% statically type-checked in Phase 2:
  ```lisp
  anno handle_create [Request] (Result Response AppError)
  defn handle_create [req]
      try [user  ((authenticate req).map_err AuthErr)
          ,body  ((req.body_str 1048576).map_err IoErr)
          ,order ((decode_order body).map_err BadRequest)
          ,saved ((save_order user order).map_err DbErr)]
          Ok (json_response 201 saved)
  ```

### 5. Shared Concurrent State: `(Atom a)` in `core/conc` *(Implemented)*
- Thread-safe invariant `(Atom a)` alongside existing `(Chan a)` actors (fulfilling the planned `Atom`/`Ref` item in [decisions.md](decisions.md)):
  - `atom : (Fn [a] (Atom a))`
  - `Atom.deref : (Fn [(Atom a)] a)` — lock-free O(1) read via `atomic.Pointer`
  - `Atom.reset : (Fn [(Atom a) a] Nil)` — lock-free O(1) atomic store
  - `Atom.swap : (Fn [(Atom a) (Fn [a] a)] a)` — lock-free optimistic CAS loop (Clojure `swap!` semantics: runs `f` outside locks, retries on contention, aborts cleanly on cancellation/`EvalError`, never deadlocks on re-entrant `deref`)
- Ideal for read-heavy web state (in-memory caches, rate limiters, metrics, config snapshots); `core/conc` channel actors remain the tool for coordinated multi-step/I/O state.

### 6. Fault Isolation, Time & OS Signals *(Implemented)*
- **Rust/Erlang-style panic isolation (`core/conc` + Stage 3 `core/http`):**
  - `evaluator/conc_scope.go` (`scopeSpawnBuiltin`) catches child-goroutine panics via `defer recover()`, converting them into `EvalError` (`"task panicked: ..."`) and unwinding the scope cleanly instead of killing the Go process (while preserving `os/exit` `ExitSignal` across sibling drain). Both `runScope` and `withFinallyBuiltin` (`ensure`) run cleanup/drain inside `defer` so panics still release resources. Panics remain uncatchable in user `.sr` code.
  - Stage 3 `core/http/serve` isolates every incoming request: unexpected handler panics or `EvalError`s are caught at the request boundary, reported via an error callback/log, and return HTTP `500` without affecting other requests.
- **Soundness fix for existential protocol fields *(Implemented in Stage 1)*:**
  - `ast.Protocol.ZeroValue()` returns Go `nil` (matching `ast.EnumType.ZeroValue()`), requiring explicit initialization for struct fields typed as existential protocols (e.g. `:body Reader`).
- **`core/time` (Rust-style split clocks behind a minimal private Go shim):**
  - Three zero-hidden-state types with `Eq`, `Ord`, `Hash`, and `ToStr`:
    - `Duration` (signed `Int` nanoseconds): associated `Duration.nanos`/`micros`/`millis`/`secs`; methods `.as_nanos`/`.as_micros`/`.as_millis`/`.as_secs`/`.as_secs_float`/`.add`/`.sub`/`.neg`/`.abs`.
    - `Instant` (pure UTC wall clock normalized to `:sec` / `:nsec`): `time/now`, associated `Instant.from_unix_secs`/`from_unix_millis`/`from_unix_nanos`/`parse_rfc3339`/`parse_http_date`, methods `.unix_secs`/`.unix_millis`/`.unix_nanos`/`.add`/`.sub`/`.diff`/`.format_rfc3339`/`.format_http_date`.
    - `Mono` (pure monotonic clock): `time/monotonic_now`, methods `.elapsed`/`.diff`/`.add`.
- **`core/os` signals:**
  - `enum Signal` (`SigInt`, `SigTerm`, `derive [Eq Hash Ord ToStr]`) and `on_signal : (Fn [(Vec Signal)] (Chan Signal))` so servers compose graceful shutdown cleanly inside `core/conc` `scope` + `select`; closing the returned `Chan` (`sig_ch.close`) automatically calls `signal.Stop` and stops the forwarding goroutine.

### 7. Pull-Based `core/io` Streams & Binary `core/fs` *(Implemented)*
- **`core/io` protocols & error type:**
  - `enum IoError` (`Eof`, `UnexpectedEof`, `BrokenPipe`, `TimedOut`, `PermissionDenied`, `NotFound`, `TooLarge Int`, `Closed`, `InvalidInput Str`, `ConnectionRefused`, `ConnectionReset`, `AddrInUse`, `Other Str`) with `IoError.message`.
  - `protocol Reader [r]` with `anno read [r Int] (Result Bytes IoError)` — returns an immutable `Bytes` chunk of up to `max_bytes`; empty `Bytes` signals EOF.
  - `protocol Writer [w]` with `anno write [w Bytes] (Result Int IoError)`
  - `protocol Closer [c]` with `anno close [c] (Result Nil IoError)`
  - Pure-`sero` stream helpers in `core/io`: `read_all` (bounded by `max_bytes`), `write_all`, `copy` (`src dst` order), plus in-memory `BytesReader` and `BytesWriter`.
- **`core/fs` extensions:**
  - `read_file : (Fn [Str] (Result Str IoError))` (migrated to `IoError`), `read_bytes : (Fn [Str] (Result Bytes IoError))`, `write_bytes`, `write_file`.
  - `open : (Fn [Str] (Result File IoError))` and `create : (Fn [Str] (Result File IoError))` where `File` implements `Reader` + `Writer` + `Closer`.
  - `stat : (Fn [Str] (Result FileInfo IoError))` returning `FileInfo {:size Int :mtime Instant :is_dir? Bool}`.

### 8. `core/net`, `core/tls`, and Minimal `core/http` *(Implemented)*
- **`core/net` & `core/tls`:**
  - `TcpListener` (`listen`, `accept`, `addr`, `Closer`) and `TcpConn` (`dial`, `set_deadline`/`set_read_deadline`/`set_write_deadline` taking `(Option Instant)`, `remote_addr`, `local_addr`, `Reader`, `Writer`, `Closer`).
  - `TlsListener` (`tls/listen`, `accept`, `addr`, `Closer`) and `TlsConn` (`tls/dial`, `tls/wrap_client`, deadlines, `Reader`, `Writer`, `Closer`) with PEM-bytes `TlsServerConfig` and `TlsClientConfig` (`TlsClientConfig.default`).
  - All blocking operations honor the active `TaskCtx` for cooperative cancellation and timeouts.
- **Minimal, framework-free `core/http` contract:**
  - **`Headers`:** Nominal wrapper over `(Map Str (Vec Str))` with lowercased keys preserving multi-valued headers (`.get`, `.get_all`, `.has?`, `.set`, `.add`, `.remove`, `.entries`, `Headers.empty`, `Headers.from`, `Eq`, `ToStr`, `Empty`).
  - **`Body` enum:** `EmptyBody` (avoiding collision with prelude `protocol Empty`), `BytesBody Bytes`, `StreamBody Reader`.
  - **`Request`:** `{:method Str :url Str :path Str :raw_query Str :headers Headers :body Reader :remote_addr Str}` plus bounded `req.body_bytes max_bytes` and `req.body_str max_bytes`.
  - **`Response`:** `{:status Int :headers Headers :body Body}` plus constructors (`Response.new`, `Response.text`, `Response.bytes`, `Response.stream`).
  - **Server:** `serve` and `serve_listener` (`ServerConfig.new`, optional timeouts/TLS/`on_error` callback) — links each `r.Context()` to its handler's `TaskCtx`, drains gracefully on scope cancellation, streams `StreamBody`, and isolates handler panics/`EvalError`s as HTTP `500`.
  - **Client:** Pooled `Client` (`Client.default`, `Client.new` with `ClientConfig`) and `client.send` honoring `TaskCtx` cancellation, TLS, HTTP/1.1 & HTTP/2, and `ClientResponse` (`HttpBody` implementing `Reader`/`Closer`, plus auto-closing bounded `.body_bytes` / `.body_str`).
  - **Pure-`sero` `core/json`:** `enum Json`, `struct ParseError`, RFC 8259 `parse` / `parse_bytes` (max depth 512), and deterministic `stringify` / `stringify_pretty`.

### 9. Minimal Native-Speed `core/crypto` *(Implemented)*
Only the security-critical primitives that cannot be implemented safely or in constant time in pure `sero` (backed by Go's hardware-accelerated `crypto/*` stdlib):
- `enum CryptoError` (`InvalidLength Int`, `EntropyFailed Str`, `derive [Eq ToStr]`) with `CryptoError.message : (Fn [CryptoError] Str)`
- `random_bytes : (Fn [Int] (Result Bytes CryptoError))` (OS CSPRNG for session IDs, CSRF tokens, nonces, UUID v4)
- `sha256 : (Fn [Bytes] Bytes)` and `sha1 : (Fn [Bytes] Bytes)` (needed for pure-`sero` WebSocket RFC 6455 handshakes)
- `hmac_sha256 : (Fn [Bytes Bytes] Bytes)` (`hmac_sha256 key data`, for signed cookies, JWT HS256, webhook verification)
- `constant_time_eq : (Fn [Bytes Bytes] Bool)` (timing-attack-safe token/HMAC checks)
- Base64, Hex, and URL percent-encoding start as pure `sero` (swappable behind private shims later if profiling ever flags them).

### 10. Go-Style Git Package Distribution (`pkg.xdn` / `pkg.lock.xdn`)
> **Superseded by [packages.md](packages.md):** The full package system design — using `sero`'s own AST data syntax in `pkg.xdn` / `pkg.lock.xdn`, MVS, `deps`/`dev_deps`/`replace`, `main` entrypoints, final-segment default import bindings, quoted file-relative imports, Go-style `internal/` visibility, package-qualified type keys, Rust-style orphan rules, strictly offline `run`/`test`, and the `sero pkg` CLI — is specified in [packages.md](packages.md).

---

## Staged Implementation Plan

Each stage is self-contained and keeps `lake check` (`gofmt` + `go vet` + `go test ./...` + `sero test`) green:

1. **Stage 1 — Core Data & Ergonomics *(Implemented)*:**
   - `Bytes` core primitive + `Str.to_bytes` / `Bytes.to_utf8` / `Bytes.to_utf8_lossy` + `Str.from_codepoint`.
   - Default protocol methods (`protocol` `anno` + optional `defn`), associated `Type.fn` functions & parameterized `(T ...).fn` selectors.
   - Prelude `enum Ordering` (`Less`, `Equal`, `Greater`), built-in `Hash` (seeded + `hash_combine`) and `Ord` (`cmp` + defaulted `<`, `<=`, `>`, `>=`, `min`, `max`, plus `Vec.sort`/`Vec.sort_by`) + `derive [Hash Ord]`.
   - Runtime immutable `(Map k v)` container wired to `MapType` (`Map.empty`, `Map.from`, `get`, `has?`, `assoc`, `dissoc`, `entries`, `keys`, `values`, `count`, `merge`, `Eq`, `ToStr`, `Empty`).
   - `Float` core primitive & negative numeric literals (lexer, parser, AST, `Expr`, typechecker, evaluator, `Int.to_float`, `Float.to_int`, `Str.parse_float`).
   - `Option`/`Result` combinators (`map`, `and_then`, `ok_or`, `map_err`) + pure Phase 1 `try` macro in `core/macros.sr`.
   - `ast.Protocol.ZeroValue()` returns Go `nil` and `*Protocol` is included in `ast.NeedsExplicitInit`.

2. **Stage 2 — Concurrency, Lifecycle & Security *(Implemented)*:**
   - `(Atom a)` in `core/conc` (`atom`, `.deref`, `.reset`, `.swap` via lock-free `atomic.Pointer` CAS).
   - Panic recovery (`defer recover()`) at `core/conc` task boundaries (`evaluator/conc_scope.go`), `defer` drain/cleanup in `runScope` and `ensure`, and `ExitSignal` preservation.
   - `core/time` (Rust-style split: UTC `Instant`, monotonic `Mono`, nanosecond `Duration`, RFC 3339 & HTTP-date).
   - `core/os` signal subscription (`enum Signal`, `on_signal`, automatic `signal.Stop` on `Chan.close`).
   - `core/crypto` (`enum CryptoError`, `random_bytes`, `sha256`, `sha1`, `hmac_sha256`, `constant_time_eq`).

3. **Stage 3 — Streams, Networking, HTTP & JSON *(Implemented)*:**
   - `core/io` `Reader`, `Writer`, `Closer` protocols, `IoError`, pure-`sero` `read_all`/`write_all`/`copy`, and `BytesReader`/`BytesWriter`.
   - `core/fs` `IoError`-based `read_file`/`read_bytes`/`write_bytes`/`write_file`, `open`/`create` (`File` implementing `Reader`/`Writer`/`Closer`), and `stat` (`FileInfo`).
   - `core/net` (`TcpListener`, `TcpConn`, `Option Instant` deadlines) and `core/tls` (`TlsListener`, `TlsConn`, PEM-bytes configs).
   - Thin Go-backed `core/http` (`Headers`, `Body`, `HttpError`, `Request`, `Response`, `serve`/`serve_listener` with `TaskCtx` + panic isolation, and pooled `Client`/`send`).
   - Pure-`sero` `core/json` (`enum Json`, `ParseError`, RFC 8259 `parse`/`parse_bytes`, deterministic `stringify`/`stringify_pretty`).

4. **Stage 4 — External Package System ([packages.md](packages.md)) *(Implemented)*:**
   - Pure-AST `pkg.xdn` / `pkg.lock.xdn` parser, MVS resolver, `internal/` visibility, caller-scoped module resolution, relative imports, package-qualified `TypeKey`, and protocol ownership/orphan rules.
   - System `git` fetcher, global `<UserCacheDir>/sero/pkg` cache with SHA-256 verification, strictly offline `sero run`/`sero test`/REPL, and `sero pkg` CLI (`init`, `add`, `remove`, `sync`, `update`, `list`).
