; CLI argument parsing built on top of core/os.args.
; Splits raw argv tokens into positional args, bare flags (Flags), and
; key-value options (Kwargs) using standard Unix/GNU flag conventions.

import core [Maybe Empty and]
import core/os os

type Flags (Vec Str)

impl Eq Flags
    msg = [a b]
        = (unwrap a) (unwrap b)

impl Empty Flags
    msg empty? [f]
        = ((unwrap f).len) 0

impl Flags
    anno has? [Flags Str] Bool
    msg has? [f name]
        let items (unwrap f)
        anno go [Int] Bool
        defn go [i]
            match (items.get i)
                Nil
                    false
                item
                    if (= item name)
                        true
                        go (i.+ 1)
        go 0

    anno count [Flags Str] Int
    msg count [f name]
        let items (unwrap f)
        anno go [Int Int] Int
        defn go [i acc]
            match (items.get i)
                Nil
                    acc
                item
                    if (= item name)
                        go (i.+ 1) (acc.+ 1)
                        go (i.+ 1) acc
        go 0 0

    anno all [Flags] (Vec Str)
    msg all [f]
        unwrap f

type Kwargs (Vec [Str Str])

impl Eq Kwargs
    msg = [a b]
        = (unwrap a) (unwrap b)

impl Empty Kwargs
    msg empty? [kw]
        = ((unwrap kw).len) 0

impl Kwargs
    anno get [Kwargs Str] (Maybe Str)
    msg get [kw name]
        let items (unwrap kw)
        anno go [Int] (Maybe Str)
        defn go [i]
            if (i.< 0)
                nil
                match (items.get i)
                    Nil
                        nil
                    [k v]
                        if (= k name)
                            v
                            go (i.- 1)
        go ((items.len).- 1)

    anno get_all [Kwargs Str] (Vec Str)
    msg get_all [kw name]
        let items (unwrap kw)
        anno go [Int (Vec Str)] (Vec Str)
        defn go [i acc]
            match (items.get i)
                Nil
                    acc
                [k v]
                    if (= k name)
                        go (i.+ 1) (acc.push v)
                        go (i.+ 1) acc
        go 0 []

    anno keys [Kwargs] (Vec Str)
    msg keys [kw]
        let items (unwrap kw)
        anno seen? [(Vec Str) Str Int] Bool
        defn seen? [xs target i]
            match (xs.get i)
                Nil
                    false
                item
                    if (= item target)
                        true
                        seen? xs target (i.+ 1)
        anno go [Int (Vec Str)] (Vec Str)
        defn go [i acc]
            match (items.get i)
                Nil
                    acc
                [k _]
                    if (seen? acc k 0)
                        go (i.+ 1) acc
                        go (i.+ 1) (acc.push k)
        go 0 []

    anno entries [Kwargs] (Vec [Str Str])
    msg entries [kw]
        unwrap kw

struct ParsedArgs {
    :args (Vec Str)
    :flags Flags
    :kwargs Kwargs
}

impl Eq ParsedArgs
    msg = [a b]
        let sa {:args (a :args) :flags (a :flags) :kwargs (a :kwargs)}
        let sb {:args (b :args) :flags (b :flags) :kwargs (b :kwargs)}
        = sa sb

anno parse_args [(Vec Str)] ParsedArgs
defn parse_args [raw]
    anno starts_with_digit? [Str] Bool
    defn starts_with_digit? [s]
        match (s.slice 0 1)
            Nil
                false
            ch
                match (ch.parse_int)
                    Nil
                        false
                    _
                        true

    anno is_flag_token? [Str] Bool
    defn is_flag_token? [tok]
        if (= tok "--")
            true
            if (tok.starts_with? "--")
                ((tok.trim_prefix "--").starts_with? "=").not
                if (and (tok.starts_with? "-") ((= tok "-").not))
                    do
                        let short_rest (tok.trim_prefix "-")
                        and ((short_rest.starts_with? "=").not) ((starts_with_digit? short_rest).not)
                    false

    anno push_rest [Int (Vec Str)] (Vec Str)
    defn push_rest [i acc]
        match (raw.get i)
            Nil
                acc
            tok
                push_rest (i.+ 1) (acc.push tok)

    anno push_cluster [Str Int (Vec Str)] (Vec Str)
    defn push_cluster [s j acc]
        match (s.slice j (j.+ 1))
            Nil
                acc
            ch
                push_cluster s (j.+ 1) (acc.push ch)

    anno step [Int (Vec Str) (Vec Str) (Vec [Str Str])] ParsedArgs
    defn step [i pos fl kw]
        match (raw.get i)
            Nil
                ParsedArgs {
                    :args pos
                    :flags (Flags fl)
                    :kwargs (Kwargs kw)
                }
            tok
                if (= tok "--")
                    ParsedArgs {
                        :args (push_rest (i.+ 1) pos)
                        :flags (Flags fl)
                        :kwargs (Kwargs kw)
                    }
                    if (tok.starts_with? "--")
                        do
                            let long_rest (tok.trim_prefix "--")
                            match (long_rest.split_once "=")
                                Nil
                                    match (raw.get (i.+ 1))
                                        Nil
                                            step (i.+ 1) pos (fl.push long_rest) kw
                                        next
                                            if (is_flag_token? next)
                                                step (i.+ 1) pos (fl.push long_rest) kw
                                                step (i.+ 2) pos fl (kw.push [long_rest next])
                                [k v]
                                    if (k.empty?)
                                        step (i.+ 1) (pos.push tok) fl kw
                                        step (i.+ 1) pos fl (kw.push [k v])
                        if (and (tok.starts_with? "-") ((= tok "-").not))
                            do
                                let short_rest (tok.trim_prefix "-")
                                if (starts_with_digit? short_rest)
                                    step (i.+ 1) (pos.push tok) fl kw
                                    match (short_rest.split_once "=")
                                        Nil
                                            if (= (short_rest.len) 1)
                                                match (raw.get (i.+ 1))
                                                    Nil
                                                        step (i.+ 1) pos (fl.push short_rest) kw
                                                    next
                                                        if (is_flag_token? next)
                                                            step (i.+ 1) pos (fl.push short_rest) kw
                                                            step (i.+ 2) pos fl (kw.push [short_rest next])
                                                step (i.+ 1) pos (push_cluster short_rest 0 fl) kw
                                        [k v]
                                            if (k.empty?)
                                                step (i.+ 1) (pos.push tok) fl kw
                                                step (i.+ 1) pos fl (kw.push [k v])
                            step (i.+ 1) (pos.push tok) fl kw

    step 0 [] [] []

anno args [] (Vec Str)
defn args []
    (parse_args (os.args)) :args

anno flags [] Flags
defn flags []
    (parse_args (os.args)) :flags

anno kwargs [] Kwargs
defn kwargs []
    (parse_args (os.args)) :kwargs
