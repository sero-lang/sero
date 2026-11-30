package evaluator

import (
	"testing"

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
    msg label [u]
        concat (u :name) ":" (str (u :age))
    anno greet [User Str] Str
    msg greet [u prefix]
        concat prefix " " (u :name)

anno shout [Str] Str
defn shout [s]
    concat s "!"

anno wrap [Str Str Str] Str
defn wrap [s left right]
    concat left s right

let n1 (-> 10 (+ 5) (+ 27))
let n2 (-> 42)

let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
let s1
    -> u
        User.greet "hello"
        wrap "[" "]"
        shout

let s2
    -> u
        User.label
        (fn [(Str s)] (concat "label=" s))

let s3 (-> u User.label (fn [(Str s)] (concat "inline=" s)))
let city1 (-> u :profile :city)
let city2
    -> u
        :profile
        :city

-> u
    :age 31
    :name "bob"

concat (str n1) "|" (str n2) "|" s1 "|" s2 "|" s3 "|" city1 "|" city2 "|" (u.label)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42|42|[hello alice]!|label=alice:30|inline=alice:30|Paris|Paris|bob:31", val.String())
	})

	t.Run("thread-last ->> inline and multiline with map, filter, reduce, and protocol methods", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [-> ->>]

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    msg show [n]
        concat "#" (str n)

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        Nil
            '()
        head
            cons (f head) (map f (cdr xs))

anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (car xs)
        Nil
            '()
        head
            if (pred head) (cons head (filter pred (cdr xs))) (filter pred (cdr xs))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (car xs)
        Nil
            acc
        head
            reduce f (f acc head) (cdr xs)

anno not_two [Int] Bool
defn not_two [n]
    if (= n 2) false true

let single (->> 99)
let joined
    ->> (list 1 2 3 4)
        filter not_two
        map Int.show
        reduce concat ""

let via_proto
    ->> (list 7 8)
        map Printable.show
        reduce concat ""

let inline (->> "c" (concat "b-") (concat "a-"))
concat (str single) "|" joined "|" via_proto "|" inline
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
    + n 1

anno shout [Str] Str
defn shout [s]
    concat s "!"

-> 10
    inc
    shout
`
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "shout: argument 1: expected Str, got Int")
	})
}
