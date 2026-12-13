import core [->]
import core/testing [describe test all eq]

describe "Symbol and Keyword messages"
    test "Symbol.name returns the symbol text"
        let s 'my_sym
        let dyn (Symbol "DynSym")
        let bound s.name
        all
            eq (s.name) "my_sym"
            eq (bound) "my_sym"
            eq (Symbol.name dyn) "DynSym"
            eq (-> 'piped .name) "piped"

    test "Keyword.name strips the leading colon"
        let k :dry_run
        let dyn (Keyword "timeout_ms")
        let bound k.name
        all
            eq (:port.name) "port"
            eq (k.name) "dry_run"
            eq (bound) "dry_run"
            eq (Keyword.name dyn) "timeout_ms"
            eq (-> :flag .name) "flag"
