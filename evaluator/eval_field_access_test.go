package evaluator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvalFieldAccessAndStructMacros(t *testing.T) {
	t.Run("keyword-first get/set and prelude get_in, assoc_in, update, update_in", func(t *testing.T) {
		env := setupTestEnv(t)
		require.NoError(t, LoadCorePrelude(env))
		code := `
derive [Eq ToStr]
    struct Geo {:lat Int :lng Int}

derive [Eq ToStr]
    struct Address {:city Str :geo Geo}

derive [Eq ToStr]
    struct User {:name Str :age Int :address Address}

def u (User {:name "alice" :age 30 :address (Address {:city "Sydney" :geo (Geo {:lat -33 :lng 151})})})
def u2 (:age (:name u "bob") 31)
def u3
    -> u
        :name "carol"
        update :age (fn [n] (n.+ 5))
        assoc_in [:address :city] "Melbourne"
        update_in [:address :geo :lat] (fn [x] (x.- 4))

def raw {:a {:b 10}}
def raw2 (update_in raw [:a :b] 5.+)

[
    (:name u)
    (:age u)
    (:name u2)
    (:age u2)
    (:name u3)
    (:age u3)
    (get_in u [:address :city])
    (get_in u3 [:address :city])
    (get_in u3 [:address :geo :lat])
    (get_in u3 [:address :geo :lng])
    (get_in raw [:a :b])
    (get_in raw2 [:a :b])
]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ alice 30 bob 31 carol 35 Sydney Melbourne -37 151 10 15 ]", val.String())
	})

	t.Run("struct macros reject invalid paths and keys with clear macro errors", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "get_in empty path",
				code:    "def s {:a 1}\nget_in s []",
				wantErr: "get_in: path must be a non-empty vector of :keyword literals",
			},
			{
				name:    "get_in non-vector path",
				code:    "def s {:a 1}\nget_in s :a",
				wantErr: "get_in: path must be a vector of :keyword literals",
			},
			{
				name:    "get_in non-keyword path element",
				code:    "def s {:a 1}\nget_in s [\"a\"]",
				wantErr: "get_in: path elements must be :keyword literals",
			},
			{
				name:    "assoc_in empty path",
				code:    "def s {:a 1}\nassoc_in s [] 2",
				wantErr: "assoc_in: path must be a non-empty vector of :keyword literals",
			},
			{
				name:    "assoc_in non-keyword path element",
				code:    "def s {:a 1}\nassoc_in s [1] 2",
				wantErr: "assoc_in: path elements must be :keyword literals",
			},
			{
				name:    "update non-keyword field",
				code:    "def s {:a 1}\nupdate s \"a\" 1.+",
				wantErr: "update: field key must be a :keyword literal",
			},
			{
				name:    "update_in empty path",
				code:    "def s {:a 1}\nupdate_in s [] 1.+",
				wantErr: "update_in: path must be a non-empty vector of :keyword literals",
			},
			{
				name:    "update_in non-keyword path element",
				code:    "def s {:a 1}\nupdate_in s [\"a\"] 1.+",
				wantErr: "update_in: path elements must be :keyword literals",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := setupTestEnv(t)
				require.NoError(t, LoadCorePrelude(env))
				_, err := evalTestCode(t, env, nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}
