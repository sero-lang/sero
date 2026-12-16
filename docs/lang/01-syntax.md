# 1. Syntax

## Top-Level Expressions & Indentation

A line starting at column 1 begins a top-level expression (no outer parentheses). Each **4-space indentation level** opens a nested list. Tabs outside strings are rejected, and indentation may only increase by one level at a time.

```clojure
anno greet [Str] Str
defn greet [name]
    def greeting
        if (name.= "alice") "Yo" "Hello"
    " ".join [greeting name]

greet "alice" ; => "Yo alice"
```

That code parses equivalently to:

<!-- doc:skip -->
```clojure
(anno greet [Str] Str)
(defn greet [name]
  (def greeting
    (if ((. name =) "alice") "Yo" "Hello"))
  ((. " " join) [greeting name]))
```

## Inline Lists

Classic Lisp parentheses `(...)` work anywhere inline:

```clojure
1.+ (2.* 3) ; => 7
```

## Line Continuation & Commas (`,`)

`,` is purely for formatting and digit grouping:

- **Leading `,`:** Outside `(...)`, `[...]`, `{...}`, a line whose first non-space character is `,` continues the previous logical line without opening a new indented list. Alignment spaces before `,` are free-form.
- **Mid-line `,`:** Treated as whitespace (`[1, 2, 3]`, `{:a 1, :b 2}`). A trailing `,` does **not** continue onto the next line.
- **Between digits:** Groups digits in integer literals (`1,000,000` is `1000000`, `[1,2,3]` is `[123]`).
- **Inside delimiters:** Leading spaces on subsequent lines inside `(...)`, `[...]`, `{...}` are whitespace for free alignment.

```clojure
alias Atom
    Union Int
               , Str
               , Bool
               , Keyword

def total
    Int.+ 1,000
        , (2,500.+ 500)

def grid
    [ 1 2
    , 3 4 ]

[total (grid.count)] ; => [ 4000 4 ]
```

## Comments & Shebangs

- **`;`** starts a comment to the end of the line (including any closing delimiters on that line). Comment-only lines act like blank lines and never change indentation.
- **`#!...`** on line 1, column 1 is skipped so standalone scripts can start with `#!/usr/bin/env sero`.

```clojure
; Full-line comment
anno add [Int Int] Int ; trailing comment
defn add [x y]
    ; comment inside body
    x.+ y

(1.+ 2 ; close paren on the next line
)
```

> **Note:** `;` cannot appear inside a symbol (`x;y` is `x` followed by a comment). Inside strings (`"a;b"`), `;` is literal.

## Doc Comments (`;;`)

A line-leading **exact `;;`** (not `;` and not `;;;`+) attaches Markdown documentation to the immediately following declaration or struct field:

- Consecutive `;;` lines at the same indent merge with `\n`, stripping `;;` and at most one leading space.
- Supported targets: `defn` (above `anno` or `defn`), `defmacro`, `struct` (and `:keyword` fields), `enum` (and variants), `type`, `alias`, `protocol` (and method `anno`s), `impl Type` methods, `impl Protocol Type` methods, `def` bindings, and `derive [...]` wrappers.
- Duplicate, dangling, or misplaced `;;` comments (e.g. above `impl`, `if`, or calls) are compile-time errors — use single `;` for ordinary comments.

```clojure
;; Adds two integers.
;;
;;   add 1 2 ; => 3
anno add [Int Int] Int
defn add [x y]
    x.+ y

;; A user record.
struct User {
    ;; Full display name.
    :name Str
    ;; Age in years.
    :age Int
}

add 1 2 ; => 3
```
