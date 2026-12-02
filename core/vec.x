protocol Empty [a]
    anno empty? [a] Bool

impl Empty (Vec a)
    msg empty? [v]
        = (v.len) 0
