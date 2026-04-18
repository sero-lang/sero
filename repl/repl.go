package repl

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/evaluator"
	"github.com/sero-lang/lm/parser"
)

const PROMPT = ">>> "

func printParserError(out io.Writer, errors []*parser.ParserError) {
	for _, err := range errors {
		io.WriteString(out, err.String())
	}
}

func Start() {
	out := os.Stdout
	scanner := bufio.NewScanner(bufio.NewReader(os.Stdin))

	module, err := evaluator.LoadModule("core")
	if err != nil {
		log.Fatal("enable to load core module %w", err)
	}
	log.Println(module.Exports)

	// Load core/types module for exec types
	typesModule, err := evaluator.LoadModule("core/types")
	if err != nil {
		log.Fatal("unable to load core/types module: ", err)
	}

	env := ast.NewEnvironment()
	env.Set("cond", module.Exports["cond"])
	// Auto-import $ (sh) macro
	if dollar, ok := module.Exports["$"]; ok {
		env.Set("$", dollar)
	}
	// Auto-import type functions from core/types.x
	if maybe, ok := module.Exports["Maybe"]; ok {
		env.Set("Maybe", maybe)
	}
	if result, ok := module.Exports["Result"]; ok {
		env.Set("Result", result)
	}
	// Auto-import exec types from core/types/exec.x
	execTypes := []string{"ExecConfig", "ExecResult", "StdOut", "StdErr", "ExitCode", "ExecErr"}
	for _, typeName := range execTypes {
		if t, ok := typesModule.Exports[typeName]; ok {
			env.Set(typeName, t)
		}
	}
	if _, err := evaluator.LoadBuiltins(env); err != nil {
		log.Fatal("failed to load builtins: ", err)
	}
	for {
		fmt.Fprintf(out, PROMPT)
		scanned := scanner.Scan()
		if !scanned {
			return
		}

		line := scanner.Text()
		p := parser.NewParser(line)
		p.Parse()
		if len(p.Errors) != 0 {
			printParserError(out, p.Errors)
			continue
		}
		evaluated, err := evaluator.Eval(p.Program, env, module)
		if err != nil {
			io.WriteString(out, err.Error())
			io.WriteString(out, "\n")
			continue
		}

		if evaluated == nil {
			io.WriteString(out, "nil\n")
			continue
		}

		switch t := evaluated.(type) {
		case *ast.String:
			io.WriteString(out, fmt.Sprintf("\"%s\"", t.String()))
		default:
			io.WriteString(out, t.String())
		}
		io.WriteString(out, "\n")
	}
}
