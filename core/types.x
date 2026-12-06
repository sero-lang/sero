; Maybe (None | Some a) and Result (Err e | Ok t) are built-in prelude enums
; registered in the root environment (ast/prelude_enums.go) and re-exported by
; the `core` module so both unqualified use and `import core [Maybe Result ...]` work.
