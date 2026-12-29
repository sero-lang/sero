package ast

// BuiltinTypeDocs provides concise documentation for built-in primitive,
// container, and prelude types (used by LSP hover/completion and doc tooling).
var BuiltinTypeDocs = map[string]string{
	"Int":        "64-bit signed integer.",
	"Float":      "64-bit IEEE 754 floating-point number.",
	"Str":        "Immutable UTF-8 string.",
	"Bytes":      "Immutable byte sequence.",
	"Bool":       "Strict boolean (`true` or `false`).",
	"Nil":        "Unit type and value representing the result of side-effecting expressions.",
	"Symbol":     "Quoted identifier AST atom.",
	"Keyword":    "Struct field key literal (e.g. `:name`).",
	"Expr":       "Closed AST expression union (`Nil | Int | Float | Str | Bool | Symbol | Keyword | List | Vec | Struct`).",
	"List":       "Immutable singly-linked list (`(List a)`).",
	"Vec":        "Immutable O(1)-indexed vector (`(Vec a)`).",
	"Map":        "Immutable hash-bucketed map (`(Map k v)` where `Hash k`).",
	"Struct":     "Unnamed Expr-valued struct map (`{:key val ...}`).",
	"Option":     "Optional value enum: `None` or `(Some a)`.",
	"None":       "Empty `Option` variant representing absence of a value.",
	"Some":       "Present `Option` variant wrapping a value of type `a`.",
	"Result":     "Outcome enum: `(Ok t)` for success or `(Error e)` for failure.",
	"Ok":         "Success `Result` variant wrapping a value of type `t`.",
	"Error":      "Failure `Result` variant wrapping an error of type `e`.",
	"Ordering":   "Three-way comparison result enum: `Less`, `Equal`, or `Greater`.",
	"Less":       "`Ordering` variant indicating the left value is less than the right.",
	"Equal":      "`Ordering` variant indicating two values are equal.",
	"Greater":    "`Ordering` variant indicating the left value is greater than the right.",
	"Utf8Error":  "Error returned by `Bytes.to_utf8` when input contains invalid UTF-8 bytes.",
	"MacroError": "Compile-time diagnostic (`struct MacroError {:msg Str :at Expr}`) returned inside `(Error [(MacroError ...) ...])` from a `defmacro`.",
	"Scope":      "Structured concurrency task scope (`(Scope e)`).",
	"Task":       "Handle to a concurrently spawned task (`(Task a)`).",
	"Chan":       "Typed concurrent channel (`(Chan a)`).",
	"Atom":       "Lock-free atomic mutable reference (`(Atom a)`).",
	"SelectCase": "Branch descriptor for `core/conc` `select` (`(SelectCase a)`).",
}

// BuiltinProtocolDocs provides documentation for built-in protocols and their methods.
var BuiltinProtocolDocs = map[string]string{
	"Eq":           "Structural equality protocol.",
	"Eq.=":         "Returns `true` if two values are structurally equal.",
	"Ord":          "Total ordering protocol (super-protocol `Eq`).",
	"Ord.cmp":      "Compares two values, returning `Less`, `Equal`, or `Greater`.",
	"Ord.<":        "Returns `true` if `a` is strictly less than `b`.",
	"Ord.<=":       "Returns `true` if `a` is less than or equal to `b`.",
	"Ord.>":        "Returns `true` if `a` is strictly greater than `b`.",
	"Ord.>=":       "Returns `true` if `a` is greater than or equal to `b`.",
	"Ord.min":      "Returns the smaller of two values.",
	"Ord.max":      "Returns the larger of two values.",
	"Hash":         "Hashable key protocol (super-protocol `Eq`, used by `Map`).",
	"Hash.hash":    "Computes a per-process seeded 64-bit hash for a value.",
	"ToStr":        "Human-readable string conversion protocol.",
	"ToStr.to_str": "Formats a value as a `Str`.",
}

