# `sero` Performance Architecture & Staged Roadmap

**Status:** In Progress (Stage 0 complete, Stage 1 partially implemented; baseline benchmarked 2026-12-15).

This document records measured baseline performance of `sero`'s current Phase 3 AST tree-walking evaluator, identifies the concrete runtime bottlenecks in the codebase, and defines a staged upgrade path (**Native Runtime & Quick Wins → Typed Core IR → Bytecode VM → Go Transpilation → Optional Rust/Native Backend**) structured so that work from each stage carries forward without throwaway rewrites.

---

## Goals & Non-Goals

### Goals
- Make **quick scripts, REPL, and `sero test`** fast to start (~1–2 ms) and fast to execute via a **Typed Bytecode VM** with zero external toolchain dependencies.
- Achieve **native Go-tier throughput** for production web services and CLIs via a **`sero build` Go transpilation backend** that reuses Go's `net/http`, scheduler, GC, and escape analysis directly.
- Share lowering, optimization passes, and native stdlib primitives across all backends via a single **Typed Core IR (`ir/`)** and an **`*ast.Node`-free native runtime layer**, avoiding throwaway optimizations and preventing semantic drift.
- Preserve every core `sero` invariant ([decisions.md](decisions.md)): **immutable values by default**, **no `Any`**, **no runtime `eval`**, **strict static typing**, and **host-agnostic `core/*` contracts**.

### Non-Goals
- Heavy micro-optimization of AST-specific tree-walker machinery inside `evaluator/` that would be discarded once Phase 3 moves to `vm/` and `codegen/go/` (keep `evaluator/` lean and simple for Phase 1 `defmacro` execution).
- Exposing Go FFI or mutable-by-default semantics in user `.sr` code.

---

## Baseline Measurements (2026-12-15)

Measured on **AMD Ryzen 5 9600X (6 cores / 12 threads)**, Linux loopback (`http://127.0.0.1:8080`), HTTP/1.1 keep-alive (`MaxIdleConnsPerHost: 256`), 0 errors, benchmarking an external HTML + JSON Todo app (`sero-http-sample`, `total=0` items) against minimal Go 1.26.8 `net/http` and single-process Node.js v22.22.1 `http.createServer` baselines on the same CPU:

| Stack / Endpoint | Concurrency | Throughput (req/s) | Avg | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| **Go 1.26.8 `net/http`** (`GET /style.css`) | 64 | **395,180** | 162µs | 99µs | 540µs | 818µs |
| **Go 1.26.8 `net/http`** (`GET /health` JSON) | 1 / 12 / 64 | **66.1k / 270.3k / 386.7k** | 15µs / 44µs / 165µs | 14µs / 34µs / 100µs | 22µs / 114µs / 550µs | 42µs / 251µs / 845µs |
| **Node.js v22** (`GET /style.css`, 1 proc) | 64 | **99,267** | 644µs | 589µs | 844µs | 1.03ms |
| **Node.js v22** (`GET /health` JSON, 1 proc) | 1 / 12 / 64 | **66.8k / 94.8k / 95.5k** | 15µs / 126µs / 670µs | 14µs / 103µs / 615µs | 20µs / 234µs / 865µs | 42µs / 333µs / 1.03ms |
| **Sero `core/http`** (`GET /style.css`) | 12 / 64 | **75,171 / 81,848** | 159µs / 782µs | 118µs / 525µs | 403µs / 2.26ms | 630µs / 3.55ms |
| **Sero `core/http`** (`GET /` HTML render) | 12 / 64 | **46,182 / 48,552** | 260µs / 1.32ms | 194µs / 1.02ms | 623µs / 3.61ms | 905µs / 5.27ms |
| **Sero `core/http`** (`GET /health` JSON) | 1 / 12 / 64 | **6.1k / 19.9k / 21.1k** | 164µs / 604µs / 3.04ms | 139µs / 541µs / 2.36ms | 324µs / 1.28ms / 7.42ms | 413µs / 1.69ms / 10.72ms |
| **Sero `core/http`** (`GET /api/todos` JSON) | 12 / 64 | **15,426 / 15,229** | 778µs / 4.20ms | 716µs / 3.30ms | 1.57ms / 10.49ms | 2.00ms / 14.67ms |

### Observed Bottlenecks in the Current Codebase
1. **Pure-Sero hot paths in stdlib:**
   - `core/json` (`core/json/stringify.sr`, `core/json/parse.sr`) walks bytes, sorts map keys via Sero closures, and escapes strings inside the AST evaluator. That made 46-byte `GET /health` JSON (21.1k req/s) **2.3× slower** than rendering a full HTML page (`GET /`, 48.6k req/s, which relies on Go-backed `format` and `Str.join`).
   - `core/http/transport.sr` (`__adapt_handler`) eagerly runs `Headers.from` (recursive pure-Sero `Map.assoc` per header) and `Headers.__to_pairs` (`sort_by` with a Sero comparator) on every HTTP request, even when handlers never inspect request headers.
