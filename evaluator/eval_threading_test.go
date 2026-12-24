package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestThreadingMacros(t *testing.T) {
	t.Run("thread-first -> inline and multiline with functions, closures, and dot selectors", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [-> ->>]

struct Profile {:city Str}
struct User {:name Str :age Int :profile Profile}

impl User
    anno label [User] Str
    defn label [u]
        ":".join [(:name u) ((:age u).to_str)]
    anno greet [User Str] Str
    defn greet [u prefix]
        " ".join [prefix (:name u)]

anno shout [Str] Str
defn shout [s]
    s.concat "!"

anno wrap [Str Str Str] Str
defn wrap [s left right]
    "".join [left s right]

def n1 (-> 10 (.+ 5) (.+ 27))
def n2 (-> 42)

def u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
def s1
    -> u
        User.greet "hello"
        wrap "[" "]"
        shout

def s2
    -> u
        User.label
        (fn [s] ("label=".concat s))

def s3 (-> u (User.label) (fn [s] ("inline=".concat s)))
def city1 (-> u (:profile) (:city))
def city2
    -> u
        :profile
        :city

def updated
    -> u
        :age 31
        :name "bob"

"|".join [(n1.to_str) (n2.to_str) s1 s2 s3 city1 city2 (u.label) (updated.label)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42|42|[hello alice]!|label=alice:30|inline=alice:30|Paris|Paris|alice:30|bob:31", val.String())
	})

	t.Run("thread-last ->> inline and multiline with map, filter, reduce, and protocol methods", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [-> ->>]

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        "#".concat (n.to_str)

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (xs.first)
        None
            '()
        (Some head)
            if (pred head) ((filter pred (xs.rest)).conj head) (filter pred (xs.rest))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (xs.first)
        None
            acc
        (Some head)
            reduce f (f acc head) (xs.rest)

anno not_two [Int] Bool
defn not_two [n]
    if (n.= 2) false true

def single (->> 99)
def joined
    ->> (list 1 2 3 4)
        filter not_two
        map Int.show
        reduce Str.concat ""

def via_proto
    ->> (list 7 8)
        map Printable.show
        reduce Str.concat ""

def inline (->> "c" (Str.concat "b-") (Str.concat "a-"))
"|".join [(single.to_str) joined via_proto inline]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "99|#1#3#4|#7#8|a-b-c", val.String())
	})

	t.Run("threading macros preserve Phase 2 static type checking", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [-> ->>]

anno inc [Int] Int
defn inc [n]
    n.+ 1

anno shout [Str] Str
defn shout [s]
    s.concat "!"

-> 10
    inc
    shout
`
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "shout: argument 1: expected Str, got Int")
	})

	t.Run("thread-first -> with leading .msg bound message sends (multiline, inline, Vec, protocol)", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]

struct User {:name Str :age Int}

impl User
    anno label [User] Str
    defn label [u]
        ":".join [(:name u) ((:age u).to_str)]
    anno greet [User Str] Str
    defn greet [u prefix]
        " ".join [prefix (:name u)]

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        "#".concat (n.to_str)

anno shout [Str] Str
defn shout [s]
    s.concat "!"

def u (User {:name "alice" :age 30})
def s1
    -> u
        .greet "hello"
        shout

def s2 (-> u (.label) (shout))
def s3
    -> u
        .label

def n1
    -> [1 2]
        .conj 3
        .conj 4
        .count

def n2 (-> [10 20] (.conj 30) (.count))
def p1 (-> 7 (.show))
def p2
    -> 8
        .show

"|".join [s1 s2 s3 (n1.to_str) (n2.to_str) p1 p2]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "hello alice!|alice:30!|alice:30|4|3|#7|#8", val.String())
	})

	t.Run("leading .msg outside -> is rejected statically in Phase 2", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
def f .name
`
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "selector requires a target and a member name")
	})

	t.Run("thread-last ->> supports Type.fn, bound val.fn, val.fn with args, and indented fn", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [-> ->>]

struct Joiner {:sep Str}

impl Joiner
    anno pair [Joiner Str Str] Str
    defn pair [j a b]
        (:sep j).join [a b]

def j (Joiner {:sep ":"})

def s_type_inline (->> "  hi  " (Str.trim) (Str.upper_case))
def s_type_ml
    ->> "  hello  "
        Str.trim
        Str.upper_case
def bound_inline (->> "world" ("hello ".concat))
def bound_args_inline (->> "right" (j.pair "left"))
def bound_args_ml
    ->> "right"
        j.pair "left"
def ml_fn
    ->> 5
        fn [n]
            n.* 2
def kw_read_inline (->> j (:sep))
def kw_read_ml
    ->> j
        :sep

"|".join [s_type_inline s_type_ml bound_inline bound_args_inline bound_args_ml (ml_fn.to_str) kw_read_inline kw_read_ml]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "HI|HELLO|hello world|left:right|left:right|10|:|:", val.String())
	})

	t.Run("-> and ->> reject invalid steps with clear macro errors", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "-> inline chained prefix dot",
				code:    `import core [->]` + "\n" + `(-> " hi " .trim.upper_case)`,
				wantErr: "->: chained '.a.b' is not supported; write separate '.a' and '.b' steps",
			},
			{
				name:    "-> multiline chained prefix dot",
				code:    "import core [->]\n-> \" hi \"\n    .trim.upper_case",
				wantErr: "->: chained '.a.b' is not supported; write separate '.a' and '.b' steps",
			},
			{
				name:    "-> inline chained prefix dot with args",
				code:    `import core [->]` + "\n" + `(-> " hi " (.trim.concat "!"))`,
				wantErr: "->: chained '.a.b' is not supported; write separate '.a' and '.b' steps",
			},
			{
				name:    "-> multiline chained prefix dot with args",
				code:    "import core [->]\n-> \" hi \"\n    .trim.concat \"!\"",
				wantErr: "->: chained '.a.b' is not supported; write separate '.a' and '.b' steps",
			},
			{
				name:    "->> inline 0-arg leading .fn",
				code:    `import core [->>]` + "\n" + `(->> "hi" .upper_case)`,
				wantErr: "->>: leading '.fn' is only supported in '->' (use '->' or 'Type.fn')",
			},
			{
				name:    "->> multiline 0-arg leading .fn",
				code:    "import core [->>]\n->> \"hi\"\n    .upper_case",
				wantErr: "->>: leading '.fn' is only supported in '->' (use '->' or 'Type.fn')",
			},
			{
				name:    "->> inline multi-arg leading .fn",
				code:    `import core [->>]` + "\n" + `(->> [1 2] (.conj 3))`,
				wantErr: "->>: leading '.fn' is only supported in '->' (use '->' or 'Type.fn')",
			},
			{
				name:    "->> multiline multi-arg leading .fn",
				code:    "import core [->>]\n->> [1 2]\n    .conj 3",
				wantErr: "->>: leading '.fn' is only supported in '->' (use '->' or 'Type.fn')",
			},
			{
				name:    "->> inline chained prefix dot",
				code:    `import core [->>]` + "\n" + `(->> " hi " .trim.upper_case)`,
				wantErr: "->>: leading '.fn' is only supported in '->' (use '->' or 'Type.fn')",
			},
			{
				name:    "-> inline bare keyword step rejected",
				code:    "import core [->]\nstruct User {:name Str}\ndef u (User {:name \"a\"})\n(-> u :name)",
				wantErr: "->: each pipeline step must be a call form",
			},
			{
				name:    "-> inline bare function symbol rejected",
				code:    "import core [->]\nanno f [Int] Int\ndefn f [n]\n    n\n(-> 1 f)",
				wantErr: "->: each pipeline step must be a call form",
			},
			{
				name:    "-> inline bare leading dot rejected",
				code:    `import core [->]` + "\n" + `(-> [1 2] .count)`,
				wantErr: "->: each pipeline step must be a call form",
			},
			{
				name:    "-> inline bare Type.fn rejected",
				code:    `import core [->]` + "\n" + `(-> 10 Int.to_str)`,
				wantErr: "->: each pipeline step must be a call form",
			},
			{
				name:    "->> inline bare keyword step rejected",
				code:    "import core [->>]\nstruct User {:name Str}\ndef u (User {:name \"a\"})\n(->> u :name)",
				wantErr: "->>: each pipeline step must be a call form",
			},
			{
				name:    "->> inline bare Type.fn rejected",
				code:    `import core [->>]` + "\n" + `(->> "hi" Str.upper_case)`,
				wantErr: "->>: each pipeline step must be a call form",
			},
			{
				name:    "->> inline keyword update",
				code:    "import core [->>]\nstruct User {:age Int}\ndef u (User {:age 1})\n(->> u (:age 2))",
				wantErr: "->>: ':keyword' struct update requires '->' (receiver must be first)",
			},
			{
				name:    "->> multiline keyword update",
				code:    "import core [->>]\nstruct User {:age Int}\ndef u (User {:age 1})\n->> u\n    :age 2",
				wantErr: "->>: ':keyword' struct update requires '->' (receiver must be first)",
			},
			{
				name:    "-> empty list step",
				code:    `import core [->]` + "\n" + `(-> 42 ())`,
				wantErr: "->: empty () is not a valid pipeline step",
			},
			{
				name:    "->> empty list step",
				code:    `import core [->>]` + "\n" + `(->> 42 ())`,
				wantErr: "->>: empty () is not a valid pipeline step",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := setupTestEnv(t)
				_, err := evalTestCode(t, env, nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})

	t.Run("-> and ->> preserve original user token locations for LSP diagnostics and hover", func(t *testing.T) {
		env := setupTestEnv(t)
		code := "import core [-> ->>]\n" +
			"def a (-> 10 (Int.to_str))\n" +
			"def b (-> 10 (fn [n] (n.+ 1)))\n" +
			"def c (-> 10 (.to_str))\n" +
			"def d (->> 10 (Int.to_str))\n" +
			"def e (->> 10 (fn [n] (n.+ 1)))\n"

		p := parser.NewParserWithFile(code, "user.sr")
		p.Parse()
		require.Empty(t, p.Errors)

		expanded, err := MacroExpand(p.Program, env, nil)
		require.NoError(t, err)

		prog, ok := expanded.(*ast.List)
		require.True(t, ok)

		// prog.Value: [do, (import ...), (def a ...), (def b ...), (def c ...), (def d ...), (def e ...)]
		checkHeadToken := func(defIdx int, wantLine int, wantHead string) {
			defForm := prog.Value[defIdx].(*ast.List)
			callForm := defForm.Value[2].(*ast.List)
			headList := callForm.Value[0].(*ast.List)
			headSym := headList.Value[0].(*ast.Symbol)
			require.NotNil(t, headSym.Token)
			assert.Equal(t, wantHead, headSym.Value)
			assert.Equal(t, "user.sr", headSym.Token.FilePath)
			assert.Equal(t, wantLine, headSym.Token.Line)
		}

		checkHeadToken(2, 2, ".")  // (-> 10 Int.to_str)
		checkHeadToken(3, 3, "fn") // (-> 10 (fn [n] ...))
		checkHeadToken(4, 4, ".")  // (-> 10 .to_str)
		checkHeadToken(5, 5, ".")  // (->> 10 Int.to_str)
		checkHeadToken(6, 6, "fn") // (->> 10 (fn [n] ...))
	})
}
