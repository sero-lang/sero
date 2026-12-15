package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreHTTPPanicIsolationAndHTTPS(t *testing.T) {
	certPEM, keyPEM := generateTestCertPEM(t)

	WithIsolatedModules(func() {
		env := setupTestEnv(t)
		_, err := env.Set("test_cert_pem", ast.NewBytesOwned(certPEM))
		require.NoError(t, err)
		_, err = env.Set("test_key_pem", ast.NewBytesOwned(keyPEM))
		require.NoError(t, err)
		_, err = env.Set("crash_now", &ast.BuiltIn{
			Token: &tokens.Token{Type: "builtin", Literal: "crash_now"},
			EvalFn: func(_ *ast.List) (ast.Node, error) {
				panic("synthetic handler crash")
			},
			Type: &ast.FnType{
				Args:       nil,
				ReturnType: ast.ANilType,
			},
		})
		require.NoError(t, err)

		code := `
import core [format try]
import core/conc [scope spawn atom Atom]
import core/http [
    Request Response ServerConfig
    Client ClientConfig ClientRequest
    serve_listener
]
import core/net [listen]
import core/tls [TlsClientConfig TlsServerConfig]

anno empty_errs [] (Vec Str)
defn empty_errs []
    []

def errs (atom (empty_errs))
def srv_tls (TlsServerConfig {:cert_pem test_cert_pem :key_pem test_key_pem})
def cli_tls (TlsClientConfig {:server_name "localhost" :ca_pem (Some test_cert_pem) :insecure_skip_verify false})

def res
    scope [s]
        try [ln ((listen "127.0.0.1:0").map_err (fn [e] (e.message)))]
            def addr (ln.addr)
            def base (format "https://{}" addr)
            def cfg
                (((ServerConfig.new addr) :tls (Some srv_tls))
                    :on_error (Some (fn [msg] (do (def _ (errs.swap (fn [xs] (xs.conj msg)))) Nil))))
            anno handler [Request] Response
            defn handler [req]
                match (req :path)
                    "/panic"
                        (crash_now)
                        Response.text 200 "unreachable"
                    _
                        Response.text 200 "healthy"
            def _
                spawn
                    (serve_listener ln cfg handler).map_err (fn [e] (e.message))

            def cli_cfg ((ClientConfig.default) :tls (Some cli_tls))
            try [client ((Client.new cli_cfg).map_err (fn [e] (e.message)))
                 r_panic ((client.send (ClientRequest.get (format "{}/panic" base))).map_err (fn [e] (e.message)))
                 _       ((r_panic.close).map_err (fn [e] (e.message)))
                 r_ok    ((client.send (ClientRequest.get (format "{}/ok" base))).map_err (fn [e] (e.message)))
                 b_ok    ((r_ok.body_str 1024).map_err (fn [e] (e.message)))]
                s.cancel
                def logged (errs.deref)
                def first_err ((logged.first).unwrap_or "")
                Ok [(r_panic :status) (r_ok :status) b_ok (logged.count) (first_err.includes? "synthetic handler crash")]
res
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `(Ok [ 500 200 healthy 1 true ])`, val.String())
	})
}
