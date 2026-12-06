; Option (None | Some a) and Result (Ok t | Error e) are built-in prelude enums
; registered in the root environment (ast/prelude_enums.go) and re-exported by
; the `core` module so both unqualified use and `import core [Option Result ...]` work.
