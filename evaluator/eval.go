// Lisp AST is combination of List, Symbol, Values. End of it. Lisp is a different language!
// Do not try to make it look like other langauges.
// How come macroexpand1 doesn't recurse
// there are 2 types of macro expanion
//   - 1. by eval during execution
//   - 2. by calling macroexpand form, it returns the expanded form but does not eval the final form

package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

type EvalError struct {
	//FilePath string
	Token    *tokens.Token
	ErrorMsg string
}

func (p *EvalError) Error() string {
	if p.Token != nil {
		return fmt.Sprintf("Eval: %d:%d: %s\n", p.Token.Line, p.Token.Col, p.ErrorMsg)
	}
	return fmt.Sprintf("Eval: %s\n", p.ErrorMsg)
}

// Eval runs the full 3-phase pipeline on node:
//  1. Macro expansion (MacroExpand)
//  2. Static type checking and AST lowering (typechecker.Checker on an isolated TypeEnv snapshot)
//  3. Lean runtime evaluation (evalRuntime)
func Eval(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	return EvalWithTaskCtx(node, env, module, nil)
}

// EvalExpanded executes an AST node that has already passed macro expansion and Phase 2 checking/lowering.
func EvalExpanded(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	return evalRuntime(node, env, module, nil, false)
}

// evalRuntime evaluates a single already-expanded, type-checked, lowered AST node in Phase 3.
// Non-list nodes self-evaluate (resolving symbols, resolved refs, partial exprs, vectors, and struct literals);
// lists dispatch special forms by head symbol (keep in sync with typechecker.Checker.Check
// and macroExpandRec) and forward all other lists to applyForm.
// When tail is true, calls to user functions may return a *tailCall bounce to applyFn's trampoline.
func evalRuntime(node ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx, tail bool) (ast.Node, error) {
	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			return evalSymbol(n, env)
		case *ast.ResolvedRef:
			return evalResolvedRef(n, env)
		case *ast.PartialExpr:
			return evalPartialExpr(n, env, module, tc)
		case *ast.DictExpr:
			return evalDictExpr(n, env, tc)
		case *ast.DictMethodExpr:
			return evalDictMethodExpr(n, env, tc)
		case *ast.BoundArgsExpr:
			return evalBoundArgsExpr(n, env, module, tc)
		case *ast.Vector:
			return evalVector(n, env, tc)
		case *ast.Struct:
			return evalStruct(n, env, module, tc)
		default:
			return n, nil
		}
	}

	if len(form.Value) == 0 {
		return form, nil
	}

	first := form.Value[0]
	args := form.Value[1:]
	if _, isQuote := first.(*ast.Quote); isQuote {
		if len(args) == 0 {
			return nil, nil
		}
		return args[0], nil
	}
	if sym, isSym := first.(*ast.Symbol); isSym {
		switch sym.TokenLiteral() {
		case "struct":
			return evalStructDef(first, &ast.List{Value: args, Type: ast.AListType}, env, module)
		case "type":
			return evalType(first, &ast.List{Value: args, Type: ast.AListType}, env, module)
		case "enum":
			return evalEnum(first, &ast.List{Value: args, Type: ast.AListType}, env, module)
		case "alias":
			return evalAlias(first, &ast.List{Value: args, Type: ast.AListType}, env, module)
		case "unwrap":
			return evalUnwrap(first, args, env, tc)
		case "anno":
			return evalAnno(first, &ast.List{Value: args, Type: ast.AListType}, env)
		case "protocol":
			return evalProtocol(first, &ast.List{Value: args, Type: ast.AListType}, env, module)
		case "impl":
			return evalImpl(first, &ast.List{Value: args, Type: ast.AListType}, env, module)
		case "import":
			return evalImport(&ast.List{Value: args, Type: ast.AListType}, env, module)
		case "do":
			return evalDo(args, env, module, tc, tail)
		case "doc":
			return evalDoc(first, args, env)
		case "quote":
			if len(args) == 0 {
				return nil, nil
			}
			return args[0], nil
		case "`":
			var target ast.Node
			if len(args) > 0 {
				target = args[0]
			}
			syntaxQuote := evalSyntaxQuote(target, env)
			return evalRuntime(syntaxQuote, env, module, tc, false)
		case "def":
			return evalDef(args, env, module, tc)
		case "let":
			return evalLet(first, args, env, tc, tail)
		case ".":
			return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "internal error: unlowered '.' selector reached Phase 3"}
		case "fn":
			return evalFn(form, first, &ast.List{Value: args, Type: ast.AListType}, env)
		case "defn":
			return evalDefn(first, &ast.List{Value: args, Type: ast.AListType}, env, module)
		case "if":
			return evalIf(args, env, tc, tail)
		case "list":
			return evalList(args, env, tc)
		case "defmacro":
			return evalDefMacro(form, env, module)
		case "match":
			return evalMatch(args, env, tc, tail)
		}
	}
	isBareIndent := form.Token.Type == tokens.INDENT && len(args) == 0
	return applyForm(first, args, env, module, isBareIndent, tc, tail)
}

