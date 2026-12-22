package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenTypeMatchExhaustiveness(t *testing.T) {
	t.Run("rejects non-exhaustive matches on open types", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name: "Int literal arms without catch-all",
				code: `
anno label [Int] Str
defn label [n]
    match n
        1
            "one"
        2
            "two"
`,
				wantErr: "non-exhaustive match on Int: add a catch-all '_' or binding clause",
			},
			{
				name: "Str literal arms without catch-all",
				code: `
anno parse [Str] Int
defn parse [s]
    match s
        "a"
            1
`,
				wantErr: "non-exhaustive match on Str: add a catch-all '_' or binding clause",
			},
			{
				name: "Keyword literal arms without catch-all",
				code: `
anno code [Keyword] Int
defn code [k]
    match k
        :ok
            0
`,
				wantErr: "non-exhaustive match on Keyword: add a catch-all '_' or binding clause",
			},
			{
				name: "Symbol quoted arms without catch-all",
				code: `
anno kind [Symbol] Int
defn kind [s]
    match s
        'foo
            1
`,
				wantErr: "non-exhaustive match on Symbol: add a catch-all '_' or binding clause",
			},
			{
				name: "existential protocol partial type arms without catch-all",
				code: `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

impl Printable Str
    defn show [s]
        s

anno describe [Printable] Str
defn describe [x]
    match x
        (Int _)
            "int"
        (Str _)
            "str"
`,
				wantErr: "non-exhaustive match on Printable: add a catch-all '_' or binding clause",
			},
			{
				name: "dynamic Vec fixed-length pattern without catch-all",
				code: `
anno first2 [(Vec Int)] Int
defn first2 [v]
    match v
        [a b]
            a.+ b
`,
				wantErr: "non-exhaustive match on (Vec Int): add a catch-all '_' or binding clause",
			},
			{
				name: "unnamed Struct pattern without catch-all",
				code: `
anno read_x [Struct] Expr
defn read_x [s]
    match s
        {:x v}
            v
`,
				wantErr: "non-exhaustive match on Struct: add a catch-all '_' or binding clause",
			},
			{
				name: "nominal struct with refutable field literal without catch-all",
				code: `
struct Point {:x Int :y Int}
anno is_origin [Point] Bool
defn is_origin [p]
    match p
        {:x 0 :y 0}
            true
`,
				wantErr: "non-exhaustive match on Point: add a catch-all '_' or binding clause",
			},
			{
				name: "nominal type wrapper with refutable inner literal without catch-all",
				code: `
type Port Int
anno check_port [Port] Bool
defn check_port [p]
    match p
        (Port 80)
            true
`,
				wantErr: "non-exhaustive match on Port: add a catch-all '_' or binding clause",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})

	t.Run("accepts exhaustive matches on open and product types without extra wildcard", func(t *testing.T) {
		cases := []struct {
			name string
			code string
		}{
			{
				name: "Int with wildcard catch-all",
				code: `
anno label [Int] Str
defn label [n]
    match n
        1
            "one"
        _
            "other"
`,
			},
			{
				name: "Int with lowercase catch-all binding",
				code: `
anno label [Int] Int
defn label [n]
    match n
        0
            100
        other
            other
`,
			},
			{
				name: "Int with typed catch-all binding",
				code: `
anno inc [Int] Int
defn inc [n]
    match n
        (Int x)
            x.+ 1
`,
			},
			{
				name: "Nil matched by Nil literal",
				code: `
anno f [Nil] Int
defn f [x]
    match x
        Nil
            0
`,
			},
			{
				name: "fixed tuple VecLiteral matched irrefutably",
				code: `
anno sum2 [[Int Int]] Int
defn sum2 [pair]
    match pair
        [a b]
            a.+ b
`,
			},
			{
				name: "nominal struct matched irrefutably",
				code: `
struct Point {:x Int :y Int}
anno get_x [Point] Int
defn get_x [p]
    match p
        {:x x}
            x
`,
			},
			{
				name: "nominal type wrapper matched irrefutably",
				code: `
type Port Int
anno unwrap_port [Port] Int
defn unwrap_port [p]
    match p
        (Port n)
            n
`,
			},
			{
				name: "wildcard enum payload ignored with underscore",
				code: `
match None
    None
        0
    (Some _)
        1
`,
			},
			{
				name: "partial wildcard Result allows concrete Ok and wildcard Error",
				code: `
match (Ok 42)
    (Ok n)
        n.+ 1
    (Error _)
        0
`,
			},
			{
				name: "existential protocol matches concrete generic ((Box Int) b) and wildcard (Box _)",
				code: `
struct Box [a] {:v a}
protocol Printable [a]
    anno show [a] Str

impl Printable (Box a)
    where (Printable a)
    defn show [b]
        (b :v).show

impl Printable Int
    defn show [n]
        n.to_str

anno inspect_box [Printable] Int
defn inspect_box [p]
    match p
        ((Box Int) b)
            b :v
        (Box _)
            99
        _
            0
`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.NoError(t, err)
			})
		}
	})

	t.Run("rejects uninferred generic and wildcard enum payload bindings", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name: "bare generic nominal binding on existential protocol rejected",
				code: `
struct Box [a] {:v a}
protocol Printable [a]
    anno show [a] Str

anno inspect_box [Printable] Str
defn inspect_box [p]
    match p
        (Box b)
            "box"
        _
            "other"
`,
				wantErr: "cannot infer type arguments for generic Box from Printable; use an explicit type like ((Box ...) ...) or wildcard (Box _)",
			},
			{
				name: "bare generic enum binding on existential protocol rejected",
				code: `
protocol Printable [a]
    anno show [a] Str

anno inspect_opt [Printable] Str
defn inspect_opt [p]
    match p
        (Option o)
            "opt"
        _
            "other"
`,
				wantErr: "cannot infer type arguments for generic Option from Printable; use an explicit type like ((Option ...) ...) or wildcard (Option _)",
			},
			{
				name: "wildcard Option payload binding rejected",
				code: `
match None
    None
        0
    (Some x)
        1
`,
				wantErr: "cannot bind payload of Option.Some: target type (Option _) has wildcard type parameter; use '_' or annotate the target type",
			},
			{
				name: "wildcard Result Error payload binding rejected",
				code: `
match (Ok 1)
    (Ok n)
        n
    (Error e)
        0
`,
				wantErr: "cannot bind payload of Result.Error: target type (Result Int _) has wildcard type parameter; use '_' or annotate the target type",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})

	t.Run("Map container narrowing on recursive union and exhaustiveness", func(t *testing.T) {
		okCode := `
enum JsonNull
    Null

alias J (Union JsonNull Bool Int Str (Vec J) (Map Str J))

anno describe [J] Str
defn describe [j]
    match j
        Null
            "null"
        (Bool b)
            b.to_str
        (Int n)
            n.to_str
        (Str s)
            s
        (Vec xs)
            (xs.count).to_str
        (Map m)
            match (m.get "k")
                (Some v)
                    describe v
                None
                    "missing"

describe Null
`
		typ, err := checkCode(t, okCode)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		missingMap := `
alias J (Union Int (Map Str J))

anno bad [J] Int
defn bad [j]
    match j
        (Int n)
            n
`
		_, err = checkCode(t, missingMap)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "non-exhaustive match")
	})
}
