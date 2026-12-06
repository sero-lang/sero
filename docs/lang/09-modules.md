# 9. Modules

Modules are directory-based and resolved relative to the project root (the directory containing `main.go`). Every non-test `.x` file in a module directory is loaded into a shared lexical environment when imported, so exported functions can lexically capture sibling helpers. Co-located `*_test.x` files are skipped during normal `import` and executed instead by `lm test` (see [core/testing](../../core/testing/testing.x)). Top-level `let`, `defn`, `struct`, `type`, `enum`, `alias`, `protocol`, and `defmacro` definitions are exported automatically. Messages implemented on a nominal `struct`/`type`/`enum` travel automatically with the type when imported, and aliased modules expose their exports via dot selectors (`m.User`, `m.fn`):

```lisp
import core my_core
import core [cond -> ->> derive]
import core/testing [describe test all eq ok]
import core/cmd [$ Command command run]
```
