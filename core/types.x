alias Maybe [t]
    Union Nil t

type Err [e] e

impl Eq (Err e)
    where (Eq e)
    msg = [x y]
        (unwrap x).= (unwrap y)

alias Result [e t]
    Union (Err e) t
