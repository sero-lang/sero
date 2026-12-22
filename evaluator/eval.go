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

	first := ast.Car(form)
	rest := ast.Cdr(form)
	if _, isQuote := first.(*ast.Quote); isQuote {
		return ast.Car(rest), nil
	}
	if sym, isSym := first.(*ast.Symbol); isSym {
		switch sym.TokenLiteral() {
		case "struct":
			return evalStructDef(first, rest, env, module)
		case "type":
			return evalType(first, rest, env, module)
		case "enum":
			return evalEnum(first, rest, env, module)
		case "alias":
			return evalAlias(first, rest, env, module)
		case "unwrap":
			return evalUnwrap(first, rest, env, tc)
		case "anno":
			return evalAnno(first, rest, env)
		case "protocol":
			return evalProtocol(first, rest, env, module)
		case "impl":
			return evalImpl(first, rest, env, module)
		case "import":
			return evalImport(rest, env, module)
		case "do":
			return evalDo(rest, env, module, tc, tail)
		case "doc":
			return evalDoc(first, rest, env)
		case "quote":
			return ast.Car(rest), nil
		case "`":
			syntaxQuote := evalSyntaxQuote(ast.Car(rest), env)
			return evalRuntime(syntaxQuote, env, module, tc, false)
		case "def":
			return evalDef(rest, env, module, tc)
		case "let":
			return evalLet(first, rest, env, tc, tail)
		case ".":
			return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "internal error: unlowered '.' selector reached Phase 3"}
		case "fn":
			return evalFn(form, first, rest, env)
		case "defn":
			return evalDefn(first, rest, env, module)
		case "if":
			return evalIf(rest, env, tc, tail)
		case "list":
			return evalList(rest, env, tc)
		case "defmacro":
			return evalDefMacro(form, env, module)
		case "match":
			return evalMatch(rest, env, tc, tail)
		}
	}
	isBareIndent := form.Token.Type == tokens.INDENT && len(rest.Value) == 0
	return applyForm(first, rest, env, module, isBareIndent, tc, tail)
}

func evalDo(l *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx, tail bool) (ast.Node, error) {
	var val ast.Node
	last := len(l.Value) - 1
	for i, exp := range l.Value {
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

func evalIf(l *ast.List, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	predicate := ast.Car(l)
	trueClause := ast.Car(ast.Cdr(l))
	var falseClause ast.Node
	if len(l.Value) >= 3 {
		falseClause = ast.Car(ast.Cdr(ast.Cdr(l)))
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

func evalParams(params *ast.List, env *ast.Environment, tc *TaskCtx) (*ast.List, error) {
	evaledParams := &ast.List{
		Value: make([]ast.Node, 0, len(params.Value)),
		Type:  ast.AListType,
	}
	for _, toEvalVal := range params.Value {
		val, err := evalRuntime(toEvalVal, env, nil, tc, false)
		if err != nil {
			return nil, err
		}
		evaledParams.Value = append(evaledParams.Value, val)
	}
	return evaledParams, nil
}

func evalList(l *ast.List, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	list := &ast.List{
		Value: make([]ast.Node, 0, len(l.Value)),
		Type:  ast.AListType,
	}
	for _, node := range l.Value {
		val, err := evalRuntime(node, env, nil, tc, false)
		if err != nil {
			return nil, err
		}
		list.Value = append(list.Value, val)
	}
	return list, nil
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
