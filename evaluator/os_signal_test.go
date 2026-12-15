package evaluator

import (
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreOSSignals(t *testing.T) {
	t.Run("delivers subscribed signals via Chan and stops listener on close", func(t *testing.T) {
		var (
			mu         sync.Mutex
			registered []os.Signal
			targetCh   chan<- os.Signal
			stopped    = make(chan struct{})
		)

		ctx := ProcessContext{
			SubscribeSignals: func(sigs []os.Signal, ch chan<- os.Signal) func() {
				mu.Lock()
				registered = append([]os.Signal(nil), sigs...)
				targetCh = ch
				mu.Unlock()
				go func() {
					// Deliver SigInt then SigTerm once subscribed.
					ch <- os.Interrupt
					ch <- syscall.SIGTERM
				}()
				return func() {
					close(stopped)
				}
			},
		}

		WithIsolatedModules(func() {
			WithProcessContext(ctx, func() {
				env := setupTestEnv(t)
				code := `
import core/conc [scope ensure select]
import core/os [Signal SigInt SigTerm on_signal]

let res
    scope
        let sigs (on_signal [SigInt SigTerm SigInt])
        ensure (sigs.close)
            let first
                select
                    (recv sigs s)
                        s
                    (after 1000)
                        None
            let second
                select
                    (recv sigs s)
                        s
                    (after 1000)
                        None
            Ok [first second]
res
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "(Ok [ (Some SigInt) (Some SigTerm) ])", val.String())
			})
		})

		mu.Lock()
		assert.Equal(t, []os.Signal{os.Interrupt, syscall.SIGTERM}, registered)
		assert.NotNil(t, targetCh)
		mu.Unlock()

		select {
		case <-stopped:
		case <-time.After(2 * time.Second):
			t.Fatal("expected signal listener stop callback to be invoked after Chan.close")
		}
	})
}