func evalDo(exprs []ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx, tail bool) (ast.Node, error) {
	var val ast.Node
	last := len(exprs) - 1
	for i, exp := range exprs {
		evaluated, err := evalRuntime(exp, env, module, tc, tail && i == last)
		if err != nil {
			return nil, err
		}
		val = evaluated
	}
	return val, nil
}

func evalSymbol(sym *ast.Symbol, env *ast.Environment) (ast.Node, error) {
	val, ok, err := resolveRuntimeNamed(sym, env)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &EvalError{Token: sym.Token, ErrorMsg: fmt.Sprintf("Undeclared symbol %s", sym.Value)}
	}
	return val, nil
}

func evalIf(args []ast.Node, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	var predicate, trueClause, falseClause ast.Node
	if len(args) >= 1 {
		predicate = args[0]
	}
	if len(args) >= 2 {
		trueClause = args[1]
	}
	if len(args) >= 3 {
		falseClause = args[2]
	}
	val, err := evalRuntime(predicate, env, nil, tc, false)
	if err != nil {
		return nil, err
	}
	b, ok := val.(*ast.Boolean)
	if !ok {
		return nil, &EvalError{Token: predicate.GetToken(), ErrorMsg: fmt.Sprintf("if condition must be Bool, got %s", ast.DescribeValueType(val))}
	}
	if b.Value {
		return evalRuntime(trueClause, env, nil, tc, tail)
	}
	if falseClause != nil {
		return evalRuntime(falseClause, env, nil, tc, tail)
	}
	return ast.NilValue(), nil
}

func evalParams(params []ast.Node, env *ast.Environment, tc *TaskCtx) ([]ast.Node, error) {
	if len(params) == 0 {
		return nil, nil
	}
	evaled := make([]ast.Node, len(params))
	for i, toEvalVal := range params {
		val, err := evalRuntime(toEvalVal, env, nil, tc, false)
		if err != nil {
			return nil, err
		}
		evaled[i] = val
	}
	return evaled, nil
}

func evalList(args []ast.Node, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	items := make([]ast.Node, len(args))
	for i, node := range args {
		val, err := evalRuntime(node, env, nil, tc, false)
		if err != nil {
			return nil, err
		}
		items[i] = val
	}
	return &ast.List{
		Value: items,
		Type:  ast.AListType,
	}, nil
}

func evalVector(v *ast.Vector, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	vector := &ast.Vector{
		Token: v.Token,
		Value: make([]ast.Node, 0, len(v.Value)),
		Type:  v.Type,
	}
	if vector.Type == nil {
		vector.Type = ast.AVecType
	}

	for _, node := range v.Value {
		val, err := evalRuntime(node, env, nil, tc, false)
		if err != nil {
			return nil, err
		}
		vector.Value = append(vector.Value, val)
	}

	return vector, nil
}

func evalStruct(node *ast.Struct, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	entries := make(map[string]*ast.StructField, len(node.Entries))
	for k, kv := range node.Entries {
		evaluatedVal, err := evalRuntime(kv.Value, env, module, tc, false)
		if err != nil {
			return nil, err
		}
		entries[k] = &ast.StructField{Key: kv.Key, Value: evaluatedVal}
	}
	t := node.Type
	if t == nil {
		t = ast.AAnyStructType
	}
	return &ast.Struct{
		Token:   node.Token,
		Entries: entries,
		Type:    t,
	}, nil
}
