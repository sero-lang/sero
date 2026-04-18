# Introduction
It essentially is a Lisp without (). () is replaced by indent(tab).
Nested () are allowed withint a expression. It is statically typed, with typeinfer available.
No OOP support. Simple types. Supports macro.

For a detailed look at the language syntax, check out the [Syntax Documentation](docs/syntax.md).


todo
- no more support for multi arity functions, instead support multi function like Clojureno more support for multi arity functions, instead support multi function like Clojure
  - reason? easy to design the environment store and type design
- do we combine node and asserter interface into one?
- if we do so, we will need to merge Number and IntType
- if we do so, how do we handle the custom types?
- Do we assign them to variables? what about (do-something1 (do-something2))
decisions
- take baby steps first, lisp and smalltalk had several versions before got to the final one
- enum [:int Int] [:str Str], does not work. How will the compiler differentiate between a normal
  vector [:int 1] and enum initialisation [:int 1]?
- no more ocamel like enums. To support it we will need to change the ast and objects to enum too. It makes working with macros difficult.
  - how do we return early when types don't match?
  - do macro return list wrapped in enum too? How would that work with car and cdr?
- type union, incurs tiny memory to store type info during runtime
  typefn Result [t, e]
    Union t e
  typefn Option [t]
    Union Nil t
  type Expr
    Union Int
	, Str
	, (List Expr)
	, (Vector Expr)
- , continues the current line
  [ 1 2
  , 3 4
  ]
  {:name Str
  ,:location {:postcode Int
	     ,:suburb Str
	     }
  }
- no struct, use map instead
  type MyMap {:name Str :id Int}
  let user (MyMap {:name "suren" :id 1})
  print (:name user) ; "suren"
  :name user "ren"
  print (:name user) ; "ren"
- function types, a convention where consecutive type and function definitions are related
  type Add
    fn [Int Int] Int
  defn add [x y]
    + x y
  (Add add) ; implicit type annotation

todo
- nil, empty list, falsy values
  - nil == ()
    (car nil) -> nil
    (cdr nil) -> ()
- equility
  - at the end of the day every data is derieved from basic data so equility should be easy to impliment for them
    - int, float, string, char, list, vector, hashmap, set, struct
    - once we implement equility for above data structures, we can check equility for any kind of data derieved from them, we don't need to worry about new data types
    - i know i am eager to explore message based approach, but we can explore it later, why not first explore the simple one first?
    - first try macro in list(simple data structure) then explore it in message based design
  - is? -> same reference
  - = -> same data
- print
- format
- printf
- println
- support empty args in function, callback
- macro
  - defmacro
    - runs during eval for repl
	- it is 2 step process
	1. when eval comes across defmacro, it stores its body to the macro symbol
	2. when eval comes across the macro symbol call, it evaluates the content in it (macrosexpand) and replaces macro call with what it returns
	3. eval runs what macro expand returned
    - runs during compile for compiler
      - defmacro quotes its arguments
      - runs its body during compile so the arguments are in object form, we can use repl eval for this
      - returns the quasiquote and body, evaluates unquote body during compile time, converts its return from object to ast

language design
- no oop
- increase in indent level = a list
- we need eval to be able to support macro
- ast is list
- eval works with ast not object for simplicity
- eval takes care of form, apply takes care of function
- static
- module
  - directory based module
  - module resolution starts with project root e.g. core/int
  - import module/path [add sub]
  - import module/path alias
- naming convention
  - snake_case both variables and types e.g. snake_case reads better than cababe-case
- \ to break a line into new line
  e.g.
    let x 1
      \ [a b] (do-something)
      \ z 3
      do-something-else x a b z
    Union UserType
      \ [Visitor Str]
      \ [Guest Str]
- follow Elm lang for type design

;; shell executation

OS/exec "echo " "hello there" val

; https://stackoverflow.com/questions/6182369/exec-a-shell-command-in-go

;; read https://jrsinclair.com/articles/2019/algebraic-structures-what-i-wish-someone-had-explained-about-functional-programming/