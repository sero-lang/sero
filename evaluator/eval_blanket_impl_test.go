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
    defn show [n]
        str n

impl Printable Str
    defn show [s]
        s

anno join_shown [(List a)] Str
    where (Printable a)
defn join_shown [xs]
    match (car xs)
        Nil
            ""
        head
            let rest (cdr xs)
            match (car rest)
                Nil
                    show head
                _
                    concat (show head) ", " (join_shown rest)

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        concat "[" (join_shown xs) "]"

impl Printable (Box a)
    where (Printable a)
    defn show [b]
        concat "Box(" (show (b :value)) ")"

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        Nil
            '()
        head
            cons (f head) (map f (cdr xs))

anno show_empty_int_list [(List Int)] Str
defn show_empty_int_list [xs]
    show xs

let s1 (show (list 1 2 3))
let s2 (show (list (list 1 2) (list 3)))
let s3 (show (Box {:value (list 1 2)}))
let s4 (show_empty_int_list '())
let s5 (show (map show (list (Box {:value 1}) (Box {:value 2}))))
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
    anno fold [(Fn [b a] b) b c] b

impl Foldable (List a) a
    defn fold [f acc xs]
        match (car xs)
            Nil
                acc
            head
                fold f (f acc head) (cdr xs)

let total (fold (fn [acc x] (+ acc x)) 0 (list 10 20 30))
let joined (fold (fn [acc s] (concat acc "-" s)) "start" (list "a" "b"))
concat (str total) ":" joined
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
    defn show [n]
        str n

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        match (car xs)
            Nil
                "[]"
            head
                concat (show head) ":" (show (cdr xs))

impl Printable (Box a)
    where (Printable a)
    defn show [b]
        concat "Box(" (show (b :value)) ")"

anno describe_any [Any] Str
defn describe_any [v]
    match v
        (Printable p)
            concat "P:" (show p)
        _
            "not-printable"

let r1 (describe_any (Box {:value 42}))
let r2 (describe_any (Box {:value (list 1 2)}))
let r3 (describe_any (Box {:value (SecretId 99)}))
let r4 (describe_any (list (SecretId 99)))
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
    defn show [n]
        str n

impl Printable (List a)
    where (Printable a)
    defn show [xs]
        match (car xs)
            Nil
                ""
            head
                concat (show head) (show (cdr xs))

protocol Merge [a b out]
    anno merge [a b] out

impl Merge (List a) (List a) (List a)
    defn merge [xs ys]
        append xs ys

anno merge_and_show [a b] Str
    where (Merge a b out) (Printable out)
defn merge_and_show [x y]
    show (merge x y)

merge_and_show (list 1 2) (list 3 4)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "1234", val.String())
	})
}
