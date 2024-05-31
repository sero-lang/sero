package repl

import (
	"bufio"
	"fmt"
	"io"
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

	env := ast.NewEnvironment()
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
		evaluated := evaluator.Eval(p.Program, env)
		if evaluated != nil {
			io.WriteString(out, evaluated.String())
			io.WriteString(out, "\n")

		}
	}
}
