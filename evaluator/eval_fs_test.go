package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreFSExportsAndPrivacy(t *testing.T) {
	WithIsolatedModules(func() {
		mod, err := LoadModule("core/fs")
		require.NoError(t, err)
		for _, name := range []string{"File", "FileInfo", "read_file", "read_bytes", "write_file", "write_bytes", "open", "create", "stat", "exists?"} {
			assert.Contains(t, mod.Exports, name)
		}
		for _, priv := range []string{"__Handle", "__fs_read_bytes", "__fs_write_bytes", "__fs_exists", "__fs_stat", "__fs_open", "__fs_create", "__fs_file_read", "__fs_file_write", "__fs_file_close"} {
			assert.NotContains(t, mod.Exports, priv)
		}
	})
}

func TestCoreFSReadWriteStreamAndStat(t *testing.T) {
	tmpDir := t.TempDir()
	samplePath := filepath.Join(tmpDir, "hello.txt")
	streamPath := filepath.Join(tmpDir, "streamed.bin")
	missingPath := filepath.Join(tmpDir, "missing.txt")

	code := `import core/fs [read_file read_bytes write_file write_bytes open create stat exists?]
import core/io [IoError NotFound Closed read_all write_all copy BytesReader]

def w1 (write_file "` + samplePath + `" "hello from fs\n")
def ok_exists (exists? "` + samplePath + `")
def no_exists (exists? "` + missingPath + `")
def content
    match (read_file "` + samplePath + `")
        (Error e)
            e.message
        (Ok s)
            s
def missing_not_found
    = (read_file "` + missingPath + `") (Error NotFound)

def stream_roundtrip
    try [out (create "` + streamPath + `")
         _   (write_all out ("streamed-data".to_bytes))
         _   (out.close)
         in  (open "` + streamPath + `")
         bs  (read_all in 1024)
         _   (in.close)
         eof_after (in.read 4)]
        Ok bs

def stream_after_close_closed
    match (open "` + streamPath + `")
        (Error _)
            false
        (Ok f)
            def _ (f.close)
            = (f.read 4) (Error Closed)

def stat_size
    match (stat "` + streamPath + `")
        (Ok info)
            info :size
        (Error _)
            -1

[w1 ok_exists no_exists (content.trim) missing_not_found stream_after_close_closed stat_size]
`
	WithIsolatedModules(func() {
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		require.NoError(t, LoadCorePrelude(env))
		val, err := Eval(p.Program, env, nil)
		require.NoError(t, err)
		assert.Equal(t, `[ (Ok Nil) true false hello from fs true true 13 ]`, val.String())

		// Verify streamed file on disk
		raw, err := os.ReadFile(streamPath)
		require.NoError(t, err)
		assert.Equal(t, "streamed-data", string(raw))
	})
}
