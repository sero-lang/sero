# Testing (`core/testing` & `sero test`)

Sero ships a pure-functional testing library in `core/testing` and a built-in runner (`sero test`). Co-located `*_test.sr` files are automatically skipped during normal `import` and discovered by `sero test`.

## Writing a Test File (`math_test.sr`)

Return a `TestCase` (`test`) or `Suite` (`describe`) as the last expression of the file. Assertion macros (`eq`, `neq`, `ok`, `is_false`, `is_none`, `fail`) automatically record their call-site `line:col`.

```clojure
import core/testing [describe test all eq neq ok is_false is_none run]

anno clamp [Int Int Int] Int
defn clamp [n lo hi]
    cond
        (n.< lo) lo
        (n.> hi) hi
        else n

def suite
    describe "clamp"
        test "keeps in-range values"
            all
                eq (clamp 5 0 10) 5
                neq (clamp 5 0 10) 0
        test "clamps out-of-range bounds"
            all
                eq (clamp (5.neg) 0 10) 0
                eq (clamp 99 0 10) 10
        test "boolean and Option assertions"
            all
                ok (5.< 10)
                is_false (5.> 10)
                is_none ("abc".parse_int)

(run suite).ok? ; => true
```

In a real `*_test.sr` file, leave `describe "..."` as the final expression (no need to call `run` manually) and execute with `sero test`:

```bash
sero test                      # run all *_test.sr in current directory tree
sero test -v                   # print every test case and duration
sero test -run "clamp/keeps"   # filter by regex against full slash-joined test name
sero test core/cli/...         # run specific paths or recursive patterns
```

## API Reference

| Export | Signature / Purpose |
|---|---|
| `describe` | `(Fn [Str ..Test] Suite)` — group test cases and nested suites |
| `test` | `defmacro test [name first ..rest]` — lazy `TestCase` thunk sugar |
| `test_case` | `(Fn [Str (Fn [] Check)] TestCase)` — function constructor for `TestCase` |
| `eq` / `neq` | Assertion macros (`actual` then `expected`/`unexpected`; requires `Eq` + `ToStr`) |
| `ok` / `is_false` | `Bool` assertion macros |
| `is_none` | `(Option a)` assertion macro |
| `pass` / `fail` | `pass : (Fn [] Check)` and `defmacro fail [msg]` |
| `all` | `(Fn [..Check] Check)` — combine checks, collecting every failure in order |
| `label` | `(Fn [Str Check] Check)` — prefix failure messages while keeping `line:col` |
| `run` / `report` | `(Fn [Test] Summary)` — execute a suite in Sero (`report` also prints failures for REPL use) |
| Types | `Failure {:msg :line :col}`, `Check` (`.passed?`, `.failures`, `.messages`), `TestCase`, `Suite`, `Test`, `CaseResult` (`.passed?`, `.messages`), `Summary` (`.ok?`) |
