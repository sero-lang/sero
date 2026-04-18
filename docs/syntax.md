# Language Syntax Documentation

This language is a statically typed Lisp without parentheses. It uses indentation to replace parentheses, where each increase in the indent level forms a nested list in the Abstract Syntax Tree (AST). Nested parentheses `()` are still allowed within an expression. 

The language embraces simplicity with Elm-inspired type design and a lack of Object-Oriented Programming (OOP) paradigms.

---

## 1. Syntax Fundamentals

### Top-Level Expressions
Any expression starting at column 1 (no leading whitespace) is treated as a new top-level list.

### Indentation and Nested Lists
An indented block (using exactly **one tab (`\t`)** per level) creates a nested list inside the parent list.
```lisp
anno add [Int Int] Int
defn add [x y]
	+ x y
```
*Parses equivalently to: `(type greet (Fn [Str] Str))`*

### Classic Lists
You can use standard Lisp parentheses `(...)` for inline nested lists.
```lisp
+ 1 1 (+ 1 1)
```

### Line Continuation
If a line starts with a comma `,` or a space, it continues the current expression without starting a new list. This is useful for formatting long lists, vectors, or maps across multiple lines.
```lisp
[ 1 2
, 3 4
]
```
*(Note: A `\` operator is also planned for explicit line breaks but is currently a work-in-progress).*

---

## 2. Literals & Collections

- **Integers**: `1`, `42`
- **Strings**: `"hello world"`
- **Booleans**: `true`, `false`
- **Nil**: `nil` (Equivalent to an empty list `()`)
- **Keywords**: `:name`, `:id` (Used frequently as map keys)
- **Vectors**: `[1 2 3]`
- **Maps**: `{:name "suren" :id 1}` *(Planned/WIP)*
- **Symbols**: `add`, `concat`, `my_var` (Uses `snake_case` by convention)

---

## 3. Special Forms & Macros

- **Quotes**: `'x`, `'1`, `'(1 2 3)` or `quote x`
- **Quasiquote & Unquote**: `` `a `` and `~x`
- **Spread / Splice**: `..body` or `~..(list 1 2)`
- **Conditionals**: `if condition true_branch false_branch`
- **Variable Binding**: 
  ```lisp
  let greeting
  	if (= name "suren") "Yo" "Hello"
  ```
- **Macros**: Evaluated during compile-time or REPL execution.
  ```lisp
  defmacro cond [..body]
  	let first (car body)
  	...
  ```

---

## 4. Type System

The language uses a static type system evaluated at compile-time. Elm-like Type Unions are preferred over OCaml-like enums to keep the AST and macro system simple.

### Type Alias
```lisp
type MyInt Int
```


### Function Types** (`Fn`) & Annotations (`anno`)
Type signatures for functions are explicitly defined using the `anno` special form. The `type` keyword is reserved for creating type aliases or unions.

For practical use cases, there is no need to support type annotations for the `let` form. Anonymous functions are typically returned from functions or passed as arguments, where they conform to the `anno` signature of the parent function.

```lisp
; Direct function annotation
anno add [Int Int] Int
defn add [x y]
	+ x y

; Using a type alias for an anonymous function returning from a function
type Add (Fn [Int Int] Int)

anno do-sth [] Add
defn do-sth [] 
	fn [x y] (+ x y)

; Passing an anonymous function as an argument
anno map [Add (List Int)] (List Int)
map (fn [x y] (+ x y)) [1 2]
```

### Type Unions
`Union` type form returns a union of other types.

```lisp
Union Int Str
```

Union type can be named.
```lisp
type Expr
	Union Int \
          Str \
          (List Expr)
```

### Type function
```lisp
typefn Option [t]
	Union Nil t
```

#### Built in typefn
```lisp
List t
Vec t
Map key value
```

#### Maybe
```lisp
typefn Maybe [t]
	Union Nil t
anno calc [] (Maybe Int)
```

#### Result
```lisp
typefn Result [e t]
	Union e t
anno do-sth [] (Result Bool Str)
```

---

## 5. Modules

The module system is directory-based, resolving from the project root.

```lisp
import core/int [add sub]
import core/int my_alias
```

## 6. Map
```lisp
let dict (Map Keyword Str)
dict :name "suren" ; set
dict :anme ; get
```

## 7. Struct
```lisp
{:name Str :age Int}
type User {
	:name Str
	:age Int
}

type get-name (Fn [User] Str)
defn get-name [user]
	user :name ; get

let user (User {:name "suren" :age 36})
user :name "sureno" ; set
get-name user
```

## 8. Match
```lisp
type Exp
	Union Nil \
		Int \
		Str \
		Bool \
		Keyword \
		Symbol \
		Struct \
		(List Exp) \
		(Map Str Exp) \
		(Vec Exp)


anno inspect [Exp] Nil
defn inspect [exp]
	match exp 
		Nil
			println "it is a nil"
		(Int num)
			println "it is an int: " num
		(List x)
			inspect x
		(Map key val)
			println "key is" key
			inspect val
```

```lisp
type BadRequestErr Str
type NotFoundErr Str
type HTTPError
	Union BadRequestErr NotFoundErr
type User {
	:id Int
	:username Str
}
anno request [Str] (Result HTTPError User)

match (request "https://example.com")
	(HTTPError err)
		match err
			(BadRequest error) (println error)
			(NotFound error) (println error)
	(User user)
		println user
```

Literal match
```lisp
match x
	1 (println "it is 1")
	[x y] (println "vec tuple " x y)
	(x y) (println "list tuple" x y)
```

## Exec
type ExecConfig {
	:dir Str
	:env (Vec Str)
}
type StdErr Str
type ExitCode Int
type ExecErr [ExitCode StdErr]
type StdOut Str
anno exec [Str (Maybe ExecConfig)] (Result ExecErr StdOut)

```lisp
exec (str "deploy --stage " stage) {:dir "/projects/aproject" :env ["username" ausername, "password" apassword]}
```

## sh macro
```lisp
$ /projects/aproject username=:username password=:password deploy --stage :stage
; expands to
exec (str "deploy --stage " stage) {:dir "/projects/aproject" :env ["username" username, "password" password]}
```