package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreJson(t *testing.T) {
	t.Run("private Go shims are not exported from core/json", func(t *testing.T) {
		mod, err := LoadModule("core/json")
		require.NoError(t, err)
		for _, hidden := range []string{
			"__json_parse_bytes",
			"__json_quote_str",
			"__json_stringify",
			"__json_stringify_pretty",
			"__json_macro_error",
		} {
			_, exported := mod.Exports[hidden]
			assert.False(t, exported, "private shim %s must not be exported", hidden)
		}
		for _, pub := range []string{
			"JsonNull", "Null", "Json", "ParseError", "DecodeError", "ToJson", "FromJson",
			"parse", "parse_bytes", "decode", "decode_bytes", "stringify", "stringify_pretty",
			"__derive_ToJson", "__derive_FromJson",
		} {
			_, exported := mod.Exports[pub]
			assert.True(t, exported, "public export %s missing from core/json", pub)
		}
	})

	t.Run("aliased import derive [j/ToJson j/FromJson] works without unqualified Json/DecodeError imports", func(t *testing.T) {
		code := `
import core [derive]
import core/json j

derive [Eq j/ToJson j/FromJson]
    struct Point {:y Int :x Int}

def p (Point {:y 2 :x 1})
def encoded (p.to_json)
anno dec [Str] (Result Point j/DecodeError)
defn dec [s]
    j/decode s
[ encoded ((dec encoded).= (Ok p)) ]
`
		env := setupTestEnv(t)
		res, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `[ {"x":1,"y":2} true ]`, res.String())
	})

	t.Run("preserves exact int64 boundaries, duplicate-key last-write-wins, and invalid UTF-8 errors", func(t *testing.T) {
		code := `
import core/json [parse parse_bytes stringify]

def max_i64 (parse "9223372036854775807")
def min_i64 (parse "-9223372036854775808")
def dup_obj (parse "{\"k\": 1, \"k\": 2}")
def bad_utf8_bytes ((Bytes.from_vec [34 255 34]).unwrap_or ("".to_bytes))
def bad_utf8 (parse_bytes bad_utf8_bytes)

[
    (max_i64.map stringify)
    (min_i64.map stringify)
    (dup_obj.map stringify)
    (bad_utf8.error?)
]
`
		env := setupTestEnv(t)
		res, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `[ (Ok 9223372036854775807) (Ok -9223372036854775808) (Ok {"k":2}) true ]`, res.String())
	})

	t.Run("static and macro rejections", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantSub string
		}{
			{
				name: "derive [json/ToJson] rejects enum with clear guidance",
				code: `
import core [derive]
import core/json

derive [json/ToJson]
    enum Color
        Red
        Blue
`,
				wantSub: "cannot auto-derive ToJson for enum Color",
			},
			{
				name: "derive [json/FromJson] rejects enum with clear guidance",
				code: `
import core [derive]
import core/json

derive [json/FromJson]
    enum Color
        Red
        Blue
`,
				wantSub: "cannot auto-derive FromJson for enum Color",
			},
			{
				name: "non-Str Map keys rejected statically for FromJson",
				code: `
import core/json

match (json/parse "{}")
    (Ok raw)
        (Map Int Str).from_json raw
    (Error _)
        Error (json/DecodeError {:path "" :message "parse"})
`,
				wantSub: "from_json",
			},
			{
				name: "non-Str Map keys rejected statically",
				code: `
import core/json

def m (Map.from [[1 "a"] [2 "b"]])
m.to_json
`,
				wantSub: "to_json",
			},
			{
				name: "unnamed struct rejected statically",
				code: `
import core/json

{:name "alice"}.to_json
`,
				wantSub: "to_json",
			},
			{
				name: "without importing core/json built-in types do not expose to_json",
				code: `
"hello".to_json
`,
				wantSub: "type Str has no function 'to_json'",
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

	t.Run("cross-module derived ToJson struct works without importing core/json at call site", func(t *testing.T) {
		tmpRoot := t.TempDir()
		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: tmpRoot}, func() {
				modDir := filepath.Join(tmpRoot, "json_models")
				require.NoError(t, os.MkdirAll(modDir, 0o755))
				modSrc := `import core [derive]
import core/json

derive [Eq json/ToJson]
    struct Item {:label Str :id Int}
`
				require.NoError(t, os.WriteFile(filepath.Join(modDir, "models.sr"), []byte(modSrc), 0o644))

				callerSrc := `import json_models [Item]

(Item {:label "book" :id 5}).to_json
`
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				require.NoError(t, LoadCorePrelude(env))
				res, err := evalTestCode(t, env, nil, callerSrc)
				require.NoError(t, err)
				assert.Equal(t, `{"id":5,"label":"book"}`, res.String())
			})
		})
	})
}