2. **Multi-core `sync.RWMutex` contention on read-only environments (`ast/env.go`):**
   - `Environment.Get` and `GetBuiltinMethod` call `cur.mu.RLock()` / `RUnlock()` on shared module/root frames on every symbol lookup. Under 12+ concurrent goroutines, atomic counter updates on `RWMutex` bounce a single cache line across cores (limiting `c=1 → c=12` scaling on `/health` to ~3.3× on a 6C/12T CPU).
3. **Per-step and per-call AST/map allocations:**
   - `evaluator/eval.go` calls `ast.Cdr(form)` on every list evaluation (`ast/list.go` allocates a fresh `&ast.List{}` every time).
   - `evaluator/dispatch.go` (`applyFn`) allocates a new `ast.ExtendEnvironment` (`map[string]ast.Node`) and `&tailCall{}` on every function call and every TCO loop iteration.
   - All primitive values (`Int`, `Float`, `Bool`) are boxed heap pointers (`ast.Node`) carrying `*tokens.Token` and `ast.TypeAsserter`.
   - `ast/struct.go` stores struct fields in `map[string]*StructField` rather than positional slots.
4. **Algorithmic $O(N^2)$ traps in immutable collections:**
   - `evaluator/vec.go`: `Vec.conj`, `Vec.assoc`, `Vec.rest`, `take`, `drop`, and `subvec` clone the entire backing slice (`O(N)` per op → `O(N²)` when building a `Vec` in a recursive loop).
   - `evaluator/map.go`: `Map.assoc` / `Map.dissoc` call `cloneMapBuckets` copying the entire Go `map` on every update (`O(N²)` in a loop) and dispatch `Hash` / `Eq` through `applyProtocolFn` even for `Str`/`Int` keys.

---

## Core Zero-Throwaway Architecture

The pipeline evolves by inserting **Phase 2.5 (`ir/`)** between the existing `typechecker` and execution backends, paired with an **`*ast.Node`-free native Go runtime**:

```
source → lexer → parser
       → Phase 1: evaluator.MacroExpand   (existing AST evaluator stays forever for defmacro)
       → Phase 2: typechecker.Check       (static types, unification, coherence, exhaustiveness)
       → Phase 2.5: Lowering → ir/        (Typed Core IR — shared by ALL backends)
            ├── Backend A: vm/            (Typed Bytecode VM — scripts, REPL, `sero test`)
            ├── Backend B: codegen/go/    (Go Transpiler — `sero build`, native Go speed)
            └── Backend C: codegen/rust/  (Optional future — zero-GC / COW/FBIP ceiling)
```

- **Why `evaluator/` stays alive:** `defmacro` operates on plain `*ast.List` / `*ast.Node` values at expansion time (Phase 1). Keeping `evaluator/` for Phase 1 avoids complicating `vm/` or `codegen/` with AST-value macro execution.
- **Why `ir/` prevents wasted effort:** All tricky language semantics—destructuring, `match` decision trees, dot/protocol dispatch, closure captures, tail-call marking, field offsets, and enum tags—are lowered **once** in `ir/` instead of separately in a VM and each transpiler.

---

## Staged Implementation Plan

### Stage 0: Profiling & Benchmark Harness
- [x] Add `--cpuprofile <file>`, `--memprofile <file>`, and `--pprof-addr <addr>` flags (via Go `runtime/pprof`) to `sero run` and `sero test` so every optimization is measured rather than guessed.
- [x] Add a repeatable benchmark suite (`evaluator/perf_bench_test.go`) covering tight TCO loops, `Vec`/`Map` construction, `match`, JSON parse/stringify, and `core/http` (`/health`, `/`, `/style.css`).

### Stage 1: Shared Native Runtime, Stdlib Hot Paths & Lock-Free Envs *(100% permanent)*
*Expected impact: HTTP JSON `/health` **~21k → ~70k–110k req/s**, plus clean runtime boundaries for VM and Go codegen.*

- [ ] **Extract `*ast.Node`-free native runtime (`runtime/` or `stdgo/`):**
  - Separate pure Go runtime implementations (taking/returning native Go types like `string`, `[]byte`, `int64`, `http.Header`) from thin `*ast.Node` adapter glue in `evaluator/`.
  - Later, `vm/` wraps the same package with compact `vm.Value` adapters, and `codegen/go/` calls it directly with zero wrapper overhead.
