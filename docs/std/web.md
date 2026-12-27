# Networking, HTTP & JSON (`core/net`, `core/tls`, `core/http`, `core/json`)

All networking and HTTP primitives honor enclosing `core/conc` `TaskCtx` cancellation and implement `core/io` `Reader`, `Writer`, and `Closer`.

## `core/net` — TCP Networking

`TcpListener` implements `Closer`; `TcpConn` implements `Reader`, `Writer`, and `Closer` with `(Option Instant)` absolute deadlines (`None` clears).

```clojure
import core/conc [scope spawn ensure]
import core/io [read_all write_all]
import core/net [listen dial]

def res
    scope
        try [ln (listen "127.0.0.1:0")]
            ensure (do (ln.close) Nil)
                def addr (ln.addr)
                def srv
                    spawn
                        try [c (ln.accept)]
                            ensure (do (c.close) Nil)
                                try [msg (c.read 1024)
                                     _   (write_all c msg)]
                                    Ok Nil
                try [c (dial addr)]
                    ensure (do (c.close) Nil)
                        try [_     (write_all c ("ping".to_bytes))
                             reply (read_all c 1024)]
                            srv.await
                            Ok (reply.to_utf8_lossy)

res ; => (Ok "ping")
```

| Export | Signature / Methods |
|---|---|
| `listen` / `dial` | `[Str] (Result TcpListener IoError)` / `[Str] (Result TcpConn IoError)` |
| `TcpListener` | `.accept [TcpListener] (Result TcpConn IoError)`, `.addr [TcpListener] Str`, `Closer` |
| `TcpConn` | `Reader`, `Writer`, `Closer`, `.remote_addr`, `.local_addr`, `.set_deadline`, `.set_read_deadline`, `.set_write_deadline` (`[(Option Instant)] (Result Nil IoError)`) |

---

## `core/tls` — TLS over TCP

TLS configuration takes PEM-encoded `Bytes` (decoupled from filesystem paths, compatible with `fs/read_bytes` or in-memory secrets). `TlsListener` yields `TlsConn` (`Reader`, `Writer`, `Closer`, plus deadlines).

| Export | Signature / Definition |
|---|---|
| `TlsClientConfig` | `struct {:server_name Str :ca_pem (Option Bytes) :insecure_skip_verify Bool}` + `TlsClientConfig.default` (OS root CAs + automatic SNI) |
| `TlsServerConfig` | `struct {:cert_pem Bytes :key_pem Bytes}` |
| `dial` / `wrap_client` | `[Str TlsClientConfig] (Result TlsConn IoError)` / `[TcpConn TlsClientConfig] (Result TlsConn IoError)` |
| `listen` | `[Str TlsServerConfig] (Result TlsListener IoError)` |
| `TlsListener` / `TlsConn` | Same methods & `Reader`/`Writer`/`Closer` + deadline contract as `core/net` |

---

## `core/http` — HTTP/1.1 + HTTP/2 Server & Pooled Client

Minimal, framework-free HTTP transport. Handlers are pure `Request -> Response` functions; each request's `r.Context()` links to its `TaskCtx`, panics/`EvalError`s are isolated as HTTP `500` (notifying `:on_error`), and cancelling the enclosing `core/conc` scope triggers graceful server shutdown.

```clojure
import core/conc [scope spawn]
import core/http [
    Headers Body EmptyBody BytesBody StreamBody
    Request Response ServerConfig
    Client ClientRequest
    serve_listener
]
import core/net [listen]

def res
    scope [s]
        try [ln ((listen "127.0.0.1:0").map_err (fn [e] (e.message)))]
            def addr (ln.addr)
            anno handler [Request] Response
            defn handler [req]
                Response.text 200 (format "{} {}" (:method req) (:path req))
            spawn
                (serve_listener ln (ServerConfig.new addr) handler).map_err (fn [e] (e.message))
            def client (Client.default)
            try [resp ((client.send (ClientRequest.get (format "http://{}/hi" addr))).map_err (fn [e] (e.message)))
                 body ((resp.body_str 4096).map_err (fn [e] (e.message)))]
                s.cancel
                Ok [(:status resp) body]

res ; => (Ok [ 200 "GET /hi" ])
```