// BuiltinMethodDocs maps `"TypeTag.method"` to concise documentation strings.
var BuiltinMethodDocs = map[string]string{
	// Int
	"Int.+":        "Returns the sum of two integers.",
	"Int.-":        "Returns the difference of two integers.",
	"Int.*":        "Returns the product of two integers.",
	"Int.quot":     "Returns `(Some (a / b))` truncated toward zero, or `None` if `b = 0`.",
	"Int.rem":      "Returns `(Some (a % b))` remainder with the sign of the dividend, or `None` if `b = 0`.",
	"Int.mod":      "Returns `(Some (a mod b))` Euclidean modulo, or `None` if `b = 0`.",
	"Int.<":        "Returns `true` if the left integer is less than the right.",
	"Int.<=":       "Returns `true` if the left integer is less than or equal to the right.",
	"Int.>":        "Returns `true` if the left integer is greater than the right.",
	"Int.>=":       "Returns `true` if the left integer is greater than or equal to the right.",
	"Int.abs":      "Returns the absolute value of the integer.",
	"Int.neg":      "Returns the negated integer (`-n`).",
	"Int.to_float": "Converts the integer to a `Float`.",

	// Float
	"Float.+":      "Returns the floating-point sum.",
	"Float.-":      "Returns the floating-point difference.",
	"Float.*":      "Returns the floating-point product.",
	"Float./":      "Returns the IEEE 754 floating-point quotient.",
	"Float.abs":    "Returns the absolute value of the float.",
	"Float.neg":    "Returns the negated float.",
	"Float.floor":  "Returns the largest integer value less than or equal to the float as a `Float`.",
	"Float.ceil":   "Returns the smallest integer value greater than or equal to the float as a `Float`.",
	"Float.round":  "Rounds the float to the nearest integer value as a `Float`.",
	"Float.nan?":   "Returns `true` if the float is IEEE 754 NaN.",
	"Float.inf?":   "Returns `true` if the float is positive or negative infinity.",
	"Float.to_int": "Truncates the float toward zero into an `Int`.",

	// Bool
	"Bool.not": "Returns the logical negation of the boolean.",

	// Symbol & Keyword
	"Symbol.name":  "Returns the symbol's identifier text as a `Str`.",
	"Keyword.name": "Returns the keyword's name (without the leading `:`) as a `Str`.",

	// Str
	"Str.count":          "Returns the number of Unicode code points (runes) in the string.",
	"Str.starts_with?":   "Returns `true` if the string starts with the given prefix.",
	"Str.ends_with?":     "Returns `true` if the string ends with the given suffix.",
	"Str.includes?":      "Returns `true` if the string contains the given substring.",
	"Str.trim":           "Returns a copy of the string with leading and trailing whitespace removed.",
	"Str.trim_prefix":    "Removes the leading prefix if present.",
	"Str.trim_suffix":    "Removes the trailing suffix if present.",
	"Str.replace":        "Replaces all occurrences of `old` with `new`.",
	"Str.split":          "Splits the string by separator into a `(Vec Str)`.",
	"Str.split_once":     "Splits on the first occurrence of separator, returning `(Some [before after])` or `None`.",
	"Str.split_lines":    "Splits the string into lines (`(Vec Str)`).",
	"Str.subs":           "Returns `(Some substring)` for rune indices `[start, end)`, or `None` if out of bounds.",
	"Str.upper_case":     "Returns the string converted to uppercase.",
	"Str.lower_case":     "Returns the string converted to lowercase.",
	"Str.parse_int":      "Parses a base-10 integer string, returning `(Some Int)` or `None`.",
	"Str.parse_float":    "Parses a floating-point string, returning `(Some Float)` or `None`.",
	"Str.concat":         "Concatenates two strings.",
	"Str.blank?":         "Returns `true` if the string is empty or contains only whitespace.",
	"Str.index_of":       "Returns `(Some rune_index)` of the first occurrence of substring, or `None`.",
	"Str.join":           "Joins a `(Vec Str)` using the receiver string as the separator.",
	"Str.reverse":        "Returns the string with Unicode code points reversed.",
	"Str.to_bytes":       "Encodes the string as UTF-8 `Bytes`.",
	"Str.from_codepoint": "Constructs a single-character `Str` from a Unicode code point `Int`.",

	// Bytes & Utf8Error
	"Bytes.from_vec":      "Constructs `Bytes` from a `(Vec Int)` of byte values (0–255).",
	"Bytes.count":         "Returns the number of bytes.",
	"Bytes.nth":           "Returns `(Some byte)` at index `i`, or `None` if out of bounds.",
	"Bytes.slice":         "Returns `(Some slice)` for byte indices `[start, end)`, or `None` if out of bounds.",
	"Bytes.concat":        "Concatenates two `Bytes` values.",
	"Bytes.index_of":      "Returns `(Some byte_index)` of the first occurrence of needle, or `None`.",
	"Bytes.to_utf8":       "Validates UTF-8 and returns `(Ok Str)` or `(Error Utf8Error)`.",
	"Bytes.to_utf8_lossy": "Decodes bytes as UTF-8, replacing invalid sequences with U+FFFD.",
	"Utf8Error.message":   "Returns the human-readable UTF-8 decoding error message.",

	// List
	"List.count":   "Returns the number of elements in the list.",
	"List.nth":     "Returns `(Some elem)` at index `i`, or `None` if out of bounds.",
	"List.first":   "Returns `(Some head)` of the list, or `None` if empty.",
	"List.rest":    "Returns all elements after the first (or `'()` if empty).",
	"List.last":    "Returns `(Some last_elem)` of the list, or `None` if empty.",
	"List.conj":    "Prepends an element to the front of the list.",
	"List.peek":    "Returns `(Some head)` of the list, or `None` if empty.",
	"List.pop":     "Returns `(Some tail)` without the first element, or `None` if empty.",
	"List.concat":  "Appends the second list to the end of the first.",
	"List.reverse": "Returns a new list with elements in reverse order.",
	"List.take":    "Returns the first `n` elements of the list.",
	"List.drop":    "Returns the list without its first `n` elements.",
	"List.to_vec":  "Converts the list into a `(Vec a)`.",
	"List.map":     "Applies `f` to every element and returns the resulting list.",
	"List.filter":  "Returns a list containing only elements where `(pred x)` is `true`.",
	"List.reduce":  "Folds the list left-to-right starting from `init` using `(f acc elem)`.",
	"List.each":    "Invokes `(f elem)` for its side effects on each element, returning `Nil`.",

	// Vec
	"Vec.count":   "Returns the number of elements in the vector.",
	"Vec.nth":     "Returns `(Some elem)` at index `i`, or `None` if out of bounds.",
	"Vec.assoc":   "Returns `(Some updated_vec)` with element `i` replaced, or `None` if out of bounds.",
	"Vec.conj":    "Appends an element to the end of the vector.",
	"Vec.first":   "Returns `(Some first_elem)`, or `None` if empty.",
	"Vec.rest":    "Returns a vector without its first element (or `[]` if empty).",
	"Vec.last":    "Returns `(Some last_elem)`, or `None` if empty.",
	"Vec.peek":    "Returns `(Some last_elem)`, or `None` if empty.",
	"Vec.pop":     "Returns `(Some vec_without_last)`, or `None` if empty.",
	"Vec.concat":  "Appends the second vector to the end of the first.",
	"Vec.reverse": "Returns a new vector with elements in reverse order.",
	"Vec.take":    "Returns the first `n` elements of the vector.",
	"Vec.drop":    "Returns the vector without its first `n` elements.",
	"Vec.subvec":  "Returns `(Some slice)` for indices `[start, end)`, or `None` if out of bounds.",
	"Vec.to_list": "Converts the vector into a `(List a)`.",
	"Vec.map":     "Applies `f` to every element and returns the resulting vector.",
	"Vec.filter":  "Returns a vector containing only elements where `(pred x)` is `true`.",
	"Vec.reduce":  "Folds the vector left-to-right starting from `init` using `(f acc elem)`.",
	"Vec.each":    "Invokes `(f elem)` for its side effects on each element, returning `Nil`.",
	"Vec.sort":    "Returns a stably sorted copy of the vector (requires `Ord a`).",
	"Vec.sort_by": "Returns a stably sorted copy ordered by comparator `(Fn [a a] Ordering)`.",

	// Map
	"Map.empty":   "Returns an empty immutable `(Map k v)`.",
	"Map.from":    "Builds an immutable `(Map k v)` from a `(Vec [k v])` of key-value pairs.",
	"Map.get":     "Returns `(Some val)` for key `k`, or `None` if absent.",
	"Map.has?":    "Returns `true` if key `k` is present in the map.",
	"Map.assoc":   "Returns a new map with key `k` mapped to value `v`.",
	"Map.dissoc":  "Returns a new map with key `k` removed.",
	"Map.entries": "Returns all `[k v]` pairs in the map as a `(Vec [k v])`.",
	"Map.keys":    "Returns all keys in the map as a `(Vec k)`.",
	"Map.values":  "Returns all values in the map as a `(Vec v)`.",
	"Map.count":   "Returns the number of entries in the map.",
	"Map.merge":   "Returns a new map merging `other` into the receiver (keys in `other` win).",

	// Struct
	"Struct.entries": "Returns the unnamed struct's entries as `(List [Keyword Expr])`.",
	"Struct.count":   "Returns the number of fields in the unnamed struct.",

	// Option
	"Option.some?":     "Returns `true` if the option is `(Some x)`.",
	"Option.none?":     "Returns `true` if the option is `None`.",
	"Option.unwrap_or": "Returns the contained value if `Some`, otherwise returns `default`.",
	"Option.map":       "Maps `(Some x)` to `(Some (f x))`, leaving `None` unchanged.",
	"Option.and_then":  "Chains an Option-returning function onto `(Some x)`, leaving `None` unchanged.",
	"Option.ok_or":     "Converts `(Some x)` to `(Ok x)` and `None` to `(Error err)`.",

	// Result
	"Result.ok?":       "Returns `true` if the result is `(Ok x)`.",
	"Result.error?":    "Returns `true` if the result is `(Error e)`.",
	"Result.unwrap_or": "Returns the `Ok` value, or `default` on `Error`.",
	"Result.map":       "Maps `(Ok x)` to `(Ok (f x))`, leaving `(Error e)` unchanged.",
	"Result.and_then":  "Chains a Result-returning function onto `(Ok x)`, leaving `(Error e)` unchanged.",
	"Result.map_err":   "Maps `(Error e)` to `(Error (f e))`, leaving `(Ok x)` unchanged.",

	// Concurrency handles
	"Scope.spawn":  "Spawns a concurrent task inside the scope, returning a `(Task a)` handle.",
	"Scope.cancel": "Cancels the scope and all tasks running inside it.",
	"Task.await":   "Waits for the task to complete and returns its result.",
	"Chan.send":    "Sends a value onto the channel, returning `(Result Nil SendError)`.",
	"Chan.recv":    "Receives the next value from the channel, returning `(Option a)` (`None` when closed).",
	"Chan.close":   "Closes the channel so further receives drain and return `None`.",
	"Atom.deref":   "Atomically reads the current value stored in the `Atom`.",
	"Atom.reset":   "Atomically replaces the value in the `Atom` and returns the new value.",
	"Atom.swap":    "Atomically updates the `Atom` via CAS using `(f current)` and returns the new value.",
}