- [x] **Native Go shims for hot web stdlib paths (behind private `__*` shims, preserving `.sr` APIs):**
  - `core/json`: Go-backed RFC 8259 parser/serializer (`evaluator/json.go`, `evaluator/json_parse.go`) keeping identical `Json` / `ParseError` semantics and deterministic sorted keys.
  - `core/http`: Go-backed `Headers` (`evaluator/http_headers.go`, `http_server.go`, `http_bridge.go`) replacing pure-Sero loops in `core/http/transport.sr`.
- [ ] **Fix $O(N)$ slice copies & add `Vec`/`Map` structural sharing:**
  - Make `Vec.rest`, `Vec.take`, `Vec.drop`, `Vec.subvec` **$O(1)$ zero-copy** using capacity-clamped Go sub-slices (`src[start:end:end]`).
  - Move `Vec` and `Map` in the shared runtime to **32-way persistent trees (RRB-Tree / HAMT)** for $O(\log_{32} N)$ immutable `conj`/`assoc`/`dissoc`, with fast-path hashing/equality for `Str` and `Int` keys.
  - Add a scoped `StrBuilder` (parallel to `core/io.BytesWriter`) for hot string/HTML assembly loops if profiling shows string allocation pressure.
- [x] **Tiny, permanent `evaluator/` fixes (also speed up Phase 1 macros):**
  - Add `Environment.Freeze()` for loaded non-REPL module frames (`ast/env.go`, `evaluator/env_freeze.go`) so `Get` and `GetBuiltinMethod` read `store` without `sync.RWMutex` contention across CPU cores.
  - Pass `form.Value[1:]` slices directly in `evaluator/eval.go` instead of heap-allocating via `ast.Cdr`.

### Stage 2: Typed Core IR (`ir/`, Phase 2.5) *(100% shared across VM, Go, and Rust)*
*Enabler stage — extends Phase 2's `DotResolutionTable` (`ast/dot_resolution.go`) into a full backend-agnostic IR.*

- [ ] **Static resolution:**
  - Resolve locals to dense integer slot IDs (`Local(idx)`).
  - Compute explicit closure **capture lists** (`Captures: [...]`) for every `fn`.
  - Resolve module globals & imports to canonical `(ModuleID, GlobalID)`.
  - Assign fixed positional **field offsets** to every `struct` type and dense integer **variant tags** to every `enum`.
- [ ] **Single-place lowering of syntax sugar:**
  - Lower deep destructuring (`def`, `let`, `defn`, `fn`) into primitive `FieldGet`, `VecGet`, `Unwrap`, and local binds.
  - Compile `match` into a static decision tree / tag switch (`SwitchTag`, `SwitchLit`, `TypeTest`).
  - Lower dot selectors, inherent `impl`, and `protocol` calls into explicit `CallStatic`, dictionary-passed generic calls (`where (Proto a)`), or existential vtable calls.
  - Explicitly mark tail positions (`TailCall` and `SelfTailCall`).
  - Record concrete generic instantiations so AOT backends can monomorphize hot generic functions while the VM can run erased bytecode for fast startup.
- [ ] **Backend-agnostic `ir/` optimization passes (free speedup for both VM and transpilers):**
  - **Constant folding & lifting:** Evaluate pure constant expressions once (e.g. static `str.to_bytes`, constant `format` segments, static `Map.from` literals).
  - **Small-function & callback inlining:** Inline tiny helpers and 1-expression lambdas passed to `.map`/`.filter`/`.reduce`, eliminating closure allocation and enabling loop fusion.
- [ ] **IR verifier:** Type-check lowered IR invariants in tests before handing it to backends.

### Stage 3: Typed Bytecode VM (`vm/`) — Scripts, REPL & `sero test`
*Expected impact: ~10×–30× faster pure-Sero compute, **~120k–200k+ req/s** HTTP JSON/HTML, ~1–2 ms script startup.*

- [ ] **Compact tagged `Value`** (e.g., 16-byte struct `{Kind uint8, Num uint64, Ptr any}`): unboxed `Int`, `Float`, `Bool`, `Nil` with zero heap boxing for arithmetic and comparisons; flat `[]Value` payload for structs and enums.
- [ ] **Typed bytecode instruction set** compiled from `ir/`:
  - Specialized opcodes (`ADD_INT`, `SUB_INT`, `LT_INT`, `GET_LOCAL`, `GET_UPVALUE`, `GET_FIELD`, `MAKE_STRUCT`, `MAKE_ENUM`, `SWITCH_TAG`, `CALL_STATIC`, `TAIL_CALL`, `CALL_NATIVE`).
- [ ] **Flat `[]Value` call stack & zero-allocation TCO:**
  - Replace map-backed `Environment` frames with slice-indexed call frames on a reusable goroutine-local `[]Value` stack.
  - `TAIL_CALL` overwrites the current frame's argument slots in place and jumps to `ip = 0` with zero heap allocation.
