alias Maybe [t]
    Union Nil t

derive [Eq]
    type Err [e] e

alias Result [e t]
    Union (Err e) t
