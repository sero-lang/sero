; CLI argument parsing built on top of core/os.args.
; Splits raw argv tokens into positional args, bare flags (Flags), and
; key-value options (Kwargs) using standard Unix/GNU flag conventions.

import core [Empty and derive]
import core/os os

;; Collection of parsed bare boolean CLI flags (e.g. `-v`, `--verbose`).
derive [Eq ToStr]
    type Flags (Vec Str)

impl Empty Flags
    defn empty? [(Flags items)]
        = (items.count) 0

impl Flags
    ;; Reports whether flag name was passed at least once.
    anno has? [Flags Str] Bool
    defn has? [(Flags items) name]
        anno go [Int] Bool
        defn go [i]
            match (items.nth i)
                None
                    false
                (Some item)
                    if (= item name)
                        true
                        go (i.+ 1)
        go 0

    ;; Returns the number of times flag name appeared (useful for repeated flags like `-vvv`).
    anno count [Flags Str] Int
    defn count [(Flags items) name]
        anno go [Int Int] Int
        defn go [i acc]
            match (items.nth i)
                None
                    acc
                (Some item)
                    if (= item name)
                        go (i.+ 1) (acc.+ 1)
                        go (i.+ 1) acc
        go 0 0

    ;; Returns all parsed flag names in the order they appeared.
    anno all [Flags] (Vec Str)
    defn all [(Flags items)]
        items

;; Collection of parsed key-value CLI options (e.g. `--port 8080`, `--out=file.txt`).
derive [Eq ToStr]
    type Kwargs (Vec [Str Str])

impl Empty Kwargs
    defn empty? [(Kwargs items)]
        = (items.count) 0

impl Kwargs
    ;; Returns the last value passed for option name, or None if not present.
    anno get [Kwargs Str] (Option Str)
    defn get [(Kwargs items) name]
        anno go [Int] (Option Str)
        defn go [i]
            if (i.< 0)
                None
                match (items.nth i)
                    None
                        None
                    (Some [k v])
                        if (= k name)
                            Some v
                            go (i.- 1)
        go ((items.count).- 1)

    ;; Returns all values passed for option name in order of appearance.
    anno get_all [Kwargs Str] (Vec Str)
    defn get_all [(Kwargs items) name]
        anno go [Int (Vec Str)] (Vec Str)
        defn go [i acc]
            match (items.nth i)
                None
                    acc
                (Some [k v])
                    if (= k name)
                        go (i.+ 1) (acc.conj v)
                        go (i.+ 1) acc
        go 0 []

    ;; Returns the distinct option names in order of first appearance.
    anno keys [Kwargs] (Vec Str)
    defn keys [(Kwargs items)]
        anno seen? [(Vec Str) Str Int] Bool
        defn seen? [xs target i]
            match (xs.nth i)
                None
                    false
                (Some item)
                    if (= item target)
                        true
                        seen? xs target (i.+ 1)
        anno go [Int (Vec Str)] (Vec Str)
        defn go [i acc]
            match (items.nth i)
                None
                    acc
                (Some [k _])
                    if (seen? acc k 0)
                        go (i.+ 1) acc
                        go (i.+ 1) (acc.conj k)
        go 0 []

    ;; Returns all [key value] option pairs in order of appearance.
    anno entries [Kwargs] (Vec [Str Str])
    defn entries [(Kwargs items)]
        items

;; Result of parsing raw argv tokens into positional arguments, flags, and key-value options.
derive [Eq ToStr]
    struct ParsedArgs {
        ;; Positional arguments (including all tokens after `--`).
        :args (Vec Str)
        ;; Bare boolean flags.
        :flags Flags
        ;; Key-value options.
        :kwargs Kwargs
    }

;; Parses a vector of raw argv tokens into positional args, bare flags, and key-value options.
anno parse_args [(Vec Str)] ParsedArgs
defn parse_args [raw]
    anno starts_with_digit? [Str] Bool
    defn starts_with_digit? [s]
        match (s.subs 0 1)
            None
                false
            (Some ch)
                (ch.parse_int).some?

    anno is_flag_token? [Str] Bool
    defn is_flag_token? [tok]
        if (= tok "--")
            true
            if (tok.starts_with? "--")
                ((tok.trim_prefix "--").starts_with? "=").not
                if (and (tok.starts_with? "-") ((= tok "-").not))
                    local [short_rest (tok.trim_prefix "-")]
                        and ((short_rest.starts_with? "=").not) ((starts_with_digit? short_rest).not)
                    false

    anno push_rest [Int (Vec Str)] (Vec Str)
    defn push_rest [i acc]
        match (raw.nth i)
            None
                acc
            (Some tok)
                push_rest (i.+ 1) (acc.conj tok)

    anno push_cluster [Str Int (Vec Str)] (Vec Str)
    defn push_cluster [s j acc]
        match (s.subs j (j.+ 1))
            None
                acc
            (Some ch)
                push_cluster s (j.+ 1) (acc.conj ch)

    anno step [Int (Vec Str) (Vec Str) (Vec [Str Str])] ParsedArgs
    defn step [i pos fl kw]
        match (raw.nth i)
            None
                ParsedArgs {
                    :args pos
                    :flags (Flags fl)
                    :kwargs (Kwargs kw)
                }
            (Some tok)
                if (= tok "--")
                    ParsedArgs {
                        :args (push_rest (i.+ 1) pos)
                        :flags (Flags fl)
                        :kwargs (Kwargs kw)
                    }
                    if (tok.starts_with? "--")
                        local [long_rest (tok.trim_prefix "--")]
                            match (long_rest.split_once "=")
                                None
                                    match (raw.nth (i.+ 1))
                                        None
                                            step (i.+ 1) pos (fl.conj long_rest) kw
                                        (Some next)
                                            if (is_flag_token? next)
                                                step (i.+ 1) pos (fl.conj long_rest) kw
                                                step (i.+ 2) pos fl (kw.conj [long_rest next])
                                (Some [k v])
                                    if (k.empty?)
                                        step (i.+ 1) (pos.conj tok) fl kw
                                        step (i.+ 1) pos fl (kw.conj [k v])
                        if (and (tok.starts_with? "-") ((= tok "-").not))
                            local [short_rest (tok.trim_prefix "-")]
                                if (starts_with_digit? short_rest)
                                    step (i.+ 1) (pos.conj tok) fl kw
                                    match (short_rest.split_once "=")
                                        None
                                            if (= (short_rest.count) 1)
                                                match (raw.nth (i.+ 1))
                                                    None
                                                        step (i.+ 1) pos (fl.conj short_rest) kw
                                                    (Some next)
                                                        if (is_flag_token? next)
                                                            step (i.+ 1) pos (fl.conj short_rest) kw
                                                            step (i.+ 2) pos fl (kw.conj [short_rest next])
                                                step (i.+ 1) pos (push_cluster short_rest 0 fl) kw
                                        (Some [k v])
                                            if (k.empty?)
                                                step (i.+ 1) (pos.conj tok) fl kw
                                                step (i.+ 1) pos fl (kw.conj [k v])
                            step (i.+ 1) (pos.conj tok) fl kw

    step 0 [] [] []

;; Returns the parsed positional arguments from process argv (`core/os/args`).
anno args [] (Vec Str)
defn args []
    (parse_args (os/args)) :args

;; Returns the parsed bare boolean flags from process argv (`core/os/args`).
anno flags [] Flags
defn flags []
    (parse_args (os/args)) :flags

;; Returns the parsed key-value options from process argv (`core/os/args`).
anno kwargs [] Kwargs
defn kwargs []
    (parse_args (os/args)) :kwargs
