// Lisp AST is combination of List, Symbol, Values. End of it. Lisp is a different language!
// Do not try to make it look like other langauges.
// How come macroexpand1 doesn't recurse
// there are 2 types of macro expanion
//   - 1. by eval during execution
//   - 2. by calling macroexpand form, it returns the expanded form but does not eval the final form

package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
	"github.com/sero-lang/lm/typechecker"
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
//  2. Static type checking (typechecker.Checker on an isolated TypeEnv snapshot)
//  3. Lean runtime evaluation (evalRuntime)
func Eval(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	expanded, err := MacroExpand(node, env, module)
	if err != nil {
		return nil, err
	}
	typeEnv := typechecker.FromEnv(env)
	if _, err := typechecker.New(LoadModule).Check(expanded, typeEnv); err != nil {
		return nil, err
	}
	return evalRuntime(expanded, env, module)
}

// EvalExpanded executes an AST node that has already passed macro expansion and static checking.
func EvalExpanded(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	return evalRuntime(node, env, module)
}

// evalRuntime evaluates a single already-expanded, type-checked AST node in Phase 3.
// Non-list nodes self-evaluate (resolving symbols, vectors, and struct literals);
// lists dispatch special forms by head symbol (keep in sync with typechecker.Checker.Check
// and macroExpandRec) and forward all other lists to applyForm.
func evalRuntime(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			return evalSymbol(n, env)
		case *ast.Vector:
			return evalVector(n, env)
		case *ast.Struct:
			return evalStruct(n, env, module)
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
		case "alias":
			return evalAlias(first, rest, env, module)
		case "unwrap":
			return evalUnwrap(first, rest, env)
		case "anno":
			return evalAnno(first, rest, env)
		case "protocol":
			return evalProtocol(first, rest, env, module)
		case "impl":
			return evalImpl(first, rest, env, module)
		case "import":
			return evalImport(rest, env)
		case "do":
			return evalDo(rest, env, module)
		case "quote":
			return ast.Car(rest), nil
		case "`":
			syntaxQuote := evalSyntaxQuote(ast.Car(rest), env)
			return evalRuntime(syntaxQuote, env, module)
		case "let":
			return evalLet(rest, env, module)
		case ".":
			return evalDot(form, first, rest, env, module)
		case "fn":
			return evalFn(form, first, rest, env)
		case "defn":
			return evalDefn(first, rest, env, module)
		case "if":
			return evalIf(rest, env)
		case "list":
			return evalList(rest, env)
		case "defmacro":
			return evalDefMacro(form, env, module)
		case "match":
			return evalMatch(rest, env)
		case "eval":
			arg := ast.Car(rest)
			evaledArg, err := evalRuntime(arg, env, nil)
			if err != nil {
				return nil, err
			}
			return Eval(evaledArg, env, nil)
		}
	}
	isBareIndent := form.Token.Type == tokens.INDENT && len(rest.Value) == 0
	return applyForm(first, rest, env, module, isBareIndent)
}

func evalDo(l *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	var val ast.Node
	for _, exp := range l.Value {
		evaluated, err := evalRuntime(exp, env, module)
		if err != nil {
			return nil, err
		}
		val = evaluated
	}
	return val, nil
}

func evalSymbol(sym *ast.Symbol, env *ast.Environment) (ast.Node, error) {
	val, ok := env.Get(sym.Value)
	if !ok {
		return nil, &EvalError{Token: sym.Token, ErrorMsg: fmt.Sprintf("Undeclared symbol %s", sym.Value)}
	}
	return val, nil
}

func isTruthy(val ast.Node) bool {
	switch val.(type) {
	case *ast.Boolean:
		boolValue := val.(*ast.Boolean)
		return boolValue.Value
	case *ast.Nil:
		return false
	default:
		return true
	}
}

