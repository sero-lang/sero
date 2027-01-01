# System, Time, Crypto & Parsing (`core/io`, `core/os`, `core/fs`, `core/time`, `core/crypto`, `core/cli`, `core/parser`)

## `core/io` — Standard Output, Error & Byte Streams

Pull-based stream protocols (`Reader`, `Writer`, `Closer`), `IoError`, bounded pure-Sero stream helpers (`read_all`, `write_all`, `copy`), and in-memory streams (`BytesReader`, `BytesWriter`). Also re-exports the prelude `ToStr` writers (`print`/`println`/`eprint`/`eprintln`) for qualified `io/println` or explicit imports.

```sero
import core/io [BytesReader BytesWriter copy read_all]

println (format "ready on port {}" 8080)
eprintln "warning: using defaults"

def src (BytesReader.from_bytes ("stream me".to_bytes))
def dst (BytesWriter.new)
copy src dst
(dst.to_bytes).to_utf8_lossy ; => "stream me"
```

| Export | Signature / Definition | Behavior |
|---|---|---|
| `print` / `println` | `[a] Nil where (ToStr a)` | Write `x.to_str` to stdout without / with trailing newline (also in universal prelude) |
| `eprint` / `eprintln` | `[a] Nil where (ToStr a)` | Write `x.to_str` to stderr without / with trailing newline (also in universal prelude) |
| `IoError` | `enum IoError` (`Eof`, `UnexpectedEof`, `BrokenPipe`, `TimedOut`, `PermissionDenied`, `NotFound`, `TooLarge Int`, `Closed`, `InvalidInput Str`, `ConnectionRefused`, `ConnectionReset`, `AddrInUse`, `Other Str`) | `Eq`, `ToStr`, and `IoError.message : [IoError] Str` |
| `Reader` / `Writer` / `Closer` | `read [r Int] (Result Bytes IoError)` / `write [w Bytes] (Result Int IoError)` / `close [c] (Result Nil IoError)` | Universal stream protocols (empty `Bytes` signals EOF) |
| `read_all` / `write_all` / `copy` | `[r Int] (Result Bytes IoError)` / `[w Bytes] (Result Nil IoError)` / `[r w] (Result Int IoError)` | Bounded read (returns `TooLarge` on overflow), full write, and `copy src dst` |
| `BytesReader` / `BytesWriter` | `BytesReader.from_bytes [Bytes] BytesReader` / `BytesWriter.new [] BytesWriter`, `.to_bytes` | Pure-Sero in-memory `Reader` / `Writer` (`Closer`) |

---

## `core/os` — Arguments, Environment, Signals & Exit

```sero
import core/os [args env exit Signal SigInt SigTerm on_signal]

def argv (args)
def mode ((env "APP_ENV").unwrap_or "dev")
def sigs (on_signal [SigInt SigTerm])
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

All fallible filesystem operations return `core/io.IoError` (`NotFound`, `PermissionDenied`, etc.).

```sero
import core/fs [exists? read_file stat]

def has_readme (exists? "readme.md")
def first_line
    match (read_file "readme.md")
        (Ok content)
            ((content.split_lines).first).unwrap_or ""
        (Error err)
            format "read failed: {}" (err.message)
def readme_size
    match (stat "readme.md")
        (Ok info)
            :size info
        (Error _)
            0

[has_readme first_line (readme_size.> 0)]
```

| Export | Signature | Behavior |
|---|---|---|
| `read_file` / `read_bytes` | `[Str] (Result Str IoError)` / `[Str] (Result Bytes IoError)` | Read entire file as validated UTF-8 `Str` or immutable `Bytes` |
| `write_file` / `write_bytes` | `[Str Str] (Result Nil IoError)` / `[Str Bytes] (Result Nil IoError)` | Create/truncate file and write UTF-8 `Str` or `Bytes` |
| `open` / `create` | `[Str] (Result File IoError)` | Open existing file for reading or create/truncate for writing (`File` implements `Reader`, `Writer`, `Closer`) |
| `stat` | `[Str] (Result FileInfo IoError)` | Metadata `struct FileInfo {:size Int :mtime Instant :is_dir? Bool}` (`Eq`, `ToStr`) |
| `exists?` | `(Fn [Str] Bool)` | `true` if `path` exists on disk |

---

## `core/time` — UTC Wall Clock, Monotonic Clock & Durations

`core/time` keeps wall-clock timestamps (`Instant`) and monotonic readings (`Mono`) strictly separate at compile time with zero hidden state. All three types (`Duration`, `Instant`, `Mono`) implement `Eq`, `Hash`, `Ord`, and `ToStr`.

```sero
import core/time [Duration Instant Mono now monotonic_now]

def start (monotonic_now)
def d ((Duration.secs 1).add (Duration.millis 500))
def t (Instant.from_unix_secs 0)
def parsed (Instant.parse_rfc3339 "2024-01-02T00:00:00Z")
def elapsed (start.elapsed)

[ (d.as_millis) (t.format_http_date) (parsed.ok?) ((elapsed.as_nanos).>= 0) ]
; => [ 1500 "Thu, 01 Jan 1970 00:00:00 GMT" true true ]
```

| Export | Signature / Methods |
|---|---|
| `now` / `monotonic_now` | `(Fn [] Instant)` / `(Fn [] Mono)` — read UTC wall clock or monotonic clock |
| `Duration` | Static: `Duration.nanos`, `micros`, `millis`, `secs` (`[Int] Duration`); methods: `.as_nanos`, `.as_micros`, `.as_millis`, `.as_secs`, `.as_secs_float`, `.add`, `.sub`, `.neg`, `.abs` |
| `Instant` | Static: `Instant.from_unix_secs`, `from_unix_millis`, `from_unix_nanos`, `parse_rfc3339`, `parse_http_date` (`(Result Instant Str)`); methods: `.unix_secs`, `.unix_millis`, `.unix_nanos`, `.add`, `.sub`, `.diff`, `.format_rfc3339`, `.format_http_date` |
| `Mono` | Methods: `.elapsed [] Duration`, `.diff [Mono Mono] Duration`, `.add [Mono Duration] Mono` |

---

## `core/crypto` — Cryptographic Primitives

Security-critical CSPRNG, hashing, HMAC, and constant-time comparison backed by Go's `crypto/*`.

```sero
import core/crypto [CryptoError InvalidLength random_bytes sha256 sha1 hmac_sha256 constant_time_eq]

def digest (sha256 ("hello".to_bytes))
def tag (hmac_sha256 ("secret".to_bytes) ("payload".to_bytes))
def same (constant_time_eq tag (hmac_sha256 ("secret".to_bytes) ("payload".to_bytes)))
def rand_ok ((random_bytes 16).ok?)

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

```sero
import core/cli [parse_args]

def raw ["deploy" "--env" "prod" "-vv" "--tag=web" "--tag" "api" "--" "--extra"]
def {:args pos :flags fl :kwargs kw} (parse_args raw)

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

```sero
import core/parser [parse]

match (parse "1.+ 2")
    (Ok ast)
        ast.count ; => 2 (`do` + `((. 1 +) 2)`)
    (Error err)
        0
```

| Export | Signature | Behavior |
|---|---|---|
| `parse` | `(Fn [Str] (Result (List Expr) Str))` | Parse Sero source into `(do ...)` AST list, or formatted parser error |
