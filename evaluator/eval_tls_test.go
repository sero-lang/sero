package evaluator

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func generateTestCertPEM(t *testing.T) (certPEM, keyPEM []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:              []string{"localhost"},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}

func TestCoreTLSEchoAndWrapClient(t *testing.T) {
	certPEM, keyPEM := generateTestCertPEM(t)

	WithIsolatedModules(func() {
		env := setupTestEnv(t)
		_, err := env.Set("test_cert_pem", ast.NewBytesOwned(certPEM))
		require.NoError(t, err)
		_, err = env.Set("test_key_pem", ast.NewBytesOwned(keyPEM))
		require.NoError(t, err)

		code := `
import core [try]
import core/conc [scope spawn ensure]
import core/io [IoError read_all write_all]
import core/net [dial]
import core/tls [TlsClientConfig TlsServerConfig listen wrap_client]
import core/tls tls

def srv_cfg (TlsServerConfig {:cert_pem test_cert_pem :key_pem test_key_pem})
def cli_cfg (TlsClientConfig {:server_name "localhost" :ca_pem (Some test_cert_pem) :insecure_skip_verify false})

def roundtrip
    scope
        try [ln (listen "127.0.0.1:0" srv_cfg)]
            ensure (do (def _ (ln.close)) Nil)
                def addr (ln.addr)
                def srv1
                    spawn
                        try [c (ln.accept)]
                            ensure (do (def _ (c.close)) Nil)
                                try [msg (c.read 1024)
                                     _   (write_all c msg)]
                                    Ok Nil
                try [c1 (tls/dial addr cli_cfg)]
                    ensure (do (def _ (c1.close)) Nil)
                        try [_  (write_all c1 ("hello-tls".to_bytes))
                             r1 (read_all c1 1024)]
                            def _ (srv1.await)
                            def srv2
                                spawn
                                    try [c (ln.accept)]
                                        ensure (do (def _ (c.close)) Nil)
                                            try [msg (c.read 1024)
                                                 _   (write_all c msg)]
                                                Ok Nil
                            try [raw (dial addr)
                                 c2  (wrap_client raw cli_cfg)]
                                ensure (do (def _ (c2.close)) Nil)
                                    try [_  (write_all c2 ("wrapped-tls".to_bytes))
                                         r2 (read_all c2 1024)]
                                        def _ (srv2.await)
                                        Ok [(r1.to_utf8_lossy) (r2.to_utf8_lossy)]

def invalid_ca
    match (tls/dial "127.0.0.1:1" (TlsClientConfig {:server_name "localhost" :ca_pem (Some ("not-a-pem".to_bytes)) :insecure_skip_verify false}))
        (Error e)
            (e.message).includes? "invalid CA"
        (Ok _)
            false

[roundtrip invalid_ca]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `[ (Ok [ hello-tls wrapped-tls ]) true ]`, val.String())
	})
}
