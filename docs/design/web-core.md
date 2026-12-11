# `lm` Web, HTTP & Networking Core Foundations

**Status:** Proposed (Design approved; ready for staged implementation).

This document defines the minimal language-core primitives and `core/*` stdlib contracts required to run web applications, make HTTP requests, and let external `lm` packages and web frameworks live cleanly outside `core/`.

---

## Goals & Non-Goals

### Goals
- Provide the **minimal, host-agnostic primitives** needed to build web servers, HTTP clients, and network protocols (DB drivers, WebSockets, SSE) in `lm`.
- Keep **all web frameworks, routers, templates, sessions, and ecosystem packages strictly outside `core/`**, distributed as independent git-backed `lm` modules.
- Preserve `lm`'s core guarantees throughout: **no `Any`**, **immutable values by default**, **colorless structured concurrency (`TaskCtx`)**, **zero Go FFI leaking into user `.x` code**, and **clean future self-hosting** (Go transpiler or native OS syscalls).

### Non-Goals (Strictly Outside `core/`)
- Web frameworks, HTTP routers, middleware stacks, HTML templating/escaping, sessions, cookies, CSRF, JWTs, OAuth, URL/query/form/multipart parsers, Base64/Hex encodings, WebSockets, SSE helpers, database drivers, ORMs, and schema-level JSON decoders / `derive [FromJson ToJson]`.

---

## Architectural Principles

### 1. Host-Agnostic `core/*` Boundary (No User-Facing Go FFI)
- User `.x` code never calls Go methods or imports Go packages directly.
- OS/host heavy lifting sits strictly behind private `__...` Go shims injected via `evaluator.RegisterNativeModulePreloader`, wrapped in idiomatic, immutable-at-the-boundary `lm` types and `Result` APIs (the pattern already used by `core/fs`, `core/os`, `core/cmd`, and `core/conc`).
- Everything pure (JSON, URLs, routing, middleware, cookies, query strings, HTML) is written in pure `lm`.
- When `lm` later self-hosts (compiling `.x` to Go or native code), private host shims can be swapped out without breaking user code or external frameworks.

