package lsp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
)

// RunCLI executes the `sero lsp` subcommand over stdin/stdout (JSON-RPC 2.0 stdio).
func RunCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lsp", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var stdio bool
	var logPath string
	fs.BoolVar(&stdio, "stdio", true, "communicate over stdin/stdout using LSP JSON-RPC 2.0 framing")
	fs.StringVar(&logPath, "log", "", "write debug logs to file (or set SERO_LSP_LOG)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: sero lsp [--stdio] [--log <file>]")
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Start the Sero Language Server Protocol (LSP) server over stdio.")
		fmt.Fprintln(stderr)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if !stdio {
		fmt.Fprintln(stderr, "sero lsp currently supports only --stdio transport")
		return 2
	}

	if logPath == "" {
		logPath = strings.TrimSpace(os.Getenv("SERO_LSP_LOG"))
	}

	var opts []ServerOption
	if logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintf(stderr, "sero lsp: cannot open log file %q: %v\n", logPath, err)
			return 1
		}
		defer f.Close()
		opts = append(opts, WithLogger(log.New(f, "[sero-lsp] ", log.LstdFlags|log.Lmicroseconds)))
	}

	srv := NewServer(stdin, stdout, opts...)
	return srv.Serve(context.Background())
}
