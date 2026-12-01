# 9. Modules

Modules are directory-based and resolved relative to the project root (the directory containing `main.go`). Every `.x` file in a module directory is loaded into a shared lexical environment when imported, so exported functions can lexically capture sibling helpers. Top-level `let`, `defn`, `struct`, `type`, `alias`, `protocol`, and `defmacro` definitions are exported automatically. Messages implemented on a nominal `struct`/`type` travel automatically with the type when imported, and aliased modules expose their exports via dot selectors (`m.User`, `m.fn`):

```lisp
import core my_core
import core [Maybe Result Ok Err -> ->>]
```
