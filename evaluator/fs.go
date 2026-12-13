package evaluator

import (
	"fmt"
	"os"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/fs", preloadCoreFS)
}

func preloadCoreFS(modEnv *ast.Environment) error {
	modEnv.Set("__fs_read_file", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__fs_read_file"},
		EvalFn: fsReadFileBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: fsReadResponseType(),
		},
	})
	modEnv.Set("__fs_exists", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__fs_exists"},
		EvalFn: fsExistsBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: ast.ABoolType,
		},
	})
	return nil
}

func fsReadResponseType() *ast.StructType {
	return &ast.StructType{
		Token: &tokens.Token{Literal: "Struct"},
		Entries: map[string]*ast.FieldType{
			":ok":      kwField(":ok", ast.ABoolType),
			":content": kwField(":content", ast.AStrType),
			":err":     kwField(":err", ast.AStrType),
		},
	}
}

func fsReadFileBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	pathNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("fs.read_file: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	data, err := os.ReadFile(pathNode.Value)
	if err != nil {
		return fsReadResult(false, "", err.Error()), nil
	}
	return fsReadResult(true, string(data), ""), nil
}

func kwNode(name string) *ast.Keyword {
	return &ast.Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: name},
		Value: name,
		Type:  ast.AKeywordType,
	}
}

func fsReadResult(ok bool, content, errMsg string) *ast.Struct {
	return &ast.Struct{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*ast.StructField{
			":ok":      {Key: kwNode(":ok"), Value: boolNode(ok)},
			":content": {Key: kwNode(":content"), Value: strNode(content)},
			":err":     {Key: kwNode(":err"), Value: strNode(errMsg)},
		},
		Type: fsReadResponseType(),
	}
}

func fsExistsBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	pathNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("fs.exists?: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	_, err := os.Stat(pathNode.Value)
	return boolNode(err == nil), nil
}
