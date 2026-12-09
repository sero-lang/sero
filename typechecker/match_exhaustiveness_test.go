package typechecker

import (
	"testing"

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
				name: "Any partial type arms without catch-all",
				code: `
anno describe [Any] Str
defn describe [x]
    match x
        (Int _)
            "int"
        (Str _)
            "str"
`,
				wantErr: "non-exhaustive match on Any: add a catch-all '_' or binding clause",
			},
			{
				name: "dynamic Vec fixed-length pattern without catch-all",
				code: `
anno first2 [(Vec Int)] Int
defn first2 [v]
    match v
        [a b]
            + a b
`,
				wantErr: "non-exhaustive match on (Vec Int): add a catch-all '_' or binding clause",
			},
			{
				name: "unnamed Struct pattern without catch-all",
				code: `
anno read_x [Struct] Any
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
            + x 1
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
            + a b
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
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.NoError(t, err)
			})
		}
	})
}