// BuiltinTypeDoc returns the built-in docstring for a type or prelude constructor name.
func BuiltinTypeDoc(name string) string {
	return BuiltinTypeDocs[name]
}

// ApplyBuiltinMethodDocs populates empty Doc fields on built-in TypeFn entries for typeTag.
func ApplyBuiltinMethodDocs(typeTag string, methods map[string]*TypeFn) {
	if typeTag == "" || len(methods) == 0 {
		return
	}
	for name, tf := range methods {
		if tf == nil || tf.Doc != "" {
			continue
		}
		if doc, ok := BuiltinMethodDocs[typeTag+"."+name]; ok {
			tf.Doc = doc
		}
	}
}

// ApplyBuiltinProtocolDocs populates empty Doc fields on a built-in Protocol and its method specs.
func ApplyBuiltinProtocolDocs(p *Protocol) {
	if p == nil || p.Name == nil {
		return
	}
	if p.Doc == "" {
		if doc, ok := BuiltinProtocolDocs[p.Name.Value]; ok {
			p.Doc = doc
		}
	}
	for _, spec := range p.MethodList {
		if spec != nil && spec.Doc == "" {
			if doc, ok := BuiltinProtocolDocs[p.Name.Value+"."+spec.Name]; ok {
				spec.Doc = doc
			}
		}
	}
}

func init() {
	if OptionDef != nil {
		OptionDef.Doc = BuiltinTypeDocs["Option"]
		if v := OptionDef.Variant("None"); v != nil {
			v.Doc = BuiltinTypeDocs["None"]
		}
		if v := OptionDef.Variant("Some"); v != nil {
			v.Doc = BuiltinTypeDocs["Some"]
		}
	}
	if ResultDef != nil {
		ResultDef.Doc = BuiltinTypeDocs["Result"]
		if v := ResultDef.Variant("Ok"); v != nil {
			v.Doc = BuiltinTypeDocs["Ok"]
		}
		if v := ResultDef.Variant("Error"); v != nil {
			v.Doc = BuiltinTypeDocs["Error"]
		}
	}
	if OrderingDef != nil {
		OrderingDef.Doc = BuiltinTypeDocs["Ordering"]
		if v := OrderingDef.Variant("Less"); v != nil {
			v.Doc = BuiltinTypeDocs["Less"]
		}
		if v := OrderingDef.Variant("Equal"); v != nil {
			v.Doc = BuiltinTypeDocs["Equal"]
		}
		if v := OrderingDef.Variant("Greater"); v != nil {
			v.Doc = BuiltinTypeDocs["Greater"]
		}
	}
}
