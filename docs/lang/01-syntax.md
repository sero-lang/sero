# 1. Syntax Fundamentals

## Top-Level Expressions

Any expression starting at column 1 (no leading whitespace) begins a new top-level list:

```lisp
+ 1 2
concat "Hello " "world"
```

## Indentation and Nested Lists

Each increase in indentation opens a nested list inside the enclosing form. **Indentation uses 4 spaces per level** (tabs outside string literals are not allowed), and indentation may only increase by one level at a time:

```lisp
anno greet [Str] Str
defn greet [name]
    let greeting
        if (= name "alice") "Yo" "Hello"
    concat greeting " " name
```

The block above parses equivalently to:

```lisp
(anno greet [Str] Str)
(defn greet [name]
  (let greeting
    (if (= name "alice") "Yo" "Hello"))
  (concat greeting " " name))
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

A leading Unix shebang line (`#!...`) at byte 0 (line 1, column 1) is also skipped while preserving line numbers so standalone scripts can be made executable with `#!/usr/bin/env lm`.
