# System, Time, Crypto & Parsing (`core/io`, `core/os`, `core/fs`, `core/time`, `core/crypto`, `core/cli`, `core/parser`)

## `core/io` — Standard Output & Error

Plain `[Str] Nil` writers that compose with `format` and `ToStr.to_str`.

```clojure
import core/io [print println eprint eprintln]

println (format "ready on port {}" 8080)
eprintln "warning: using defaults"
```

| Export | Signature | Behavior |
|---|---|---|
| `print` / `println` | `(Fn [Str] Nil)` | Write to stdout without / with trailing newline |
| `eprint` / `eprintln` | `(Fn [Str] Nil)` | Write to stderr without / with trailing newline |

---

## `core/os` — Arguments, Environment, Signals & Exit

```clojure
import core/os [args env exit Signal SigInt SigTerm on_signal]

let argv (args)
let mode ((env "APP_ENV").unwrap_or "dev")
let sigs (on_signal [SigInt SigTerm])
sigs.close
format "mode={} argc={}" mode (argv.count)
```

| Export | Signature | Behavior |
|---|---|---|
| `args` | `(Fn [] (Vec Str))` | Script arguments passed after `<file.sr>` (empty in REPL / `sero test`) |
| `env` | `(Fn [Str] (Option Str))` | Environment variable lookup (`None` when unset) |
| `Signal` | `enum Signal` (`SigInt`, `SigTerm`) | Process signals (`Eq`, `Hash`, `Ord`, `ToStr`) |
| `on_signal` | `(Fn [(Vec Signal)] (Chan Signal))` | Buffered signal channel for `core/conc` `select`; closing the channel unregisters the OS signal listener |
| `exit` | `(Fn [Int] Nil)` | Terminate process cleanly with exit status code |

---

## `core/fs` — Filesystem

```clojure
import core/fs [exists? read_file]

let has_readme (exists? "readme.md")
let first_line
    match (read_file "readme.md")
        (Ok content)
            ((content.split_lines).first).unwrap_or ""
        (Error msg)
            format "read failed: {}" msg

[has_readme first_line]
```

| Export | Signature | Behavior |
|---|---|---|
| `read_file` | `(Fn [Str] (Result Str Str))` | Read entire file at `path` into `Str`, or `Error` message |
| `exists?` | `(Fn [Str] Bool)` | `true` if `path` exists on disk |

---

## `core/time` — UTC Wall Clock, Monotonic Clock & Durations

`core/time` keeps wall-clock timestamps (`Instant`) and monotonic readings (`Mono`) strictly separate at compile time with zero hidden state. All three types (`Duration`, `Instant`, `Mono`) implement `Eq`, `Hash`, `Ord`, and `ToStr`.

```clojure
import core/time [Duration Instant Mono now monotonic_now]

let start (monotonic_now)
let d ((Duration.secs 1).add (Duration.millis 500))
let t (Instant.from_unix_secs 0)
let parsed (Instant.parse_rfc3339 "2024-01-02T00:00:00Z")
let elapsed (start.elapsed)

[ (d.as_millis) (t.format_http_date) (parsed.ok?) ((elapsed.as_nanos).>= 0) ]
; => [ 1500 "Thu, 01 Jan 1970 00:00:00 GMT" true true ]
```

| Export | Signature / Methods |
|---|---|
| `now` / `monotonic_now` | `(Fn [] Instant)` / `(Fn [] Mono)` — read UTC wall clock or monotonic clock |
| `Duration` | Associated: `Duration.nanos`, `micros`, `millis`, `secs` (`[Int] Duration`); methods: `.as_nanos`, `.as_micros`, `.as_millis`, `.as_secs`, `.as_secs_float`, `.add`, `.sub`, `.neg`, `.abs` |
| `Instant` | Associated: `Instant.from_unix_secs`, `from_unix_millis`, `from_unix_nanos`, `parse_rfc3339`, `parse_http_date` (`(Result Instant Str)`); methods: `.unix_secs`, `.unix_millis`, `.unix_nanos`, `.add`, `.sub`, `.diff`, `.format_rfc3339`, `.format_http_date` |
| `Mono` | Methods: `.elapsed [] Duration`, `.diff [Mono Mono] Duration`, `.add [Mono Duration] Mono` |

