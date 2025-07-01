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
	env := ast.NewEnvironment()
	env.Set("defn", module.Exports["defn"])
	env.Set("cond", module.Exports["cond"])
	evaluator.LoadBuiltins(env)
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