| Export | Signature / Behavior |
|---|---|
| `Headers` | Opaque immutable case-insensitive multi-valued HTTP headers (`Eq`, `ToStr`, `Empty`) — `Headers.empty`, `Headers.from`, `.get`, `.get_all`, `.has?`, `.set`, `.add`, `.remove`, `.entries` |
| `Body` | `enum Body`: `EmptyBody`, `BytesBody Bytes`, `StreamBody Reader` |
| `HttpError` | `enum HttpError`: `InvalidUrl`, `InvalidHeader`, `InvalidTls`, `RequestFailed`, `ServerFailed`, `BodyTooLarge`, `InvalidUtf8`, `Io` (+ `.message`) |
| `Request` | `{:method :url :path :raw_query :headers :body :remote_addr}` + bounded `.body_bytes [Request Int]` and `.body_str [Request Int]` |
| `Response` | `{:status :headers :body}` + `Response.new`, `Response.text`, `Response.bytes`, `Response.stream` |
| `ServerConfig` / `serve` / `serve_listener` | `ServerConfig.new [Str]` (timeouts, `:tls`, `:on_error`); `serve [ServerConfig (Fn [Request] Response)]`, `serve_listener [TcpListener ServerConfig ...]` |
| `Client` / `ClientConfig` / `ClientRequest` / `ClientResponse` | `Client.default`, `Client.new [ClientConfig]`, `client.send [ClientRequest] (Result ClientResponse HttpError)`; `ClientResponse` body is `HttpBody` (`Reader` + `Closer`), `.body_bytes`/`.body_str` auto-close |

---

## `core/json` — RFC 8259 JSON, `ToJson`, & `FromJson`

Backed by native Go RFC 8259 scanning and string escaping behind a pure-Sero API (`alias Json`, `protocol ToJson`, `protocol FromJson`, and `derive [json/ToJson json/FromJson]`). Supports full RFC 8259 string escapes (including UTF-16 surrogate pairs), strict UTF-8 validation, exact `Int` (`int64`) vs `Float` fidelity, max nesting depth 512, and deterministic sorted-key serialization (`NaN`/`Inf` serialize as `null`).

```clojure
import core/json
import core/json [Json Null DecodeError parse decode]

derive [Eq ToStr json/ToJson json/FromJson]
    struct Info {:stage Int :name Str :note (Option Str)}

def info (Info {:stage 3 :name "sero" :note None})
def encoded (info.to_json)
anno decode_info [Str] (Result Info DecodeError)
defn decode_info [s]
    decode s

[ encoded ((decode_info encoded).= (Ok info)) ] ; => [ "{\"name\":\"sero\",\"note\":null,\"stage\":3}" true ]
```

| Export | Signature / Behavior |
|---|---|
| `JsonNull` / `Null` | Dedicated unit `enum JsonNull` (`Eq`, `Hash`, `Ord`, `ToStr`) with variant `Null` representing JSON `null` (preserving `Nil`-is-void) |
| `Json` | Transparent recursive `alias Json (Union JsonNull Bool Int Float Str (Vec Json) (Map Str Json))` — no `JsonObject`/`JsonStr` wrappers |
| `ToJson` | `protocol ToJson [a]` (`anno to_json [a] Str`): direct-to-`Str` impls for `JsonNull`, `Bool`, `Int`, `Float`, `Str`, `(Vec a)`, `(Option a)`, `(Map Str v)`, and `Json` |
| `FromJson` | Static protocol `protocol FromJson [a]` (`anno from_json [Json] (Result a DecodeError)`): type-directed decoding for `JsonNull`, `Bool`, `Int`, `Float` (widens `Int`), `Str`, `Json`, `(Vec a)`, `(Option a)`, and `(Map Str v)` |
| `derive [json/ToJson json/FromJson]` | Companion derive macros (`__derive_ToJson` / `__derive_FromJson`) for concrete/generic nominal `struct` (missing `(Option t)` keys default to `None`; missing required keys report `.field` paths) and nominal `type`. User `enum`s use manual `impl` |
| `ParseError` / `DecodeError` | `ParseError {:message :offset :line :col}` (`.message`) and `DecodeError {:path :message}` (`.message`, `.at_field`, `.at_index`) |
| `parse` / `parse_bytes` | `[Str] (Result Json ParseError)` / `[Bytes] (Result Json ParseError)` |
| `decode` / `decode_bytes` | `[Str] (Result a DecodeError) where (FromJson a)` / `[Bytes] (Result a DecodeError) where (FromJson a)` |
| `stringify` / `stringify_pretty` | `[Json] Str` / `[Json Int] Str` (sorted keys, infallible) |
