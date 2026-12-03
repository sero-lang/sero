; Pure CLI dispatch and process runner for core/task.

import core/os os

anno find_task [(Vec Task) Str] (Maybe Task)
defn find_task [ts name]
    anno go [Int] (Maybe Task)
    defn go [i]
        match (ts.get i)
            Nil
                nil
            t
                if (= (t :name) name)
                    t
                    go (i.+ 1)
    go 0

anno dispatch_task [App Task (Vec Str)] DispatchResult
defn dispatch_task [app task task_argv]
    match (parse_task_argv task task_argv)
        (Err f)
            DispatchResult {
                :code 2
                :stdout ""
                :stderr (concat "error: " (f :message) "\n\n" (format_task_help app task))
            }
        (Keyword _)
            DispatchResult {
                :code 0
                :stdout (format_task_help app task)
                :stderr ""
            }
        parsed
            match ((task :invoke) parsed)
                (Err f)
                    if (= (f :kind) :usage)
                        DispatchResult {
                            :code 2
                            :stdout ""
                            :stderr (concat "error: " (f :message) "\n\n" (format_task_help app task))
                        }
                        DispatchResult {
                            :code 1
                            :stdout ""
                            :stderr (concat "error: " (f :message) "\n")
                        }
                Nil
                    DispatchResult {:code 0 :stdout "" :stderr ""}

anno dispatch [App (Vec Str)] DispatchResult
defn dispatch [app raw]
    match (raw.get 0)
        Nil
            match (app :default)
                Nil
                    DispatchResult {:code 0 :stdout (format_help app) :stderr ""}
                def_name
                    match (find_task (app :tasks) def_name)
                        Nil
                            DispatchResult {
                                :code 2
                                :stdout ""
                                :stderr (concat "unknown default task: " def_name "\nRun with --list to see available tasks.\n")
                            }
                        t
                            dispatch_task app t []
        first
            if (or (= first "-h") (= first "--help"))
                DispatchResult {:code 0 :stdout (format_help app) :stderr ""}
                if (or (= first "-l") (= first "--list"))
                    DispatchResult {:code 0 :stdout (format_list app) :stderr ""}
                    if (= first "help")
                        match (raw.get 1)
                            Nil
                                DispatchResult {:code 0 :stdout (format_help app) :stderr ""}
                            target
                                match (find_task (app :tasks) target)
                                    Nil
                                        DispatchResult {
                                            :code 2
                                            :stdout ""
                                            :stderr (concat "unknown task: " target "\nRun with --list to see available tasks.\n")
                                        }
                                    t
                                        DispatchResult {:code 0 :stdout (format_task_help app t) :stderr ""}
                        match (find_task (app :tasks) first)
                            Nil
                                if (first.starts_with? "-")
                                    DispatchResult {
                                        :code 2
                                        :stdout ""
                                        :stderr (concat "unknown global option: " first "\n\n" (format_help app))
                                    }
                                    DispatchResult {
                                        :code 2
                                        :stdout ""
                                        :stderr (concat "unknown task: " first "\nRun with --list to see available tasks.\n")
                                    }
                            t
                                dispatch_task app t (slice_str_vec raw 1)

anno run_app [App] Nil
defn run_app [app]
    let res (dispatch app (os.args))
    if (((res :stdout).empty?).not)
        print (res :stdout)
        nil
    if (((res :stderr).empty?).not)
        os.eprint (res :stderr)
        nil
    if ((= (res :code) 0).not)
        os.exit (res :code)
        nil
