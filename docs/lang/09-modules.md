# 9. Modules

Modules are directory-based and resolved relative to the project root (the directory containing `main.go`). Every non-test `.sr` file in a module directory is loaded into a shared lexical environment when imported, so exported functions can lexically capture sibling helpers. Co-located `*_test.sr` files are skipped during normal `import` and executed instead by `sero test` (see [core/testing](../../core/testing/testing.sr)). Top-level `let`, `defn`, `struct`, `type`, `enum` (plus its variants), `alias`, `protocol`, and `defmacro` definitions are exported automatically. Type functions and protocol implementations attached to a nominal `struct`/`type`/`enum` travel automatically with the type when imported, and aliased/unaliased modules expose their exports via `<module>/<member>` qualifiers (`m/User`, `m/Point`, `m/fn`, `m/User.greet`, `os/args`, `c/->`) — keeping `.` strictly for type and protocol functions:

```lisp
import core/os os
import core [cond -> ->> derive]
import core/testing [describe test all eq ok]
import core/cmd [$ Command command run]

os/args
```
