package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/parser", preloadCoreParser)
}

func preloadCoreParser(modEnv *ast.Environment) error {
	modEnv.Set("__parser_parse", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__parser_parse"},
		EvalFn: parserParseBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: parserParseResponseType(),
		},
	})
	return nil
}

func parserParseResponseType() *ast.StructType {
	return &ast.StructType{
		Token: &tokens.Token{Literal: "Struct"},
		Entries: map[string]*ast.FieldType{
			":ok":  kwField(":ok", ast.ABoolType),
			":ast": kwField(":ast", ast.AListType),
			":err": kwField(":err", ast.AStrType),
		},
	}
}

func parserParseBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	srcNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("parser.parse: expected Str, got %s", ast.DescribeValueType(arg))}
	}

	p := parser.NewParser(srcNode.Value)
	p.Parse()
	if len(p.Errors) > 0 {
		var sb strings.Builder
		for _, pe := range p.Errors {
			sb.WriteString(pe.String())
		}
		empty := &ast.List{
			Token: tokens.Token{Type: tokens.LPAREN, Literal: "("},
			Value: []ast.Node{},
			Type:  ast.AListType,
		}
		return parserParseResult(false, empty, strings.TrimRight(sb.String(), "\n")), nil
	}

	if p.Program.Token.Literal == "" {
		p.Program.Token = tokens.Token{Type: tokens.LPAREN, Literal: "(", Line: 1, Col: 1}
	}
	return parserParseResult(true, p.Program, ""), nil
}

func parserParseResult(ok bool, program *ast.List, errMsg string) *ast.Struct {
	return &ast.Struct{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*ast.StructField{
			":ok":  {Key: kwNode(":ok"), Value: boolNode(ok)},
			":ast": {Key: kwNode(":ast"), Value: program},
			":err": {Key: kwNode(":err"), Value: strNode(errMsg)},
		},
		Type: parserParseResponseType(),
	}
}
