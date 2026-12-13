# 1. Syntax Fundamentals

## Top-Level Expressions

Any expression starting at column 1 (no leading whitespace) begins a new top-level list:

```lisp
+ 1 2
"".join ["Hello " "world"]
```

## Indentation and Nested Lists

Each increase in indentation opens a nested list inside the enclosing form. **Indentation uses 4 spaces per level** (tabs outside string literals are not allowed), and indentation may only increase by one level at a time:

```lisp
anno greet [Str] Str
defn greet [name]
    let greeting
        if (= name "alice") "Yo" "Hello"
    " ".join [greeting name]
```

The block above parses equivalently to:

```lisp
(anno greet [Str] Str)
(defn greet [name]
  (let greeting
    (if (= name "alice") "Yo" "Hello"))
  ((. " " join) [greeting name]))
```

## Inline Classic Lists

Standard Lisp parentheses `(...)` can be used anywhere inline for nested lists:

```lisp
+ 1 2 (+ 3 4)
```

## Line Continuation & Comma Formatting

`,` is purely a formatting and grouping character:

- **Leading `,` (line continuation):** Outside delimiters (`(...)`, `[...]`, `{...}`), a line whose first non-space character is `,` swallows all whitespace before it (including newlines, blank/comment-only lines, and leading spaces), continuing the innermost open list of the previous logical line without starting a new indented list. Leading spaces before `,` are free-form for visual alignment:

```lisp
type Atom
    Union Int
               , Str
               , Bool
               , Keyword

+ 1,000
  , 2,500
  , 500
```

- **Mid-line `,` (whitespace):** Outside strings and adjacent digits, `,` is whitespace (`[1, 2, 3]`, `{:name "a", :age 3}`). A trailing `,` at the end of a line does **not** continue onto the next line.
- **Digit grouping `,`:** A `,` directly between two digits groups digits inside an integer literal (`1,000,000` is `1000000`, `[1,000, 2,000]` is `[1000 2000]`, `[1,2,3]` is `[123]`).
- **Inside delimiters (`(...)`, `[...]`, `{...}`):** Leading spaces on subsequent lines are treated as whitespace for free alignment.

```lisp
[ 1 2
, 3 4 ]
```

## Comments

A `;` outside a string literal starts a comment that runs to the end of the line. Everything after `;` on that line is ignored, closing delimiters included. A comment-only line counts as a blank line: it never opens or closes an indented block, whatever its indentation.

```lisp
; this is a comment
; this is another line
anno add [Int Int] Int ; trailing comment
defn add [x y]
    ; comment inside the body
    + x y
```

Because the comment swallows the rest of the line, `(+ 1 2 ; add)` is a syntax error (`Expected ).`). Close the delimiter on a later line instead:

```lisp
(+ 1 2 ; add
)
```

`;` cannot appear inside a symbol name (`x;y` is the symbol `x` followed by a comment). A `;` inside a string (`"a;b"`) is part of the string.

A leading Unix shebang line (`#!...`) at byte 0 (line 1, column 1) is also skipped while preserving line numbers so standalone scripts can be made executable with `#!/usr/bin/env sero`.

## Doc Comments (`;;`)

A line-leading double semicolon `;;` (exactly two semicolons, **not** `;;;` or more) is a **doc comment** that attaches structured documentation to the immediately following declaration:

- **Merging & whitespace:** Consecutive `;;` lines at the same indentation merge into a single doc comment, stripping `;;` and at most one leading space per line (preserving Markdown and indented code blocks) and joining lines with `\n`.
- **Ordinary comments remain ignored:** Single `;`, banners (`;;;`+), trailing `;;` after code on a line, and `;;` inside `(...)` or `[...]` are ordinary ignored comments.
- **Lowering:** Outside `{...}`, `;;` lowers in the parser to the plain Lisp special form `(doc "...")` so macros can inspect or synthesize `(doc ~desc)` directly. Inside `{...}` struct type definitions, line-leading `;;` attaches to the following `:keyword` field.
- **Supported targets:** `defn` (above `anno` or directly above `defn`), `defmacro`, `struct` (and its fields), `enum` (and its variants), `type`, `alias`, `protocol` (and its function `anno`s), `impl Type` type functions (above `anno` or `defn`), protocol `impl Protocol Type` `defn`s (optional override), `let` bindings, and declarations wrapped in `derive [...]`.
- **Static checks (Phase 2):** Duplicate doc comments, dangling doc comments (at the end of a file, block, `enum`, `protocol`, or `impl`), doc comments before non-declarations (`if`, calls, `impl` blocks, `import`, etc.), and `;;` inside struct value literals or patterns are compile-time `TypeError`s.

```lisp
;; Adds two integers.
;;
;;   add 1 2 ; => 3
anno add [Int Int] Int
defn add [x y]
    + x y

;; A user record.
struct User {
    ;; Full display name.
    :name Str
    ;; Age in years.
    :age Int
}
```
