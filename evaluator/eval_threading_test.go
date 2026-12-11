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
        concat (u :name) ":" ((u :age).to_str)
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
        (fn [s] (concat "label=" s))

let s3 (-> u User.label (fn [s] (concat "inline=" s)))
let city1 (-> u :profile :city)
let city2
    -> u
        :profile
        :city

let updated
    -> u
        :age 31
        :name "bob"

concat (n1.to_str) "|" (n2.to_str) "|" s1 "|" s2 "|" s3 "|" city1 "|" city2 "|" (u.label) "|" (updated.label)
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
    msg show [n]
        concat "#" (n.to_str)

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
concat (single.to_str) "|" joined "|" via_proto "|" inline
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

	t.Run("thread-first -> with leading .msg bound message sends (multiline, inline, Vec, protocol)", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]

struct User {:name Str :age Int}

impl User
    anno label [User] Str
    msg label [u]
        concat (u :name) ":" ((u :age).to_str)
    anno greet [User Str] Str
    msg greet [u prefix]
        concat prefix " " (u :name)

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    msg show [n]
        concat "#" (n.to_str)

anno shout [Str] Str
defn shout [s]
    concat s "!"

let u (User {:name "alice" :age 30})
let s1
    -> u
        .greet "hello"
        shout

let s2 (-> u .label shout)
let s3
    -> u
        .label

let n1
    -> [1 2]
        .conj 3
        .conj 4
        .count

let n2 (-> [10 20] (.conj 30) .count)
let p1 (-> 7 .show)
let p2
    -> 8
        .show

concat s1 "|" s2 "|" s3 "|" (n1.to_str) "|" (n2.to_str) "|" p1 "|" p2
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "hello alice!|alice:30!|alice:30|4|3|#7|#8", val.String())
	})

	t.Run("leading .msg outside -> is rejected statically in Phase 2", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct User {:name Str}
let u (User {:name "alice"})
u .name
`
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "selector requires a target and a member name")
	})
}
