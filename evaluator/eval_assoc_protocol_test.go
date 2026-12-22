package evaluator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssociatedProtocolAndDictPassing(t *testing.T) {
	t.Run("concrete, nested blanket, and multi-level dictionary passing", func(t *testing.T) {
		code := `
import core [derive]

derive [Eq ToStr]
    struct Box [a] {:val a}

protocol Default [a]
    anno zero [] a

impl Default Int
    defn zero []
        0

impl Default Str
    defn zero []
        ""

impl Default (Option a)
    where (Default a)
    defn zero []
        Some (a.zero)

impl Default (Box a)
    where (Default a)
    defn zero []
        Box {:val (a.zero)}

[
    ((Int.zero).to_str)
    ((Str.zero).to_str)
    (((Box Int).zero).to_str)
    (((Box (Box Int)).zero).to_str)
    (((Option (Box Str)).zero).to_str)
]
`
		env := setupTestEnv(t)
		res, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `[ 0  (Box {:val 0}) (Box {:val (Box {:val 0})}) (Some (Box {:val })) ]`, res.String())
	})

	t.Run("generic defn with where dict constraints, bare 0-arg call, and super-constraints", func(t *testing.T) {
		code := `
import core [derive]

derive [Eq ToStr]
    struct Pair [a b] {:first a :second b}

protocol Default [a]
    anno zero [] a

protocol Resettable [a]
    where (Default a)
    anno reset [a] a

impl Default Int
    defn zero []
        0

impl Default Str
    defn zero []
        "empty"

impl Resettable Int
    defn reset [_]
        0

impl Default (Pair a b)
    where (Default a) (Default b)
    defn zero []
        Pair {:first (a.zero) :second (b.zero)}

anno make_default [] a
    where (Default a)
defn make_default []
    a.zero

anno make_from_resettable [] a
    where (Resettable a)
defn make_from_resettable []
    a.zero

anno get_pair [] (Pair Int Str)
defn get_pair []
    make_default

anno get_reset_int [] Int
defn get_reset_int []
    make_from_resettable

[ ((get_pair).to_str) ((get_reset_int).to_str) ]
`
		env := setupTestEnv(t)
		res, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `[ (Pair {:first 0 :second empty}) 0 ]`, res.String())
	})

	t.Run("higher-order use of concrete, blanket, TypeVar, and generic dict-passing functions", func(t *testing.T) {
		code := `
import core [derive]

derive [Eq ToStr]
    struct Wrap [a] {:v a}

protocol FromText [a]
    anno from_text [Str] (Option a)

impl FromText Int
    defn from_text [s]
        s.parse_int

impl FromText (Wrap a)
    where (FromText a)
    defn from_text [s]
        (a.from_text s).map (fn [x] (Wrap {:v x}))

impl FromText (Vec a)
    where (FromText a)
    defn from_text [s]
        def parts (s.split ",")
        def decoded (parts.map a.from_text)
        anno collect [(Vec (Option a)) Int (Vec a)] (Option (Vec a))
        defn collect [xs i acc]
            match (xs.nth i)
                None
                    Some acc
                (Some None)
                    None
                (Some (Some v))
                    collect xs (i.+ 1) (acc.conj v)
        collect decoded 0 []

anno parse_generic [Str] (Option a)
    where (FromText a)
defn parse_generic [s]
    a.from_text s

anno parse_all_wraps [(Vec Str)] (Vec (Option (Wrap Int)))
defn parse_all_wraps [xs]
    xs.map parse_generic

def r1 (["1" "2"].map Int.from_text)
def r2 (["3" "4"].map (Wrap Int).from_text)
def r3 ((Vec (Wrap Int)).from_text "10,20")
def r4 (parse_all_wraps ["7" "bad"])

[ (r1.to_str) (r2.to_str) (r3.to_str) (r4.to_str) ]
`
		env := setupTestEnv(t)
		res, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `[ [ (Some 1) (Some 2) ] [ (Some (Wrap {:v 3})) (Some (Wrap {:v 4})) ] (Some [ (Wrap {:v 10}) (Wrap {:v 20}) ]) [ (Some (Wrap {:v 7})) None ] ]`, res.String())
	})

	t.Run("static rejections for associated protocol methods", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantSub string
		}{
			{
				name: "calling associated method on value receiver rejected",
				code: `
protocol Default [a]
    anno zero [] a

impl Default Int
    defn zero []
        0

42.zero
`,
				wantSub: "associated protocol function",
			},
			{
				name: "calling bare Protocol.method without target type rejected",
				code: `
protocol Default [a]
    anno zero [] a

impl Default Int
    defn zero []
        0

Default.zero
`,
				wantSub: "requires a target type",
			},
			{
				name: "calling bare parameterized NominalDef.method without type args rejected",
				code: `
struct Box [a] {:v a}

protocol Default [a]
    anno zero [] a

impl Default (Box a)
    where (Default a)
    defn zero []
        Box {:v (a.zero)}

Box.zero
`,
				wantSub: "requires type arguments",
			},
			{
				name: "calling associated method when nested constraint is missing rejected",
				code: `
struct Box [a] {:v a}

protocol Default [a]
    anno zero [] a

impl Default Int
    defn zero []
        0

impl Default (Box a)
    where (Default a)
    defn zero []
        Box {:v (a.zero)}

(Box Bool).zero
`,
				wantSub: "does not satisfy constraint (Default Bool)",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := setupTestEnv(t)
				_, err := evalTestCode(t, env, nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantSub)
			})
		}
	})
}
