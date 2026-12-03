; Automatic documentation formatters for core/task (--help, --list, help <task>).

anno repeat_spaces [Int] Str
defn repeat_spaces [n]
    anno go [Int Str] Str
    defn go [rem acc]
        if (rem.<= 0)
            acc
            go (rem.- 1) (concat acc " ")
    go n ""

anno pad_right [Str Int] Str
defn pad_right [s width]
    let diff (width.- (s.len))
    if (diff.<= 0)
        s
        concat s (repeat_spaces diff)

anno app_display_name [App] Str
defn app_display_name [app]
    let name (app :name)
    if (name.empty?)
        "tasks"
        name

anno format_flag_names [(Maybe Str) (Maybe Str)] Str
defn format_flag_names [short_name long_name]
    match short_name
        Nil
            match long_name
                Nil
                    ""
                l
                    concat "--" l
        s
            match long_name
                Nil
                    concat "-" s
                l
                    concat "-" s ", --" l

anno max_task_name_width [(Vec Task)] Int
defn max_task_name_width [ts]
    anno go [Int Int] Int
    defn go [i best]
        match (ts.get i)
            Nil
                best
            t
                let w ((t :name).len)
                if (w.> best)
                    go (i.+ 1) w
                    go (i.+ 1) best
    go 0 0

anno format_list [App] Str
defn format_list [app]
    let ts (app :tasks)
    let def_name (app :default)
    let width ((max_task_name_width ts).+ 4)
    anno go [Int Str] Str
    defn go [i acc]
        match (ts.get i)
            Nil
                acc
            t
                let is_def
                    match def_name
                        Nil
                            false
                        d
                            = d (t :name)
                let doc_str (t :doc)
                let suffix
                    if is_def
                        if (doc_str.empty?)
                            "(default)"
                            concat doc_str " (default)"
                        doc_str
                let line
                    if (suffix.empty?)
                        concat "  " (t :name) "\n"
                        concat "  " (pad_right (t :name) width) suffix "\n"
                go (i.+ 1) (concat acc line)
    go 0 ""

anno format_help [App] Str
defn format_help [app]
    let desc (app :desc)
    let header
        if (desc.empty?)
            ""
            concat desc "\n\n"
    let usage (concat "Usage:\n  " (app_display_name app) " <task> [args...] [options...]\n\n")
    let tasks_body (format_list app)
    let tasks_sec
        if (tasks_body.empty?)
            "Tasks:\n  (none)\n\n"
            concat "Tasks:\n" tasks_body "\n"
    let globals "Global options:\n  -h, --help    Show help\n  -l, --list    List available tasks\n"
    concat header usage tasks_sec globals

anno format_arg_usage [(Vec ArgSpec)] Str
defn format_arg_usage [arg_specs]
    anno go [Int Str] Str
    defn go [i acc]
        match (arg_specs.get i)
            Nil
                acc
            a
                let piece
                    if (a :variadic)
                        concat " [" (a :name) "...: " (a :type_name) "]"
                        if (a :required)
                            concat " <" (a :name) ": " (a :type_name) ">"
                            concat " [" (a :name) ": " (a :type_name) "]"
                go (i.+ 1) (concat acc piece)
    go 0 ""

anno format_desc_suffix [Str Bool (Maybe Str)] Str
defn format_desc_suffix [desc required default_doc]
    let tag
        match default_doc
            Nil
                if required
                    "(required)"
                    ""
            d
                concat "(default: " d ")"
    if (desc.empty?)
        tag
        if (tag.empty?)
            desc
            concat desc " " tag

anno max_row_widths [(Vec [Str Str Str])] [Int Int]
defn max_row_widths [rows]
    anno go [Int Int Int] [Int Int]
    defn go [i w1 w2]
        match (rows.get i)
            Nil
                [w1 w2]
            [c1 c2 _]
                let n1 (if ((c1.len).> w1) (c1.len) w1)
                let n2 (if ((c2.len).> w2) (c2.len) w2)
                go (i.+ 1) n1 n2
    go 0 0 0

anno render_rows [(Vec [Str Str Str])] Str
defn render_rows [rows]
    match (max_row_widths rows)
        [w1 w2]
            let col1 (w1.+ 3)
            let col2 (w2.+ 3)
            anno go [Int Str] Str
            defn go [i acc]
                match (rows.get i)
                    Nil
                        acc
                    [c1 c2 c3]
                        let line
                            if (c3.empty?)
                                concat "  " (pad_right c1 col1) c2 "\n"
                                concat "  " (pad_right c1 col1) (pad_right c2 col2) c3 "\n"
                        go (i.+ 1) (concat acc line)
            go 0 ""

anno collect_arg_rows [(Vec ArgSpec)] (Vec [Str Str Str])
defn collect_arg_rows [arg_specs]
    anno go [Int (Vec [Str Str Str])] (Vec [Str Str Str])
    defn go [i acc]
        match (arg_specs.get i)
            Nil
                acc
            a
                let info (format_desc_suffix (a :desc) (a :required) (a :default_doc))
                go (i.+ 1) (acc.push [(a :name) (a :type_name) info])
    go 0 []

anno collect_option_rows [(Vec KwargSpec) (Vec FlagSpec)] (Vec [Str Str Str])
defn collect_option_rows [kw_specs fl_specs]
    anno go_kw [Int (Vec [Str Str Str])] (Vec [Str Str Str])
    defn go_kw [i acc]
        match (kw_specs.get i)
            Nil
                acc
            k
                let label (format_flag_names (k :short) (k :long))
                let info (format_desc_suffix (k :desc) (k :required) (k :default_doc))
                go_kw (i.+ 1) (acc.push [label (k :type_name) info])

    anno go_fl [Int (Vec [Str Str Str])] (Vec [Str Str Str])
    defn go_fl [i acc]
        match (fl_specs.get i)
            Nil
                acc
            f
                let label (format_flag_names (f :short) (f :long))
                let info (format_desc_suffix (f :desc) false "false")
                go_fl (i.+ 1) (acc.push [label "Bool" info])

    let with_kw (go_kw 0 [])
    go_fl 0 with_kw

anno format_task_help [App Task] Str
defn format_task_help [app task]
    let doc_str (task :doc)
    let title
        if (doc_str.empty?)
            concat (task :name) "\n\n"
            concat (task :name) " — " doc_str "\n\n"
    let has_opts
        or (((task :kwargs).len).> 0) (((task :flags).len).> 0)
    let opt_suffix
        if has_opts
            " [options...]"
            ""
    let usage
        concat "Usage:\n  " (app_display_name app) " " (task :name) (format_arg_usage (task :args)) opt_suffix "\n"
    let arg_rows (collect_arg_rows (task :args))
    let args_sec
        if ((arg_rows.len).> 0)
            concat "\nArgs:\n" (render_rows arg_rows)
            ""
    let opt_rows (collect_option_rows (task :kwargs) (task :flags))
    let opts_sec
        if ((opt_rows.len).> 0)
            concat "\nOptions:\n" (render_rows opt_rows)
            ""
    concat title usage args_sec opts_sec
