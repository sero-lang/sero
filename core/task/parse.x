; Schema-aware CLI argv parser and typed parameter decoders for core/task.

anno make_usage_err [Str] (Err TaskFailure)
defn make_usage_err [msg]
    Err (TaskFailure {:kind :usage :message msg})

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

anno find_kwarg_by_long [(Vec KwargSpec) Str] (Maybe KwargSpec)
defn find_kwarg_by_long [specs target]
    anno go [Int] (Maybe KwargSpec)
    defn go [i]
        match (specs.get i)
            Nil
                nil
            spec
                match (spec :long)
                    Nil
                        go (i.+ 1)
                    l
                        if (= l target)
                            spec
                            go (i.+ 1)
    go 0

anno find_kwarg_by_short [(Vec KwargSpec) Str] (Maybe KwargSpec)
defn find_kwarg_by_short [specs target]
    anno go [Int] (Maybe KwargSpec)
    defn go [i]
        match (specs.get i)
            Nil
                nil
            spec
                match (spec :short)
                    Nil
                        go (i.+ 1)
                    s
                        if (= s target)
                            spec
                            go (i.+ 1)
    go 0

anno find_flag_by_long [(Vec FlagSpec) Str] (Maybe FlagSpec)
defn find_flag_by_long [specs target]
    anno go [Int] (Maybe FlagSpec)
    defn go [i]
        match (specs.get i)
            Nil
                nil
            spec
                match (spec :long)
                    Nil
                        go (i.+ 1)
                    l
                        if (= l target)
                            spec
                            go (i.+ 1)
    go 0

anno find_flag_by_short [(Vec FlagSpec) Str] (Maybe FlagSpec)
defn find_flag_by_short [specs target]
    anno go [Int] (Maybe FlagSpec)
    defn go [i]
        match (specs.get i)
            Nil
                nil
            spec
                match (spec :short)
                    Nil
                        go (i.+ 1)
                    s
                        if (= s target)
                            spec
                            go (i.+ 1)
    go 0

anno has_variadic_arg? [(Vec ArgSpec)] Bool
defn has_variadic_arg? [specs]
    anno go [Int] Bool
    defn go [i]
        match (specs.get i)
            Nil
                false
            spec
                if (spec :variadic)
                    true
                    go (i.+ 1)
    go 0

