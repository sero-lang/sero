```sero animate-parens
import core/io [println]

derive [Eq ToStr]
    enum Shape
        Point
        Circle Int
        Rect Int Int

anno describe [Shape] Str
defn describe [s]
    match s
        Point
            "point"
        (Circle r)
            format "circle(r={})" r
        (Rect w h)
            format "rect({}x{})" w h

-> [Point (Circle 5) (Rect 3 4)]
    .map describe
    .each println
```
