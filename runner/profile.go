package runner

import (
	"fmt"
	"io"
	"net"
	"net/http"
	httppprof "net/http/pprof"
	"os"
	"runtime"
	"runtime/pprof"
	"sync"
)

type profileConfig struct {
	cpuProfile string
	memProfile string
	pprofAddr  string
}

func startProfiling(cfg profileConfig, stderr io.Writer) (func(), error) {
	var (
		cpuFile  *os.File
		pprofSrv *http.Server
		once     sync.Once
	)

	if cfg.cpuProfile != "" {
		f, err := os.Create(cfg.cpuProfile)
		if err != nil {
			return nil, fmt.Errorf("cannot create CPU profile %q: %w", cfg.cpuProfile, err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("cannot start CPU profile: %w", err)
		}
		cpuFile = f
	}

	if cfg.pprofAddr != "" {
		ln, err := net.Listen("tcp", cfg.pprofAddr)
		if err != nil {
			if cpuFile != nil {
				pprof.StopCPUProfile()
				_ = cpuFile.Close()
			}
			return nil, fmt.Errorf("cannot listen on pprof address %q: %w", cfg.pprofAddr, err)
		}
		mux := http.NewServeMux()
		mux.HandleFunc("/debug/pprof/", httppprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", httppprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", httppprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", httppprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", httppprof.Trace)
		pprofSrv = &http.Server{Handler: mux}
		fmt.Fprintf(stderr, "pprof listening on http://%s/debug/pprof/\n", ln.Addr().String())
		go func() {
			_ = pprofSrv.Serve(ln)
		}()
	}

	stop := func() {
		once.Do(func() {
			if cpuFile != nil {
				pprof.StopCPUProfile()
				if err := cpuFile.Close(); err != nil {
					fmt.Fprintf(stderr, "error closing CPU profile %q: %v\n", cfg.cpuProfile, err)
				}
			}
			if cfg.memProfile != "" {
				f, err := os.Create(cfg.memProfile)
				if err != nil {
					fmt.Fprintf(stderr, "cannot create memory profile %q: %v\n", cfg.memProfile, err)
				} else {
					runtime.GC()
					if err := pprof.WriteHeapProfile(f); err != nil {
						fmt.Fprintf(stderr, "cannot write memory profile %q: %v\n", cfg.memProfile, err)
					}
					if err := f.Close(); err != nil {
						fmt.Fprintf(stderr, "error closing memory profile %q: %v\n", cfg.memProfile, err)
					}
				}
			}
			if pprofSrv != nil {
				_ = pprofSrv.Close()
			}
		})
	}
	return stop, nil
}