### 2. Layered Bottom-Up Networking Foundation
Following Go's layered networking architecture (`io` → `net` → `crypto/tls` → `net/http`):
1. **`core/io` streams (`Reader`, `Writer`, `Closer`) + `Bytes`:** Universal byte-stream glue for sockets, TLS, files, and HTTP bodies.
2. **`core/net` (TCP sockets) + `core/tls` (TLS over sockets):** Universal transport foundation so external packages can also build non-HTTP protocols (Postgres, Redis, WebSockets, custom TCP) in pure `lm`.
3. **Thin Go-backed `core/http` shim:** Exposes minimal, framework-free HTTP/1.1 + HTTP/2 client and server transport immediately (reusing Go's `net/http`, TLS, and connection pooling) behind a host-agnostic `lm` contract that can later be reimplemented in pure `lm` over `core/net` + `core/tls`.

### 3. Immutability by Default for Concurrency & Web Security
- Unlike single-threaded Node.js, `lm` executes concurrent requests on multi-threaded Go goroutines (`core/conc`). Keeping `Bytes`, `Vec`, `Map`, and `Struct` 100% immutable eliminates concurrent data races, TOCTOU bugs after middleware validation, and cross-request header/cache poisoning.
- `Bytes` supports O(1) zero-copy slicing over shared immutable backing buffers; a scoped `ByteBuilder` will only be added if profiling later demonstrates a hot-loop bottleneck. Future compiled/refcounted backends can apply COW/FBIP without changing `.x` semantics (see [decisions.md](decisions.md)).

### 4. Typed Middleware Without `Any`
- `lm`'s existing type system (lexical closures, bidirectional `fn` inference, rank-1 generics with `where`, nominal types, existential 1-parameter protocols) already supports typed web middleware without `Any` or untyped request bags (`req.locals` / `context.WithValue`).
- External frameworks pass app dependencies via closures and type request-scoped context via generic wrappers (e.g. `struct Context [a] {:req Request :state a}`) and handler transforms `(Fn [(Context b)] Response) -> (Fn [(Context a)] Response)` (Gleam Wisp / Axum style).

---

## Core Design Decisions

### 1. Immutable `Bytes` Core Type & Fast Byte-Level Parsing
Today `lm` only has rune-indexed UTF-8 `Str` (`Str.subs` is O(n) rune scanning).

- Add built-in immutable `Bytes` type in `ast/`, `typechecker/`, `evaluator/` with Go-backed inherent methods:
  - `Bytes.len : (Fn [Bytes] Int)`
  - `Bytes.nth : (Fn [Bytes Int] (Option Int))` (O(1) byte `0..255`)
  - `Bytes.slice : (Fn [Bytes Int Int] (Option Bytes))` (O(1) half-open `[start, end)`)
  - `Bytes.concat : (Fn [Bytes Bytes] Bytes)`
  - `Bytes.index_of : (Fn [Bytes Bytes] (Option Int))`
  - `Bytes.to_str : (Fn [Bytes] (Result Str Utf8Error))` (strict UTF-8 validation)
  - `Bytes.from_ints : (Fn [(Vec Int)] (Result Bytes Str))` (or byte-clamped builder)
- Add `Str` interop helpers:
  - `Str.to_bytes : (Fn [Str] Bytes)`
  - `Str.from_codepoint : (Fn [Int] (Option Str))` (needed for pure-`lm` JSON `\uXXXX` escapes)
- Built-in protocol impls on `Bytes`: `Eq`, `Hash`, `Ord`, `ToStr`, `Empty`.
- O(1) `Bytes.nth` and `Bytes.slice` allow pure-`lm` parsers (JSON, URLs, query strings, multipart, HTTP) to run in O(n) time instead of O(n²).

### 2. Built-in `Hash` & `Ord` Protocols + Runtime `(Map k v)`
Today `MapType` exists only in the typechecker (`ast/type_collection.go`) with no runtime `Map` value or operations.

- **Built-in `Hash` protocol (`where (Eq a)`):**
  - Uses a per-process randomized seed (HashDoS-safe for untrusted HTTP query/header/JSON keys).
  - Pre-implemented for `Int`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a)`, `(Vec a)`, `(Option a)`, `(Result t e)`, tuples, and unnamed structs of hashable fields.
  - Extensible via `impl Hash MyType` or `derive [Eq Hash]`.
- **Built-in `Ord` protocol (`where (Eq a)`):**
  - `enum Ordering` (`Lt`, `Eq`, `Gt`) + `anno cmp [a a] Ordering`, powering generic `<`, `<=`, `>`, `>=`, sorting (`Vec.sort`), `min`/`max`, and deterministic ordering (e.g. sorting map `.entries` for canonical JSON or tests).
  - Pre-implemented for `Int`, `Float`, `Str`, `Bytes`, `Bool`, `Symbol`, `Keyword`, and containers/tuples of ordered elements; extensible via `derive [Eq Ord]`.
- **Single core immutable `(Map k v)` container (backed by `Hash`):**
  - Requires `(Eq k)` and `(Hash k)` on key operations — works for both primitives and nominal keys (`UserId`, `HeaderName`).
  - No separate `OrdMap` in core and **no new lexer literal syntax** (keeping `{...}` strictly for `Struct`).
  - Construction & methods: `Map.empty`, `Map.from : (Fn [(Vec [k v])] (Map k v))`, `get : [(Map k v) k] (Option v)`, `has?`, `assoc : [(Map k v) k v] (Map k v)`, `dissoc : [(Map k v) k] (Map k v)`, `entries : [(Map k v)] (Vec [k v])`, `keys`, `values`, `count`, `merge`, plus `Eq`, `ToStr`, `Empty`.

### 3. `Float` Core Primitive & Pure-`lm` `core/json`
- **`Float` (`float64`) core primitive:**
  - Float literals in `lexer/` & `parser/` (`3.14`, `-0.5`, `1e-5`), `Float` AST/type node, arithmetic/comparison methods (`+`, `-`, `*`, `/`, `abs`, `neg`, `floor`, `ceil`, `round`, `nan?`, `inf?`), `Str.parse_float : (Fn [Str] (Option Float))`, `Int.to_float`, `Float.to_int`, and `Eq`/`ToStr`/`Ord` impls.
- **Pure-`lm` `core/json` (zero Go shims):**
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
- **Pure Phase 1 `try` macro (`core/macros.x`):**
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

### 5. Shared Concurrent State: `(Atom a)` in `core/conc`
- Add thread-safe `(Atom a)` alongside existing `(Chan a)` actors (fulfilling the planned `Atom`/`Ref` item in [decisions.md](decisions.md)):
  - `atom : (Fn [a] (Atom a))`
  - `Atom.deref : (Fn [(Atom a)] a)` — O(1) race-free read of an immutable snapshot
  - `Atom.reset : (Fn [(Atom a) a] Nil)`
  - `Atom.swap : (Fn [(Atom a) (Fn [a] a)] a)` — atomic update loop returning the new value
- Ideal for read-heavy web state (in-memory caches, rate limiters, metrics, config snapshots); `core/conc` channel actors remain the tool for coordinated multi-step/I/O state.

### 6. Fault Isolation, Time & OS Signals
- **Rust/Erlang-style panic isolation (`core/conc` + `core/http`):**
  - Add `defer recover()` inside `evaluator/conc_scope.go` (`scopeSpawnBuiltin`) so an unexpected runtime panic in a spawned child task converts cleanly into a task failure (`EvalError`) and unwinds its scope instead of killing the server process (avoiding Go's unrecovered child-goroutine crash footgun).
  - `core/http/serve` isolates every incoming request: unexpected handler panics or `EvalError`s are caught at the request boundary, reported via an error callback/log, and return HTTP `500` without affecting other requests.
- **Soundness fix for existential protocol fields:**
  - Update `ast.Protocol.ZeroValue()` from `NilValue()` to `nil` (matching `ast.EnumType.ZeroValue()`), requiring explicit initialization for struct fields typed as existential protocols (e.g. `:body Reader`).
- **`core/time` (minimal private Go shim):**
  - `Instant` (UTC wall clock) and `Duration` (monotonic nanoseconds/milliseconds) for latency measurement, rate limiting, cookies, JWT expiry, and `Date` headers.
  - `now`, `monotonic_now`, `since`, `format_rfc3339`, `parse_rfc3339`, `format_http_date`, `parse_http_date`.
- **`core/os` signals:**
  - `enum Signal` (`SigInt`, `SigTerm`) and `on_signal : (Fn [(Vec Signal)] (Chan Signal))` so servers compose graceful shutdown cleanly inside `core/conc` `scope` + `select`.

### 7. Pull-Based `core/io` Streams & Binary `core/fs`
- **`core/io` protocols & error type:**
  - `enum IoError` (`Eof`, `UnexpectedEof`, `BrokenPipe`, `TimedOut`, `PermissionDenied`, `NotFound`, `Other Str`)
  - `protocol Reader [r]` with `anno read [r Int] (Result Bytes IoError)` — returns an immutable `Bytes` chunk of up to `max_bytes`; empty `Bytes` signals EOF.
  - `protocol Writer [w]` with `anno write [w Bytes] (Result Int IoError)`
  - `protocol Closer [c]` with `anno close [c] (Result Nil IoError)`
  - Pure-`lm` stream helpers in `core/io`: `read_all` (with `max_bytes` bound), `write_all`, `copy`.
- **`core/fs` extensions:**
  - `read_bytes : (Fn [Str] (Result Bytes IoError))`
  - `open : (Fn [Str] (Result File IoError))` where `File` implements `Reader` + `Closer` (for streaming large static files safely)
  - `stat : (Fn [Str] (Result FileInfo IoError))` returning size, `mtime` (`Instant`), `is_dir?` (for `Content-Length`, `Last-Modified`, `ETag`).

### 8. `core/net`, `core/tls`, and Minimal `core/http`
- **`core/net` & `core/tls`:**
  - `TcpListener` (`listen`, `accept`, `addr`, `Closer`) and `TcpConn` (`dial`, `set_deadline`, `remote_addr`, `Reader`, `Writer`, `Closer`).
  - `TlsConn` (`tls/dial`, `tls/wrap_client`, `tls/listen`, `Reader`, `Writer`, `Closer`).
  - All blocking operations honor the active `TaskCtx` for cooperative cancellation and timeouts.
- **Minimal, framework-free `core/http` contract:**
  - **`Headers`:** Nominal wrapper over `(Map Str (Vec Str))` preserving multi-valued headers (e.g. multiple `Set-Cookie`) with case-insensitive lookup (`.get`, `.get_all`, `.set`, `.add`, `.remove`, `.entries`).
  - **`Body` enum:**
    ```lisp
    enum Body
        Empty
        BytesBody Bytes
        StreamBody Reader
    ```
  - **`Request`:** `{:method Str :url Str :path Str :raw_query Str :headers Headers :body Reader :remote_addr Str}` plus bounded convenience messages `req.body_bytes max_bytes` and `req.body_str max_bytes` (preventing unbounded OOM DoS).
  - **`Response`:** `{:status Int :headers Headers :body Body}` plus constructors (`response`, `text`, `bytes`, `stream`).
  - **Server:** `serve : (Fn [ServerConfig (Fn [Request] Response)] (Result Nil HttpError))` — links each incoming `r.Context()` to its handler's `TaskCtx` (cancelling in-flight child tasks on client disconnect or server shutdown), drains gracefully on scope cancellation, and isolates handler panics/`EvalError`s.
  - **Client:** Reusable pooled `Client` (or default client) with `send : (Fn [Client ClientRequest] (Result ClientResponse HttpError))` honoring `TaskCtx` timeouts/cancellation, TLS, HTTP/1.1 & HTTP/2, and streaming response bodies (`Closer` + bounded `.body_bytes` / `.body_str`).

### 9. Minimal Native-Speed `core/crypto`
Only the security-critical primitives that cannot be implemented safely or in constant time in pure `lm` (backed by Go's hardware-accelerated `crypto/*` stdlib):
- `random_bytes : (Fn [Int] (Result Bytes CryptoError))` (OS CSPRNG for session IDs, CSRF tokens, nonces, UUID v4)
- `sha256 : (Fn [Bytes] Bytes)` and `sha1 : (Fn [Bytes] Bytes)` (needed for pure-`lm` WebSocket RFC 6455 handshakes)
- `hmac_sha256 : (Fn [Bytes Bytes] Bytes)` (signed cookies, JWT HS256, webhook verification)
- `constant_time_eq : (Fn [Bytes Bytes] Bool)` (timing-attack-safe token/HMAC checks)
- Base64, Hex, and URL percent-encoding start as pure `lm` (swappable behind private shims later if profiling ever flags them).

### 10. Go-Style Git Module Distribution (`lm.mod` / `lm.sum`)
So web frameworks and packages live in separate git repositories without storing `node_modules` inside project directories:

- **Project root manifest (`lm.mod`):** Replaces `evaluator.GetProjectRoot()`'s upward search for `main.go`. Declares the module path, tagged git dependencies with short local aliases, and optional local `replace` overrides for side-by-side framework development:
  ```lisp
  module github.com/alice/my_web_app

  dep web github.com/bob/lm-web v0.2.1
  dep pg  github.com/carol/lm-pg v0.4.0

  replace web ../lm-web
  ```
- **Clean `.x` imports (zero parser changes):** Because dependency aliases live in `lm.mod`, `.x` files never contain dotted hostnames like `github.com/...` (which would otherwise collide with `lm`'s `.` message selector):
  ```lisp
  import core/http [serve Request Response]
  import web/router [router get post]
  ```
- **Global read-only cache & integrity lockfile:**
  - Downloaded immutable module trees live in `~/.cache/lm/mod/<host>/<org>/<repo>@<version>/` (shared across projects, nothing vendored into the project directory).
  - `lm.sum` records SHA-256 hashes of every resolved module version.
  - CLI commands (`lm get`, `lm mod tidy`) fetch git tags directly with Minimal Version Selection (MVS) — no central package registry required.

---

## Staged Implementation Plan

Each stage is self-contained and keeps `lake check` (`gofmt` + `go vet` + `go test ./...` + `lm test`) green:

1. **Stage 1 — Core Data & Ergonomics:**
   - `Bytes` core primitive + `Str.to_bytes` / `Bytes.to_str` / `Str.from_codepoint`.
   - Built-in `Hash` (seeded) and `Ord` (`Ordering`) protocols + `derive [Hash Ord]`.
   - Runtime immutable `(Map k v)` container wired to `MapType`.
   - `Float` core primitive (lexer, parser, AST, typechecker, evaluator, `Str.parse_float`).
   - `Option`/`Result` combinators (`map`, `and_then`, `ok_or`) + pure Phase 1 `try` macro in `core/macros.x`.
   - Fix `ast.Protocol.ZeroValue()` to return `nil`.

2. **Stage 2 — Concurrency, Lifecycle & Security:**
   - `(Atom a)` in `core/conc` (`atom`, `.deref`, `.reset`, `.swap`).
   - Panic recovery (`defer recover()`) at `core/conc` task boundaries (`evaluator/conc_scope.go`).
   - `core/time` (UTC `Instant`, monotonic `Duration`, RFC3339 & HTTP-date).
   - `core/os` signal subscription (`on_signal`).
   - `core/crypto` (`random_bytes`, `sha256`, `sha1`, `hmac_sha256`, `constant_time_eq`).

3. **Stage 3 — Streams, Networking, HTTP & JSON:**
   - `core/io` `Reader`, `Writer`, `Closer` protocols, `IoError`, and pure-`lm` stream helpers.
   - `core/fs` `read_bytes`, `open` (`File` implementing `Reader`/`Closer`), and `stat`.
   - `core/net` (`TcpListener`, `TcpConn`) and `core/tls` (`TlsConn`).
   - Thin Go-backed `core/http` (`Headers`, `Body`, `Request`, `Response`, `serve` with `TaskCtx` + panic isolation, and pooled `Client`/`send`).
   - Pure-`lm` `core/json` (`enum Json`, `parse`, `parse_bytes`, `stringify`).

4. **Stage 4 — Go-Style External Module System:**
   - `lm.mod` / `lm.sum` parser and `evaluator/module.go` resolution against `~/.cache/lm/mod/` + `replace` overrides (decoupling `GetProjectRoot` from `main.go`).
   - `lm get` / `lm mod tidy` git fetcher with MVS and SHA-256 verification.