---

## `core/crypto` — Cryptographic Primitives

Security-critical CSPRNG, hashing, HMAC, and constant-time comparison backed by Go's `crypto/*`.

```clojure
import core/crypto [CryptoError InvalidLength random_bytes sha256 sha1 hmac_sha256 constant_time_eq]

let digest (sha256 ("hello".to_bytes))
let tag (hmac_sha256 ("secret".to_bytes) ("payload".to_bytes))
let same (constant_time_eq tag (hmac_sha256 ("secret".to_bytes) ("payload".to_bytes)))
let rand_ok ((random_bytes 16).ok?)

[ (digest.count) (tag.count) same rand_ok ] ; => [ 32 32 true true ]
```

| Export | Signature | Behavior |
|---|---|---|
| `CryptoError` | `enum CryptoError` (`InvalidLength Int`, `EntropyFailed Str`) | `Eq`, `ToStr`, and `CryptoError.message : [CryptoError] Str` |
| `random_bytes` | `(Fn [Int] (Result Bytes CryptoError))` | OS CSPRNG bytes (`InvalidLength` when `n < 0`) |
| `sha256` / `sha1` | `(Fn [Bytes] Bytes)` | 32-byte SHA-256 / 20-byte SHA-1 digest |
| `hmac_sha256` | `(Fn [Bytes Bytes] Bytes)` | 32-byte HMAC-SHA256 (`hmac_sha256 key data`) |
| `constant_time_eq` | `(Fn [Bytes Bytes] Bool)` | Timing-attack-safe equality comparison |

---

## `core/cli` — CLI Argument Parsing

Unix/GNU flag parser built on `core/os`. Splits argv into positional args, bare flags (`Flags`), and key-value options (`Kwargs`). Preserves flag names verbatim (e.g. `"dry-run"`), expands `-abc` clusters into bare flags, treats `-` and negative numbers (`-5`) as values/positionals, and stops flag parsing at `--`.

```clojure
import core/cli [parse_args]

let raw ["deploy" "--env" "prod" "-vv" "--tag=web" "--tag" "api" "--" "--extra"]
let {:args pos :flags fl :kwargs kw} (parse_args raw)

[ pos
  (fl.count "v")
  (kw.get "env")
  (kw.get_all "tag") ]
; => [ [ "deploy" "--extra" ] 2 (Some "prod") [ "web" "api" ] ]
```

| Export | Signature / Methods |
|---|---|
| `parse_args` | `(Fn [(Vec Str)] ParsedArgs)` — pure parser for any raw argv |
| `args` / `flags` / `kwargs` | `(Fn [] (Vec Str))` / `(Fn [] Flags)` / `(Fn [] Kwargs)` — parsed from `(os/args)` |
| `ParsedArgs` | `struct ParsedArgs {:args (Vec Str) :flags Flags :kwargs Kwargs}` (`Eq`, `ToStr`) |
| `Flags` | `type Flags (Vec Str)` (`Eq`, `ToStr`, `Empty`) — `.has? [Flags Str] Bool`, `.count [Flags Str] Int`, `.all [Flags] (Vec Str)` |
| `Kwargs` | `type Kwargs (Vec [Str Str])` (`Eq`, `ToStr`, `Empty`) — `.get [Kwargs Str] (Option Str)` *(last wins)*, `.get_all [Kwargs Str] (Vec Str)`, `.keys [Kwargs] (Vec Str)`, `.entries [Kwargs] (Vec [Str Str])` |

---

## `core/parser` — Parsing Sero Source to AST

Parses Sero source text into its top-level `(do ...)` AST list while preserving original `line:col` tokens.

```clojure
import core/parser [parse]

match (parse "+ 1 2")
    (Ok ast)
        ast.count ; => 2 (`do` + `(+ 1 2)`)
    (Error err)
        0
```

| Export | Signature | Behavior |
|---|---|---|
| `parse` | `(Fn [Str] (Result (List Expr) Str))` | Parse Sero source into `(do ...)` AST list, or formatted parser error |