func evalIf(l *ast.List, env *ast.Environment) (ast.Node, error) {
	predicate := ast.Car(l)
	trueClause := ast.Car(ast.Cdr(l))
	var falseClause ast.Node
	if len(l.Value) >= 3 {
		falseClause = ast.Car(ast.Cdr(ast.Cdr(l)))
	}
	val, err := evalRuntime(predicate, env, nil)
	if err != nil {
		return nil, err
	}
	if isTruthy(val) {
		return evalRuntime(trueClause, env, nil)
	}
	if falseClause != nil {
		return evalRuntime(falseClause, env, nil)
	}
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}

func evalLet(node *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	symbol := ast.Car(node)
	value, err := evalRuntime(ast.Car(ast.Cdr(node)), env, nil)
	if err != nil {
		return nil, err
	}
	// Preserve concrete static FnType / NominalType / VecType inferred in Phase 2 on closure,
	// erased generic nominal values, or vectors stored in let bindings (e.g. across REPL lines).
	if sym, ok := symbol.(*ast.Symbol); ok && sym.Type != nil && !ast.ContainsTypeVar(sym.Type) {
		switch v := value.(type) {
		case *ast.Fn:
			if ft, isFnT := sym.Type.(*ast.FnType); isFnT && (v.Type == nil || ast.ContainsTypeVar(v.Type)) {
				cp := *v
				cp.Type = ft
				value = &cp
			}
		case *ast.BoundMethod:
			if ft, isFnT := sym.Type.(*ast.FnType); isFnT {
				cp := *v
				cp.Type = ft
				value = &cp
			}
		case *ast.NominalValue:
			if nt, isNT := sym.Type.(*ast.NominalType); isNT && v.Type == nil && nt.Def == v.Def {
				cp := *v
				cp.Type = nt
				value = &cp
			}
		case *ast.Vector:
			if vt, isVecT := sym.Type.(*ast.VecType); isVecT && (v.Type == nil || v.Type == ast.AVecType || ast.ContainsTypeVar(v.Type)) {
				cp := *v
				cp.Type = vt
				value = &cp
			}
		}
	}
	if _, err := env.Set(symbol.TokenLiteral(), value); err != nil {
		return nil, &EvalError{Token: symbol.GetToken(), ErrorMsg: err.Error()}
	}

	// only register top level defs
	if module != nil {
		module.Exports[symbol.TokenLiteral()] = value
	}
	// if token literal does not start with _ add it to exports
	return value, nil
}

func evalParams(params *ast.List, env *ast.Environment) (*ast.List, error) {
	evaledParams := &ast.List{
		Value: make([]ast.Node, 0, len(params.Value)),
		Type:  ast.AListType,
	}
	for _, toEvalVal := range params.Value {
		val, err := evalRuntime(toEvalVal, env, nil)
		if err != nil {
			return nil, err
		}
		evaledParams.Value = append(evaledParams.Value, val)
	}
	return evaledParams, nil
}

func evalList(l *ast.List, env *ast.Environment) (ast.Node, error) {
	list := &ast.List{
		Value: make([]ast.Node, 0, len(l.Value)),
		Type:  ast.AListType,
	}
	for _, node := range l.Value {
		val, err := evalRuntime(node, env, nil)
		if err != nil {
			return nil, err
		}
		list.Value = append(list.Value, val)
	}
	return list, nil
}

func evalVector(v *ast.Vector, env *ast.Environment) (ast.Node, error) {
	vector := &ast.Vector{
		Token: v.Token,
		Value: make([]ast.Node, 0, len(v.Value)),
		Type:  v.Type,
	}
	if vector.Type == nil {
		vector.Type = ast.AVecType
	}

	for _, node := range v.Value {
		val, err := evalRuntime(node, env, nil)
		if err != nil {
			return nil, err
		}
		vector.Value = append(vector.Value, val)
	}

	return vector, nil
}

func evalStruct(node *ast.Struct, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	entries := make(map[string]*ast.StructField, len(node.Entries))
	for k, kv := range node.Entries {
		evaluatedVal, err := evalRuntime(kv.Value, env, module)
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
