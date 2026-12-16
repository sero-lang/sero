package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlanketImplTypechecking(t *testing.T) {
	t.Run("recursive blanket impls on List and Box with nested containers and rigid generics", func(t *testing.T) {
		code := `
struct Box [t] {:value t}

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

impl Printable Str
    defn show [s]
        s

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        match (car xs)
            None
                ""
            (Some head)
                ",".join [(head.show) ((cdr xs).show)]

impl Printable (Box a)
    where (Printable a)
    defn show [b]
        "".join ["Box(" ((b :value).show) ")"]

anno show_nested [(Box (List a))] Str
    where (Printable a)
defn show_nested [b]
    b.show

anno render_box [(Fn [(Box Int)] Str) (Box Int)] Str
defn render_box [f b]
    f b

anno render_existential [Printable] Str
defn render_existential [x]
    x.show

def s1 ((list 1 2 3).show)
def s2 ((list (list 1 2) (list 3)).show)
def s3 ((Box {:value (list 1 2)}).show)
def s4 ((list (Box {:value "hi"})).show)
def s5 (show_nested (Box {:value (list 7 8)}))
def s6 (render_box Box.show (Box {:value 9}))
def s7 (render_existential (Box {:value (list 1 2)}))
"".join [s1 s2 s3 s4 s5 s6 s7]
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("rejects missing inner impl across direct call, map, higher-order fn, and existential", func(t *testing.T) {
		base := `
struct Box [t] {:value t}
type SecretId Int

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        match (car xs)
            None
                ""
            (Some head)
                (head.show).concat ((cdr xs).show)

impl Printable (Box a)
    where (Printable a)
    defn show [b]
        (b :value).show

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (f head) (map f (cdr xs))

anno render_existential [Printable] Str
defn render_existential [x]
    x.show

anno render_secret_box [(Fn [(Box SecretId)] Str) (Box SecretId)] Str
defn render_secret_box [f b]
    f b
`
		cases := []struct {
			name string
			tail string
			want string
		}{
			{
				name: "direct Box of non-Printable",
				tail: `(Box {:value (SecretId 1)}).show`,
				want: "SecretId does not satisfy constraint (Printable SecretId)",
			},
			{
				name: "direct List of non-Printable",
				tail: `(list (SecretId 1)).show`,
				want: "SecretId does not satisfy constraint (Printable SecretId)",
			},
			{
				name: "nested Box of List of non-Printable",
				tail: `(Box {:value (list (SecretId 1))}).show`,
				want: "SecretId does not satisfy constraint (Printable SecretId)",
			},
			{
				name: "map Printable.show over List of Box of non-Printable",
				tail: `map Printable.show (list (Box {:value (SecretId 1)}))`,
				want: "SecretId does not satisfy constraint (Printable SecretId)",
			},
			{
				name: "existential Printable rejects Box of non-Printable",
				tail: `render_existential (Box {:value (SecretId 1)})`,
				want: "expected Printable, got (Box SecretId)",
			},
			{
				name: "non-generic higher-order fn rejects Printable.show for (Box SecretId)",
				tail: `render_secret_box Printable.show (Box {:value (SecretId 1)})`,
				want: "expected (Fn [(Box SecretId)] Str)",
			},
			{
				name: "empty list with constrained blanket impl requires concrete element type",
				tail: `'().show`,
				want: "unbound type variable",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkGenericsCode(t, base+"\n"+tc.tail)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.want)
			})
		}
	})

	t.Run("strict non-overlap coherence rejects conflicting impls in both orders", func(t *testing.T) {
		proto := `
struct Box [t] {:value t}

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str
`
		cases := []struct {
			name string
			code string
			want string
		}{
			{
				name: "concrete (List Int) then blanket (List a)",
				code: proto + `
impl Printable (List Int)
    defn show [xs]
        "ints"

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        "any"
`,
				want: "overlapping implementation",
			},
			{
				name: "blanket (List a) then concrete (List Int)",
				code: proto + `
impl Printable (List a)
    where (Printable a)
    defn show [xs]
        "any"

impl Printable (List Int)
    defn show [xs]
        "ints"
`,
				want: "overlapping implementation",
			},
			{
				name: "blanket (Box a) then concrete (Box Int)",
				code: proto + `
impl Printable (Box a)
    where (Printable a)
    defn show [b]
        (b :value).show

impl Printable (Box Int)
    defn show [b]
        (b :value).to_str
`,
				want: "overlapping implementation",
			},
			{
				name: "universal blanket a conflicts with existing Int",
				code: proto + `
impl Printable a
    defn show [x]
        "anything"
`,
				want: "overlapping implementation",
			},
			{
				name: "alpha-renamed duplicate blanket (List a) and (List x)",
				code: proto + `
impl Printable (List a)
    where (Printable a)
    defn show [xs]
        "a"

impl Printable (List x)
    where (Printable x)
    defn show [xs]
        "x"
`,
				want: "overlapping implementation",
			},
			{
				name: "where clause var missing from impl head",
				code: proto + `
impl Printable (Box a)
    where (Printable b)
    defn show [x]
        "bad"
`,
				want: "does not appear in impl target type",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkGenericsCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.want)
			})
		}
	})

	t.Run("super-constraints and unconstrained blanket impl on empty list", func(t *testing.T) {
		code := `
struct Box [t] {:value t}

protocol Equatable [a]
    anno eq [a a] Bool

protocol Orderable [a]
    where (Equatable a)
    anno lt [a a] Bool

impl Equatable Int
    defn eq [x y]
        x.= y

impl Orderable Int
    defn lt [x y]
        x.= y

impl Equatable (Box a)
    where (Equatable a)
    defn eq [x y]
        (x :value).eq (y :value)

impl Orderable (Box a)
    where (Orderable a)
    defn lt [x y]
        (x :value).lt (y :value)

protocol Size [a]
    anno size [a] Int

impl Size (List a)
    defn size [xs]
        match (car xs)
            None
                0
            (Some _)
                1.+ ((cdr xs).size)

def ok ((Box {:value 1}).lt (Box {:value 2}))
def n ('().size)
def m ((list 1 2 3).size)
if ok (n.+ m) 0
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))

		// Missing super-constraint impl for Ord (Box a) when Equatable (Box a) doesn't exist must fail.
		badSuper := `
struct Box [t] {:value t}

protocol Equatable [a]
    anno eq [a a] Bool

protocol Orderable [a]
    where (Equatable a)
    anno lt [a a] Bool

impl Orderable (Box a)
    where (Orderable a)
    defn lt [x y]
        (x :value).lt (y :value)
`
		_, err = checkGenericsCode(t, badSuper)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "requires (Equatable (Box a))")
	})

	t.Run("multi-param blanket impl resolves output type var in chained where constraints", func(t *testing.T) {
		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        match (car xs)
            None
                ""
            (Some head)
                (head.show).concat ((cdr xs).show)

protocol Merge [a b out]
    anno merge [a b] out

impl Merge (List a) (List a) (List a)
    defn merge [xs ys]
        append xs ys

anno merge_and_show [a b] Str
    where (Merge a b out) (Printable out)
defn merge_and_show [x y]
    (x.merge y).show

merge_and_show (list 1 2) (list 3 4)
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})
}
