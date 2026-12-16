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
            ensure (do (def _ (ln.close)) Nil)
                def addr (ln.addr)
                def srv
                    spawn
                        try [c (ln.accept)]
                            ensure (do (def _ (c.close)) Nil)
                                try [msg (c.read 1024)
                                     _   (write_all c msg)]
                                    Ok Nil
                try [c (dial addr)]
                    ensure (do (def _ (c.close)) Nil)
                        try [_     (write_all c ("ping".to_bytes))
                             reply (read_all c 1024)]
                            def _ (srv.await)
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
                Response.text 200 (format "{} {}" (req :method) (req :path))
            def _
                spawn
                    (serve_listener ln (ServerConfig.new addr) handler).map_err (fn [e] (e.message))
            def client (Client.default)
            try [resp ((client.send (ClientRequest.get (format "http://{}/hi" addr))).map_err (fn [e] (e.message)))
                 body ((resp.body_str 4096).map_err (fn [e] (e.message)))]
                s.cancel
                Ok [(resp :status) body]

res ; => (Ok [ 200 "GET /hi" ])
```

| Export | Signature / Behavior |
|---|---|
| `Headers` | Case-insensitive multi-valued `(Map Str (Vec Str))` (`Eq`, `ToStr`, `Empty`) — `Headers.empty`, `Headers.from`, `.get`, `.get_all`, `.has?`, `.set`, `.add`, `.remove`, `.entries` |
| `Body` | `enum Body`: `EmptyBody`, `BytesBody Bytes`, `StreamBody Reader` |
| `HttpError` | `enum HttpError`: `InvalidUrl`, `InvalidHeader`, `InvalidTls`, `RequestFailed`, `ServerFailed`, `BodyTooLarge`, `InvalidUtf8`, `Io` (+ `.message`) |
| `Request` | `{:method :url :path :raw_query :headers :body :remote_addr}` + bounded `.body_bytes [Request Int]` and `.body_str [Request Int]` |
| `Response` | `{:status :headers :body}` + `Response.new`, `Response.text`, `Response.bytes`, `Response.stream` |
| `ServerConfig` / `serve` / `serve_listener` | `ServerConfig.new [Str]` (timeouts, `:tls`, `:on_error`); `serve [ServerConfig (Fn [Request] Response)]`, `serve_listener [TcpListener ServerConfig ...]` |
| `Client` / `ClientConfig` / `ClientRequest` / `ClientResponse` | `Client.default`, `Client.new [ClientConfig]`, `client.send [ClientRequest] (Result ClientResponse HttpError)`; `ClientResponse` body is `HttpBody` (`Reader` + `Closer`), `.body_bytes`/`.body_str` auto-close |

---

## `core/json` — Pure-Sero RFC 8259 JSON

Implemented in 100% pure Sero over O(1) `Bytes` indexing (zero Go shims). Supports full RFC 8259 string escapes (including UTF-16 surrogate pairs), strict validation, max nesting depth 512, and deterministic sorted-key serialization (`NaN`/`Inf` serialize as `null`).

```clojure
import core/json [Json JsonObject JsonStr JsonInt parse stringify stringify_pretty]

def obj
    JsonObject
        Map.from [
            ["name" (JsonStr "sero")]
            ["stage" (JsonInt 3)]
        ]
def encoded (stringify obj)
def decoded (parse encoded)

[ encoded (decoded.= (Ok obj)) ] ; => [ "{\"name\":\"sero\",\"stage\":3}" true ]
```

| Export | Signature / Behavior |
|---|---|
| `Json` | `enum Json` (`Eq`, `ToStr`): `JsonNull`, `JsonBool Bool`, `JsonInt Int`, `JsonFloat Float`, `JsonStr Str`, `JsonArray (Vec Json)`, `JsonObject (Map Str Json)` |
| `ParseError` | `struct {:message Str :offset Int :line Int :col Int}` (`Eq`, `ToStr`, `.message`) |
| `parse` / `parse_bytes` | `[Str] (Result Json ParseError)` / `[Bytes] (Result Json ParseError)` |
| `stringify` / `stringify_pretty` | `[Json] Str` / `[Json Int] Str` (sorted keys, infallible) |