anno parse_task_argv [Task (Vec Str)] (Result TaskFailure (Union Keyword ParsedInput))
defn parse_task_argv [task raw]
    let arg_specs (task :args)
    let kw_specs (task :kwargs)
    let fl_specs (task :flags)

    anno push_rest [Int (Vec Str)] (Vec Str)
    defn push_rest [i acc]
        match (raw.get i)
            Nil
                acc
            tok
                push_rest (i.+ 1) (acc.push tok)

    anno parse_cluster [Str Int (Vec Str)] (Result TaskFailure (Vec Str))
    defn parse_cluster [s j acc]
        match (s.slice j (j.+ 1))
            Nil
                acc
            ch
                match (find_flag_by_short fl_specs ch)
                    Nil
                        match (find_kwarg_by_short kw_specs ch)
                            Nil
                                make_usage_err (concat "unknown option: -" ch)
                            _
                                make_usage_err (concat "option -" ch " requires a value and cannot be clustered")
                    spec
                        parse_cluster s (j.+ 1) (acc.push (spec :name))

    anno finish [(Vec Str) (Vec [Str Str]) (Vec Str)] (Result TaskFailure (Union Keyword ParsedInput))
    defn finish [pos kw fl]
        if (and ((has_variadic_arg? arg_specs).not) ((pos.len).> (arg_specs.len)))
            match (pos.get (arg_specs.len))
                Nil
                    make_usage_err "too many arguments"
                extra
                    make_usage_err (concat "unexpected argument: " extra)
            ParsedInput {:args pos :kwargs kw :flags fl}

    anno step [Int (Vec Str) (Vec [Str Str]) (Vec Str)] (Result TaskFailure (Union Keyword ParsedInput))
    defn step [i pos kw fl]
        match (raw.get i)
            Nil
                finish pos kw fl
            tok
                if (= tok "--")
                    finish (push_rest (i.+ 1) pos) kw fl
                    if (or (= tok "--help") (= tok "-h"))
                        :help
                        if (tok.starts_with? "--")
                            do
                                let long_rest (tok.trim_prefix "--")
                                match (long_rest.split_once "=")
                                    Nil
                                        match (find_flag_by_long fl_specs long_rest)
                                            Nil
                                                match (find_kwarg_by_long kw_specs long_rest)
                                                    Nil
                                                        make_usage_err (concat "unknown option: --" long_rest)
                                                    spec
                                                        match (raw.get (i.+ 1))
                                                            Nil
                                                                make_usage_err (concat "option --" long_rest " requires a value")
                                                            v
                                                                step (i.+ 2) pos (kw.push [(spec :name) v]) fl
                                            spec
                                                step (i.+ 1) pos kw (fl.push (spec :name))
                                    [k v]
                                        match (find_kwarg_by_long kw_specs k)
                                            Nil
                                                match (find_flag_by_long fl_specs k)
                                                    Nil
                                                        make_usage_err (concat "unknown option: --" k)
                                                    _
                                                        make_usage_err (concat "flag --" k " does not take a value")
                                            spec
                                                step (i.+ 1) pos (kw.push [(spec :name) v]) fl
                            if (and (tok.starts_with? "-") ((= tok "-").not))
                                do
                                    let short_rest (tok.trim_prefix "-")
                                    if (starts_with_digit? short_rest)
                                        step (i.+ 1) (pos.push tok) kw fl
                                        match (short_rest.split_once "=")
                                            Nil
                                                if (= (short_rest.len) 1)
                                                    match (find_flag_by_short fl_specs short_rest)
                                                        Nil
                                                            match (find_kwarg_by_short kw_specs short_rest)
                                                                Nil
                                                                    make_usage_err (concat "unknown option: -" short_rest)
                                                                spec
                                                                    match (raw.get (i.+ 1))
                                                                        Nil
                                                                            make_usage_err (concat "option -" short_rest " requires a value")
                                                                        v
                                                                            step (i.+ 2) pos (kw.push [(spec :name) v]) fl
                                                        spec
                                                            step (i.+ 1) pos kw (fl.push (spec :name))
                                                    match (parse_cluster short_rest 0 fl)
                                                        (Err e)
                                                            Err e
                                                        new_fl
                                                            step (i.+ 1) pos kw new_fl
                                            [k v]
                                                match (find_kwarg_by_short kw_specs k)
                                                    Nil
                                                        match (find_flag_by_short fl_specs k)
                                                            Nil
                                                                make_usage_err (concat "unknown option: -" k)
                                                            _
                                                                make_usage_err (concat "flag -" k " does not take a value")
                                                    spec
                                                        step (i.+ 1) pos (kw.push [(spec :name) v]) fl
                                step (i.+ 1) (pos.push tok) kw fl

    step 0 [] [] []

; --- Typed parameter decoders ---

anno lookup_kwarg_last [(Vec [Str Str]) Str] (Maybe Str)
defn lookup_kwarg_last [items key]
    anno go [Int] (Maybe Str)
    defn go [i]
        if (i.< 0)
            nil
            match (items.get i)
                Nil
                    nil
                [k v]
                    if (= k key)
                        v
                        go (i.- 1)
    go ((items.len).- 1)

anno lookup_kwarg_all [(Vec [Str Str]) Str] (Vec Str)
defn lookup_kwarg_all [items key]
    anno go [Int (Vec Str)] (Vec Str)
    defn go [i acc]
        match (items.get i)
            Nil
                acc
            [k v]
                if (= k key)
                    go (i.+ 1) (acc.push v)
                    go (i.+ 1) acc
    go 0 []

anno slice_str_vec [(Vec Str) Int] (Vec Str)
defn slice_str_vec [xs start]
    anno go [Int (Vec Str)] (Vec Str)
    defn go [i acc]
        match (xs.get i)
            Nil
                acc
            item
                go (i.+ 1) (acc.push item)
    go start []

anno parse_int_vec [(Vec Str) Str] (Result TaskFailure (Vec Int))
defn parse_int_vec [xs label]
    anno go [Int (Vec Int)] (Result TaskFailure (Vec Int))
    defn go [i acc]
        match (xs.get i)
            Nil
                acc
            raw
                match (raw.parse_int)
                    Nil
                        make_usage_err (concat "invalid Int for " label ": \"" raw "\"")
                    n
                        go (i.+ 1) (acc.push n)
    go 0 []

anno arg_str [ParsedInput Int Str] (Result TaskFailure Str)
defn arg_str [input idx name]
    match ((input :args).get idx)
        Nil
            make_usage_err (concat "missing required argument <" name ">")
        v
            v

anno arg_str_default [ParsedInput Int Str Str] (Result TaskFailure Str)
defn arg_str_default [input idx _ def_val]
    match ((input :args).get idx)
        Nil
            def_val
        v
            v

