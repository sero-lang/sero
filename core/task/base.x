; Core data types for the core/task runner module.

import core [Maybe Result Err Empty and or]

alias TaskResult (Result Str Nil)

struct ArgSpec {
    :name Str
    :type_name Str
    :desc Str
    :required Bool
    :default_doc (Maybe Str)
    :variadic Bool
}

struct KwargSpec {
    :name Str
    :type_name Str
    :long (Maybe Str)
    :short (Maybe Str)
    :desc Str
    :required Bool
    :default_doc (Maybe Str)
    :repeatable Bool
}

struct FlagSpec {
    :name Str
    :long (Maybe Str)
    :short (Maybe Str)
    :desc Str
}

struct ParsedInput {
    :args (Vec Str)
    :kwargs (Vec [Str Str])
    :flags (Vec Str)
}

struct TaskFailure {
    :kind Keyword
    :message Str
}

struct Task {
    :name Str
    :doc Str
    :args (Vec ArgSpec)
    :kwargs (Vec KwargSpec)
    :flags (Vec FlagSpec)
    :invoke (Fn [ParsedInput] (Result TaskFailure Nil))
}

struct App {
    :name Str
    :desc Str
    :default (Maybe Str)
    :tasks (Vec Task)
}

struct DispatchResult {
    :code Int
    :stdout Str
    :stderr Str
}

impl Eq ArgSpec
    msg = [a b]
        let sa {
            :name (a :name)
            :type_name (a :type_name)
            :desc (a :desc)
            :required (a :required)
            :default_doc (a :default_doc)
            :variadic (a :variadic)
        }
        let sb {
            :name (b :name)
            :type_name (b :type_name)
            :desc (b :desc)
            :required (b :required)
            :default_doc (b :default_doc)
            :variadic (b :variadic)
        }
        = sa sb

impl Eq KwargSpec
    msg = [a b]
        let sa {
            :name (a :name)
            :type_name (a :type_name)
            :long (a :long)
            :short (a :short)
            :desc (a :desc)
            :required (a :required)
            :default_doc (a :default_doc)
            :repeatable (a :repeatable)
        }
        let sb {
            :name (b :name)
            :type_name (b :type_name)
            :long (b :long)
            :short (b :short)
            :desc (b :desc)
            :required (b :required)
            :default_doc (b :default_doc)
            :repeatable (b :repeatable)
        }
        = sa sb

impl Eq FlagSpec
    msg = [a b]
        let sa {:name (a :name) :long (a :long) :short (a :short) :desc (a :desc)}
        let sb {:name (b :name) :long (b :long) :short (b :short) :desc (b :desc)}
        = sa sb

impl Eq ParsedInput
    msg = [a b]
        let sa {:args (a :args) :kwargs (a :kwargs) :flags (a :flags)}
        let sb {:args (b :args) :kwargs (b :kwargs) :flags (b :flags)}
        = sa sb

impl Eq TaskFailure
    msg = [a b]
        let sa {:kind (a :kind) :message (a :message)}
        let sb {:kind (b :kind) :message (b :message)}
        = sa sb

impl Eq DispatchResult
    msg = [a b]
        let sa {:code (a :code) :stdout (a :stdout) :stderr (a :stderr)}
        let sb {:code (b :code) :stdout (b :stdout) :stderr (b :stderr)}
        = sa sb

; Hygienic constructors used by `deftask` / `app` / `run_cli` macros.

anno make_arg_spec [Str Str Str Bool (Maybe Str) Bool] ArgSpec
defn make_arg_spec [name type_name desc required default_doc variadic]
    ArgSpec {
        :name name
        :type_name type_name
        :desc desc
        :required required
        :default_doc default_doc
        :variadic variadic
    }

anno make_kwarg_spec [Str Str (Maybe Str) (Maybe Str) Str Bool (Maybe Str) Bool] KwargSpec
defn make_kwarg_spec [name type_name long_name short_name desc required default_doc repeatable]
    KwargSpec {
        :name name
        :type_name type_name
        :long long_name
        :short short_name
        :desc desc
        :required required
        :default_doc default_doc
        :repeatable repeatable
    }

anno make_flag_spec [Str (Maybe Str) (Maybe Str) Str] FlagSpec
defn make_flag_spec [name long_name short_name desc]
    FlagSpec {
        :name name
        :long long_name
        :short short_name
        :desc desc
    }

anno make_task [Str Str (Vec ArgSpec) (Vec KwargSpec) (Vec FlagSpec) (Fn [ParsedInput] (Result TaskFailure Nil))] Task
defn make_task [name doc arg_specs kw_specs fl_specs invoke]
    Task {
        :name name
        :doc doc
        :args arg_specs
        :kwargs kw_specs
        :flags fl_specs
        :invoke invoke
    }

anno make_app [Str Str (Maybe Str) (Vec Task)] App
defn make_app [name desc def_task ts]
    App {
        :name name
        :desc desc
        :default def_task
        :tasks ts
    }
