package evaluator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlanketImplRuntime(t *testing.T) {
	t.Run("recursive blanket Printable on List and Box with nested containers and map show", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct Box [t] {:value t}

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    msg show [n]
        n.to_str

impl Printable Str
    msg show [s]
        s

anno join_shown [(List a)] Str
    where (Printable a)
defn join_shown [xs]
    match (xs.first)
        None
            ""
        (Some head)
            let rest (xs.rest)
            match (rest.first)
                None
                    head.show
                (Some _)
                    concat (head.show) ", " (join_shown rest)

impl Printable (List a)
    where (Printable a)
    msg show [xs]
        concat "[" (join_shown xs) "]"

impl Printable (Box a)
    where (Printable a)
    msg show [b]
        concat "Box(" ((b :value).show) ")"

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno show_empty_int_list [(List Int)] Str
defn show_empty_int_list [xs]
    xs.show

let s1 ((list 1 2 3).show)
let s2 ((list (list 1 2) (list 3)).show)
let s3 ((Box {:value (list 1 2)}).show)
let s4 (show_empty_int_list '())
let s5 ((map Printable.show (list (Box {:value 1}) (Box {:value 2}))).show)
concat s1 " | " s2 " | " s3 " | " s4 " | " s5
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[1, 2, 3] | [[1, 2], [3]] | Box([1, 2]) | [] | [Box(1), Box(2)]", val.String())
	})

	t.Run("blanket Foldable on (List a) with contextual anonymous fn", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
protocol Foldable [c a]
    anno fold [c b (Fn [b a] b)] b

impl Foldable (List a) a
    msg fold [xs acc f]
        match (xs.first)
            None
                acc
            (Some head)
                (xs.rest).fold (f acc head) f

let total ((list 10 20 30).fold 0 (fn [acc x] (+ acc x)))
let joined ((list "a" "b").fold "start" (fn [acc s] (concat acc "-" s)))
concat (total.to_str) ":" joined
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "60:start-a-b", val.String())
	})

	t.Run("runtime match on existential Printable respects blanket impl constraints", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct Box [t] {:value t}
type SecretId Int

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    msg show [n]
        n.to_str

impl Printable (List a)
    where (Printable a)
    msg show [xs]
        match (xs.first)
            None
                "[]"
            (Some head)
                concat (head.show) ":" ((xs.rest).show)

impl Printable (Box a)
    where (Printable a)
    msg show [b]
        concat "Box(" ((b :value).show) ")"

alias Sample (Union (Box Int) (Box (List Int)) (Box SecretId) (List SecretId))

anno describe_sample [Sample] Str
defn describe_sample [v]
    match v
        (Printable p)
            concat "P:" (p.show)
        _
            "not-printable"

let r1 (describe_sample (Box {:value 42}))
let r2 (describe_sample (Box {:value (list 1 2)}))
let r3 (describe_sample (Box {:value (SecretId 99)}))
let r4 (describe_sample (list (SecretId 99)))
concat r1 " | " r2 " | " r3 " | " r4
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "P:Box(42) | P:Box(1:2:[]) | not-printable | not-printable", val.String())
	})

	t.Run("multi-param blanket impl Merge on (List a) executes end-to-end", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    msg show [n]
        n.to_str

impl Printable (List a)
    where (Printable a)
    msg show [xs]
        match (xs.first)
            None
                ""
            (Some head)
                concat (head.show) ((xs.rest).show)

protocol Merge [a b out]
    anno merge [a b] out

impl Merge (List a) (List a) (List a)
    msg merge [xs ys]
        xs.concat ys

anno merge_and_show [a b] Str
    where (Merge a b out) (Printable out)
defn merge_and_show [x y]
    (x.merge y).show

merge_and_show (list 1 2) (list 3 4)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "1234", val.String())
	})
}
