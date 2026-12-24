package evaluator

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreCmdPipelines(t *testing.T) {
	helperBin := os.Args[0]

	t.Run("2-stage and 3-stage concurrent OS pipelines via $! | and .pipe", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [$! command]

def r1
    -> ($! %q -test.run=^TestHelperProcess$ -- echo hello world | %q -test.run=^TestHelperProcess$ -- upper)
        .map (fn [out] ((:stdout out).to_utf8_lossy))

def r2
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "echo" "pipe-me"])
        .pipe (command %q ["-test.run=^TestHelperProcess$" "--" "cat"])
        .pipe (command %q ["-test.run=^TestHelperProcess$" "--" "upper"])
        .run
        .map (fn [out] ((:stdout out).to_utf8_lossy))

[r1 r2]
`, helperBin, helperBin, helperBin, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok HELLO|WORLD) (Ok PIPE-ME) ]", val.String())
	})

	t.Run("raw non-UTF-8 binary data pipes byte-for-byte without corruption", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core/cmd [$!]

def expected ((Bytes.from_vec [0 255 254 128 111 107]).unwrap_or ("".to_bytes))
match ($! %q -test.run=^TestHelperProcess$ -- binary | %q -test.run=^TestHelperProcess$ -- cat)
    (Ok out)
        [((:stdout out).= expected) (((:stdout out).to_utf8).error?)]
    (Error _)
        [false false]
`, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ true true ]", val.String())
	})

	t.Run("early downstream exit exempts upstream SIGPIPE across 2 and 3 stages", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		start := time.Now()
		code := fmt.Sprintf(`
import core [->]
import core/cmd [$!]

def r2
    -> ($! %q -test.run=^TestHelperProcess$ -- spam | %q -test.run=^TestHelperProcess$ -- head1)
        .map (fn [out] (((:stdout out).to_utf8_lossy).trim))

def r3
    -> ($! %q -test.run=^TestHelperProcess$ -- spam | %q -test.run=^TestHelperProcess$ -- cat | %q -test.run=^TestHelperProcess$ -- head1)
        .map (fn [out] (((:stdout out).to_utf8_lossy).trim))

[r2 r3]
`, helperBin, helperBin, helperBin, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok spam-line) (Ok spam-line) ]", val.String())
		assert.Less(t, time.Since(start), 5*time.Second)
	})

	t.Run("stage-ordered stderr capture and pipefail root-cause precedence", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command Exit]

;; All stages succeed: stderr concatenated strictly in stage order (stage 0, stage 1, stage 2)
def ordered_stderr
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "stage" "E1:" "0" "0" "ok"])
        .pipe (command %q ["-test.run=^TestHelperProcess$" "--" "stage" "E2:" "0" "1" ""])
        .pipe (command %q ["-test.run=^TestHelperProcess$" "--" "stage" "E3" "0" "1" "!"])
        .run
        .map (fn [out] [((:stdout out).to_utf8_lossy) ((:stderr out).to_utf8_lossy)])

;; Stage 0 exits 2, stage 1 exits 3: leftmost root-cause (stage 0, code 2) wins, both stderrs preserved
def leftmost_fail
    match (-> (command %q ["-test.run=^TestHelperProcess$" "--" "stage" "S0ERR;" "2" "0" ""])
              (.pipe (command %q ["-test.run=^TestHelperProcess$" "--" "stage" "S1ERR" "3" "1" ""]))
              (.run))
        (Error (Exit _ {:code code :stderr stderr}))
            [code (stderr.to_utf8_lossy)]
        _
            [0 "unexpected"]

;; Upstream SIGPIPE + downstream real failure (exit 5): real failure (5) wins over SIGPIPE
def downstream_fail
    match (-> (command %q ["-test.run=^TestHelperProcess$" "--" "spam"])
              (.pipe (command %q ["-test.run=^TestHelperProcess$" "--" "stage" "down-err" "5" "0" ""]))
              (.run))
        (Error (Exit _ {:code code :stderr stderr}))
            [code (stderr.to_utf8_lossy)]
        _
            [0 "unexpected"]

;; allow_nonzero on failing upstream stage lets pipeline succeed
def allowed_upstream
    -> (:allow_nonzero (command %q ["-test.run=^TestHelperProcess$" "--" "stage" "" "1" "0" "kept"]) true)
        .pipe (command %q ["-test.run=^TestHelperProcess$" "--" "upper"])
        .run
        .map (fn [out] ((:stdout out).to_utf8_lossy))

[ordered_stderr leftmost_fail downstream_fail allowed_upstream]
`, helperBin, helperBin, helperBin, helperBin, helperBin, helperBin, helperBin, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok [ ok! E1:E2:E3 ]) [ 2 S0ERR;S1ERR ] [ 5 down-err ] (Ok KEPT) ]", val.String())
	})

	t.Run("pipeline timeout cancels all upstream stages and missing downstream stage cleans up upstream", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		start := time.Now()
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command Timeout NotFound]

def timed
    match (-> (command %q ["-test.run=^TestHelperProcess$" "--" "sleep" "5000" "p1" "e1"])
              (.pipe (command %q ["-test.run=^TestHelperProcess$" "--" "cat"]))
              (:timeout_ms (Some 120))
              (.run))
        (Error (Timeout _))
            "timeout"
        _
            "unexpected"

def missing_stage
    match (-> (command %q ["-test.run=^TestHelperProcess$" "--" "sleep" "5000" "" ""])
              (.pipe (command "lm_nonexistent_stage_bin_xyz_987" []))
              (.run))
        (Error (NotFound _))
            "not_found"
        _
            "unexpected"

[timed missing_stage]
`, helperBin, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ timeout not_found ]", val.String())
		assert.Less(t, time.Since(start), 3*time.Second)
	})

	t.Run("live $ pipeline streams final stdout and all stages stderr to ProcessContext", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		var outBuf, errBuf bytes.Buffer
		WithProcessContext(ProcessContext{Stdout: &outBuf, Stderr: &errBuf}, func() {
			env := setupTestEnv(t)
			code := fmt.Sprintf(`
import core/cmd [$]
$ %q -test.run=^TestHelperProcess$ -- stage e0 0 0 hello | %q -test.run=^TestHelperProcess$ -- upper
`, helperBin, helperBin)
			val, err := evalTestCode(t, env, nil, code)
			require.NoError(t, err)
			assert.Equal(t, "(Ok Nil)", val.String())
		})
		assert.Equal(t, "HELLO", outBuf.String())
		assert.Equal(t, "e0", errBuf.String())
	})
}