- [ ] **Startup caching (for `#!/usr/bin/env sero` scripts & CLIs):**
  - Pre-compile embedded `core/*` stdlib into serialized bytecode at `go build` time and embed it alongside `core.FS`.
  - Cache compiled user/package module bytecode in `$SERO_CACHE` keyed by content hash + Sero compiler version.
- [ ] **REPL compatibility:** Support staged top-level redefinition via indirection through module global slots while keeping compiled function bodies fast.

### Stage 4: Go Transpilation Backend (`sero build` → `codegen/go/`) — Production Speed
*Expected impact: **~350k–400k+ req/s** on `/health` (native Go `net/http` speed), static single binary, zero interpreter overhead.*

- [ ] **Direct `ir/` → Go lowering:**
  - `struct` → Go `struct` (immutable value copy; Go escape analysis keeps short-lived structs stack-allocated).
  - `type Wrapper T` → Go defined type (`type UserId int64`, zero runtime overhead).
  - `enum` → flat tagged Go `struct` for non-recursive/small enums (avoids interface boxing) or sealed interface for recursive enums.
  - `SelfTailCall` → Go `for { ... }` loop (guarantees Sero's O(1)-stack TCO semantics on Go's stack); general mutual tail calls via trampoline where needed.
  - Constrained generics (`where (Proto a)`) → monomorphized concrete Go functions using Stage 2 instantiation metadata (or Go generics + dictionary structs).
  - `core/conc` (`scope`, `spawn`, `Chan`, `Atom`, `select`) and `core/http` → direct calls to Go goroutines, `context.Context`, `chan T`, `atomic.Pointer[T]`, `net/http`, and Stage 1's shared runtime.
- [ ] **Web I/O polish:** Optional push-based streaming response callback (`fn [Writer] Nil`) so large HTML/JSON responses write directly to `http.ResponseWriter` without intermediate whole-body buffers.
- [ ] **CLI integration:** `sero build [-o out] [pkg|file.sr]` runs Phase 1 (macros) → Phase 2 (types) → Phase 2.5 (`ir/`) → `codegen/go/` → `go build`.

### Stage 5 (Optional / Future): Rust / Native Backend (`codegen/rust/`)
*Only needed if future workloads outgrow Go's GC tail latency or target Rust/`hyper` throughput.*

- [ ] Consume the exact same `ir/` without modifying earlier phases.
- [ ] Emit `Arc<T>` + `Arc::make_mut` for immutable structs/collections to gain automatic **Copy-on-Write (COW) / FBIP** (in-place mutation when `rc == 1`, zero GC pauses — see [decisions.md](decisions.md)).
- [ ] Port the Stage 1 native runtime contract (`core/http`, `core/net`, `core/tls`, `core/conc`, `core/json`, `core/crypto`, `core/fs`, `core/time`) onto Rust crates (`tokio`, `hyper`, `rustls`, `serde_json`).

---

## Verification & Quality Guardrails

1. **Differential Testing Across Backends:** From Stage 3 onward, CI runs the full self-hosted test suite (`core/*_test.sr` and integration tests) against **every active backend** (Tree-Walker, Bytecode VM, and `sero build` Go binary) and asserts identical outputs and error behavior.
2. **Protect Compilation-Friendly Language Invariants:** Strictly preserve no runtime `eval`, no `Any` top type, closed `enum`s, nominal `struct`/`type` wrappers, and static `where` coherence — every dynamic escape hatch would undermine unboxed VM opcodes and AOT monomorphization.

---

## Stage Summary

| Stage | Deliverable | Reused By | Throwaway Work | Est. `/health` (9600X) |
|---|---|---|---|---:|
| **0** | `pprof` flags + benchmark suite | All stages | 0% | 21k req/s *(baseline)* |
| **1** | Shared native Go runtime (`core/json`, `core/http` headers), persistent `Vec`/`Map`, frozen env | Tree-walker, VM, Go transpiler | ~0% | ~70k–110k req/s |
| **2** | Typed Core IR (`ir/`, Phase 2.5) + IR optimizations | VM, Go transpiler, future Rust | 0% | *(shared enabler)* |
| **3** | Typed Bytecode VM (`vm/`) + bytecode cache | Scripts, REPL, `sero test` | 0% | ~120k–200k req/s |
| **4** | Go Transpiler (`sero build` / `codegen/go/`) | Production services & CLIs | 0% | ~350k–400k req/s |
| **5** | Rust Transpiler *(optional)* | Ultra-low-latency / zero-GC | 0% (reuses `ir/`) | Rust / Hyper tier |