anno arg_int [ParsedInput Int Str] (Result TaskFailure Int)
defn arg_int [input idx name]
    match ((input :args).get idx)
        Nil
            make_usage_err (concat "missing required argument <" name ">")
        raw
            match (raw.parse_int)
                Nil
                    make_usage_err (concat "invalid Int for <" name ">: \"" raw "\"")
                n
                    n

anno arg_int_default [ParsedInput Int Str Int] (Result TaskFailure Int)
defn arg_int_default [input idx name def_val]
    match ((input :args).get idx)
        Nil
            def_val
        raw
            match (raw.parse_int)
                Nil
                    make_usage_err (concat "invalid Int for <" name ">: \"" raw "\"")
                n
                    n

anno arg_maybe_str [ParsedInput Int] (Result TaskFailure (Maybe Str))
defn arg_maybe_str [input idx]
    (input :args).get idx

anno arg_maybe_int [ParsedInput Int Str] (Result TaskFailure (Maybe Int))
defn arg_maybe_int [input idx name]
    match ((input :args).get idx)
        Nil
            nil
        raw
            match (raw.parse_int)
                Nil
                    make_usage_err (concat "invalid Int for <" name ">: \"" raw "\"")
                n
                    n

anno arg_vec_str [ParsedInput Int] (Result TaskFailure (Vec Str))
defn arg_vec_str [input idx]
    slice_str_vec (input :args) idx

anno arg_vec_int [ParsedInput Int Str] (Result TaskFailure (Vec Int))
defn arg_vec_int [input idx name]
    parse_int_vec (slice_str_vec (input :args) idx) (concat "<" name ">")

anno kwarg_str [ParsedInput Str Str] (Result TaskFailure Str)
defn kwarg_str [input key label]
    match (lookup_kwarg_last (input :kwargs) key)
        Nil
            make_usage_err (concat "missing required option " label)
        v
            v

anno kwarg_str_default [ParsedInput Str Str] (Result TaskFailure Str)
defn kwarg_str_default [input key def_val]
    match (lookup_kwarg_last (input :kwargs) key)
        Nil
            def_val
        v
            v

anno kwarg_int [ParsedInput Str Str] (Result TaskFailure Int)
defn kwarg_int [input key label]
    match (lookup_kwarg_last (input :kwargs) key)
        Nil
            make_usage_err (concat "missing required option " label)
        raw
            match (raw.parse_int)
                Nil
                    make_usage_err (concat "invalid Int for " label ": \"" raw "\"")
                n
                    n

anno kwarg_int_default [ParsedInput Str Str Int] (Result TaskFailure Int)
defn kwarg_int_default [input key label def_val]
    match (lookup_kwarg_last (input :kwargs) key)
        Nil
            def_val
        raw
            match (raw.parse_int)
                Nil
                    make_usage_err (concat "invalid Int for " label ": \"" raw "\"")
                n
                    n

anno kwarg_maybe_str [ParsedInput Str] (Result TaskFailure (Maybe Str))
defn kwarg_maybe_str [input key]
    lookup_kwarg_last (input :kwargs) key

anno kwarg_maybe_int [ParsedInput Str Str] (Result TaskFailure (Maybe Int))
defn kwarg_maybe_int [input key label]
    match (lookup_kwarg_last (input :kwargs) key)
        Nil
            nil
        raw
            match (raw.parse_int)
                Nil
                    make_usage_err (concat "invalid Int for " label ": \"" raw "\"")
                n
                    n

anno kwarg_vec_str [ParsedInput Str] (Result TaskFailure (Vec Str))
defn kwarg_vec_str [input key]
    lookup_kwarg_all (input :kwargs) key

anno kwarg_vec_int [ParsedInput Str Str] (Result TaskFailure (Vec Int))
defn kwarg_vec_int [input key label]
    parse_int_vec (lookup_kwarg_all (input :kwargs) key) label

anno flag_bool [ParsedInput Str] Bool
defn flag_bool [input key]
    let items (input :flags)
    anno go [Int] Bool
    defn go [i]
        match (items.get i)
            Nil
                false
            item
                if (= item key)
                    true
                    go (i.+ 1)
    go 0

anno bind_decode [(Result TaskFailure a) (Fn [a] (Result TaskFailure Nil))] (Result TaskFailure Nil)
defn bind_decode [res cont]
    match res
        (Err e)
            Err e
        val
            cont val

anno wrap_task_result [(Result Str Nil)] (Result TaskFailure Nil)
defn wrap_task_result [res]
    match res
        (Err msg)
            Err (TaskFailure {:kind :runtime :message msg})
        Nil
            nil
