package repl

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestREPLFoundations(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	eval := func(code string) string {
		var out bytes.Buffer
		session.EvalInput(code, &out)
		return out.String()
	}

	assert.Equal(t, "true : Bool\n", eval("and true (1.< 2)"))
	assert.Equal(t, "false : Bool\n", eval("or false (2.< 1)"))
	assert.Equal(t, "true : Bool\n", eval(`"".empty?`))
	assert.Equal(t, "false : Bool\n", eval(`true.not`))
	assert.Equal(t, "7 : Int\n", eval(`10.- 3`))
	assert.Equal(t, "\"a\\nb\" : Str\n", eval(`"a\nb"`))
	assert.Equal(t, ":dry_run : Keyword\n", eval(`-> "--dry-run" (.trim_prefix "--") (.replace "-" "_") (Keyword)`))
	assert.Equal(t, "[1 2] : Vec\n", eval("def x 2\n`[1 ~x]"))
	assert.Equal(t, "{:a 2} : Struct\n", eval("`{:a ~x}"))

	assert.Equal(t, "<module core/os>\n", eval(`import core/os [exit]`))
	assert.Equal(t, "Process exited with code 3\n", eval(`exit 3`))
}
