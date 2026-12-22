package evaluator

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/typechecker"
)

func setupBenchEnv(b *testing.B, setup string) *ast.Environment {
	b.Helper()
	env := ast.NewEnvironment()
	if _, err := LoadBuiltins(env); err != nil {
		b.Fatal(err)
	}
	if err := LoadCorePrelude(env); err != nil {
		b.Fatal(err)
	}
	if setup != "" {
		p := parser.NewParser(setup)
		p.Parse()
		if len(p.Errors) > 0 {
			b.Fatalf("parse error: %s", p.Errors[0].String())
		}
		if _, err := Eval(p.Program, env, nil); err != nil {
			b.Fatalf("eval setup error: %v", err)
		}
	}
	return env
}

func compileBenchExpr(b *testing.B, env *ast.Environment, code string) ast.Node {
	b.Helper()
	p := parser.NewParser(code)
	p.Parse()
	if len(p.Errors) > 0 {
		b.Fatalf("parse error: %s", p.Errors[0].String())
	}
	expanded, err := MacroExpand(p.Program, env, nil)
	if err != nil {
		b.Fatalf("macro expand error: %v", err)
	}
	lowered, _, err := typechecker.New(LoadModule).Check(expanded, typechecker.FromEnv(env))
	if err != nil {
		b.Fatalf("typecheck error: %v", err)
	}
	return lowered
}

func BenchmarkTCOLoop(b *testing.B) {
	setup := `
anno sum_to [Int Int] Int
defn sum_to [n acc]
    if (n.<= 0)
        acc
        sum_to (n.- 1) (acc.+ n)
`
	env := setupBenchEnv(b, setup)
	expr := compileBenchExpr(b, env, `sum_to 1000 0`)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EvalExpanded(expr, env, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkJsonStringify(b *testing.B) {
	setup := `
import core/json

derive [Eq json/ToJson json/FromJson]
    struct Health {:ok Bool :service Str :total Int}

def sample (Health {:ok true :service "sero-todos" :total 0})
`
	env := setupBenchEnv(b, setup)
	expr := compileBenchExpr(b, env, `sample.to_json`)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EvalExpanded(expr, env, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkJsonDecode(b *testing.B) {
	setup := `
import core/json
import core/json [DecodeError decode_bytes]

derive [Eq json/ToJson json/FromJson]
    struct Health {:ok Bool :service Str :total Int}

def payload ("{\"ok\":true,\"service\":\"sero-todos\",\"total\":0}".to_bytes)

anno decode_health [Bytes] (Result Health DecodeError)
defn decode_health [bs]
    decode_bytes bs
`
	env := setupBenchEnv(b, setup)
	expr := compileBenchExpr(b, env, `decode_health payload`)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EvalExpanded(expr, env, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHTTPHeaders(b *testing.B) {
	setup := `
import core/http [Headers]

anno build_and_read [] (Option Str)
defn build_and_read []
    def h
        -> (Headers.empty)
            .set "Content-Type" "application/json"
            .add "X-Trace" "abc"
            .add "x-trace" "def"
    h.get "content-type"
`
	env := setupBenchEnv(b, setup)
	expr := compileBenchExpr(b, env, `build_and_read`)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EvalExpanded(expr, env, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func startBenchHTTPServer(b *testing.B) (baseURL string, stop func()) {
	b.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	addr := ln.Addr().String()

	code := fmt.Sprintf(`
import core/http [Request Response ServerConfig serve_listener]
import core/json
import core/net [TcpListener]

derive [json/ToJson]
    struct Health {:ok Bool :service Str :total Int}

def app_css ("body { font-family: sans-serif; margin: 2rem; }".to_bytes)
def health_payload (Health {:ok true :service "sero-bench" :total 0})

anno handler [Request] Response
defn handler [req]
    match (req :path)
        "/health"
            Response.bytes 200 "application/json" ((health_payload.to_json).to_bytes)
        "/style.css"
            Response.bytes 200 "text/css; charset=utf-8" app_css
        _
            Response.text 404 "not found"

serve_listener bench_ln (ServerConfig.new %q) handler
`, addr)

	env := ast.NewEnvironment()
	if _, err := LoadBuiltins(env); err != nil {
		_ = ln.Close()
		b.Fatal(err)
	}
	if err := LoadCorePrelude(env); err != nil {
		_ = ln.Close()
		b.Fatal(err)
	}
	// Inject TcpListener wrapping ln so we know the exact bound address before serving.
	netMod, err := LoadModule("core/net")
	if err != nil {
		_ = ln.Close()
		b.Fatal(err)
	}
	var lnDef *ast.NominalDef
	switch exp := netMod.Exports["TcpListener"].(type) {
	case *ast.NominalDef:
		lnDef = exp
	case *ast.NominalType:
		lnDef = exp.Def
	}
	if lnDef == nil {
		_ = ln.Close()
		b.Fatal("core/net TcpListener export not found")
	}
	lnHandle := ast.NewHandleValue("TcpListener", &netListenerHandle{ln: ln})
	lnVal, err := lnDef.ConstructInferred(lnHandle, nil)
	if err != nil {
		_ = ln.Close()
		b.Fatal(err)
	}
	if _, err := env.Set("bench_ln", lnVal); err != nil {
		_ = ln.Close()
		b.Fatal(err)
	}

	p := parser.NewParser(code)
	p.Parse()
	if len(p.Errors) > 0 {
		_ = ln.Close()
		b.Fatalf("parse error: %s", p.Errors[0].String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	tc := NewTaskCtx(ctx)
	done := make(chan error, 1)
	go func() {
		defer tc.Release()
		_, evalErr := EvalScriptWithTaskCtx(p.Program, env, tc)
		done <- evalErr
	}()

	// Wait until the server accepts a health request.
	baseURL = "http://" + addr
	warmClient := &http.Client{}
	for i := 0; i < 200; i++ {
		resp, reqErr := warmClient.Get(baseURL + "/health")
		if reqErr == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		select {
		case evalErr := <-done:
			cancel()
			b.Fatalf("bench server exited early: %v", evalErr)
		default:
		}
	}

	return baseURL, func() {
		cancel()
		<-done
	}
}

func newBenchHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns = 256
	tr.MaxIdleConnsPerHost = 256
	return &http.Client{Transport: tr}
}

func BenchmarkHTTPHealthParallel(b *testing.B) {
	baseURL, stop := startBenchHTTPServer(b)
	defer stop()

	client := newBenchHTTPClient()
	defer client.CloseIdleConnections()
	target := baseURL + "/health"

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			resp, err := client.Get(target)
			if err != nil {
				b.Error(err)
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				b.Errorf("unexpected status %d", resp.StatusCode)
				return
			}
		}
	})
}

func BenchmarkHTTPStaticCSSParallel(b *testing.B) {
	baseURL, stop := startBenchHTTPServer(b)
	defer stop()

	client := newBenchHTTPClient()
	defer client.CloseIdleConnections()
	target := baseURL + "/style.css"

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			resp, err := client.Get(target)
			if err != nil {
				b.Error(err)
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				b.Errorf("unexpected status %d", resp.StatusCode)
				return
			}
		}
	})
}
