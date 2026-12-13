;; Protocol for collections and values that can be tested for emptiness.
protocol Empty [a]
    ;; Returns true when the value contains no elements.
    anno empty? [a] Bool

impl Empty Bytes
    defn empty? [b]
        = (b.count) 0
