alias Maybe [t]
    Union Nil t

type Ok [t] t
type Err [e] e

alias Result [e t]
    Union (Err e) (Ok t)
