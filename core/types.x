alias Maybe [t]
    Union Nil t

type Ok [t] t
type Err [e] e

impl Eq (Ok a)
    where (Eq a)
    msg = [x y]
        (unwrap x).= (unwrap y)

impl Eq (Err e)
    where (Eq e)
    msg = [x y]
        (unwrap x).= (unwrap y)

alias Result [e t]
    Union (Err e) (Ok t)
