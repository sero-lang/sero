package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lexer"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// Apply invokes fn with unevaluated argument list params.
// Called externally (e.g. from tests or runtime helpers) for explicit call forms;
// evalRuntime calls applyForm directly with isBareIndent tracking.
func Apply(fn ast.Node, params *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	return applyForm(fn, params, env, module, false, nil, nil, false)
}

// applyForm resolves the head of a non-special-form list and dispatches to
// applyResolved, applyDirectDotCall, or applyTypeConstructor.
// When isBareIndent is true (a single expression on an indented line), 0-arg
// functions and 0-arg partial functions are invoked while other values evaluate to themselves.
func applyForm(fn ast.Node, params *ast.List, env *ast.Environment, module *ast.Module, isBareIndent bool, tc *TaskCtx, res *ast.DotResolutionTable, tail bool) (ast.Node, error) {
	switch el := fn.(type) {
	case *ast.Symbol:
		resolved, ok, err := resolveRuntimeNamed(el, env)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, &EvalError{
				Token:    el.GetToken(),
				ErrorMsg: fmt.Sprintf("Undeclared function %s", el.Value),
			}
		}
		if isBareIndent {
			if fnVal, isFn := resolved.(*ast.Fn); isFn {
				if len(fnVal.NormArgs) == 0 && !fnVal.HasSpread {
					return callFnOrBounce(fnVal, nil, el.GetToken(), env, tc, tail)
				}
			}
			if pfVal, isPF := resolved.(*ast.PartialFn); isPF && pfVal.Type != nil && len(pfVal.Type.Args) == 0 {
				return applyPartialFn(pfVal, nil, el.GetToken(), env, tc, tail)
			}
			if bi, isBI := resolved.(*ast.BuiltIn); isBI {
				if ft, isFT := bi.Type.(*ast.FnType); isFT && len(ft.Args) == 0 {
					return applyBuiltIn(bi, nil, el.GetToken(), env, tc)
				}
			}
			// Bare single-token indented value (including non-0-arg functions) evaluates to itself.
			return resolved, nil
		}
		return applyResolved(resolved, el.GetToken(), params, env, module, tc, res, tail)
	case *ast.List:
		// Dot-selector call head: `u.greet "hi"`, `u.show`, `Printable.show u`, `Int.= 3 4`.
		if _, _, _, isDot := typechecker.IsDotList(el); isDot {
			if isBareIndent {
				if dotRes := res.Get(el); dotRes != nil && dotRes.IsZeroArgPartial {
					return applyDirectDotCall(el, params, env, module, tc, res, tail)
				}
				callee, err := evalRuntime(el, env, module, tc, res, false)
				if err != nil {
					return nil, err
				}
				if pfVal, isPF := callee.(*ast.PartialFn); isPF && pfVal.Type != nil && len(pfVal.Type.Args) == 0 {
					return applyPartialFn(pfVal, nil, el.GetToken(), env, tc, tail)
				}
				if fnVal, isFn := callee.(*ast.Fn); isFn && len(fnVal.NormArgs) == 0 && !fnVal.HasSpread {
					return callFnOrBounce(fnVal, nil, el.GetToken(), env, tc, tail)
				}
				if bi, isBI := callee.(*ast.BuiltIn); isBI {
					if ft, isFT := bi.Type.(*ast.FnType); isFT && len(ft.Args) == 0 {
						return applyBuiltIn(bi, nil, el.GetToken(), env, tc)
					}
				}
				return callee, nil
			}
			return applyDirectDotCall(el, params, env, module, tc, res, tail)
		}
		// Explicit parameterized type constructor application, e.g. `((Box Int) {value 42})`,
		// `((m/Box Int) {value 42})`, or `((Chan Str) 10)`.
		if !isBareIndent && len(el.Value) >= 2 {
			if bound, ok, err := resolveRuntimeNamed(el.Value[0], env); err != nil {
				return nil, err
			} else if ok {
				switch bound.(type) {
				case *ast.NominalDef, *ast.TypeAlias:
					ta, err := typechecker.EvalTypeExpr(nil, el, typechecker.FromEnvDirect(env))
					if err != nil {
						return nil, err
					}
					return applyTypeConstructor(ta, el.GetToken(), params, env, module, tc, res)
				case *ast.ChanType:
					if bound == ast.AChanType {
						var ct *ast.ChanType
						if ta, evalErr := typechecker.EvalTypeExpr(nil, el, typechecker.FromEnvDirect(env)); evalErr == nil {
							ct, _ = ta.(*ast.ChanType)
						}
						if len(params.Value) != 1 {
							return nil, &EvalError{Token: el.GetToken(), ErrorMsg: fmt.Sprintf("Chan: expected 1 argument, got %d", len(params.Value))}
						}
						val, valErr := evalRuntime(ast.Car(params), env, module, tc, res, false)
						if valErr != nil {
							return nil, valErr
						}
						capNode, isNum := val.(*ast.Number)
						if !isNum {
							return nil, &EvalError{Token: el.GetToken(), ErrorMsg: fmt.Sprintf("Chan capacity must be Int, got %s", ast.DescribeValueType(val))}
						}
						return newChanValue(ct, int(capNode.Value), el.GetToken())
					}
				}
			}
		}
		callee, err := evalRuntime(el, env, module, tc, res, isBareIndent && tail)
		if err != nil {
			return nil, err
		}
		if isBareIndent {
			return callee, nil
		}
		return applyResolved(callee, el.GetToken(), params, env, module, tc, res, tail)
	default:
		if isBareIndent {
			return evalRuntime(fn, env, module, tc, res, tail)
		}
		if s, isStruct := fn.(*ast.Struct); isStruct {
			evaluated, err := evalStruct(s, env, module, tc, res)
			if err != nil {
				return nil, err
			}
			return applyResolved(evaluated, fn.GetToken(), params, env, module, tc, res, tail)
		}
		return applyResolved(fn, fn.GetToken(), params, env, module, tc, res, tail)
	}
}

// applyResolved dispatches an already-resolved callee (Macro, Fn, BuiltIn,
// ProtocolFn, PartialFn, Struct/NominalValue field access, or TypeAsserter/NominalDef
// construction) with unevaluated params. Phase 3 assumes Phase 2 validated types.
func applyResolved(callee ast.Node, callTok *tokens.Token, params *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx, res *ast.DotResolutionTable, tail bool) (ast.Node, error) {
	switch el := callee.(type) {
	case *ast.Macro:
		headSym := &ast.Symbol{Token: callTok, Value: el.Name.String(), Type: ast.ASymbolType}
		callForm := ast.Cons(headSym, params)
		if callTok != nil {
			callForm.Token = *callTok
		}
		expanded, err := expandMacroOnce(el, callForm, params, callTok, env)
		if err != nil {
			return nil, err
		}
		return evalRuntime(expanded, env, module, tc, nil, tail)
	case *ast.Fn:
		evaledParams, err := evalParams(params, env, tc, res)
		if err != nil {
			return nil, err
		}
		return callFnOrBounce(el, evaledParams.Value, callTok, env, tc, tail)
	case *ast.BuiltIn:
		evaledParams, err := evalParams(params, env, tc, res)
		if err != nil {
			return nil, err
		}
		return applyBuiltIn(el, evaledParams.Value, callTok, env, tc)
	case *ast.ProtocolFn:
		evaledParams, err := evalParams(params, env, tc, res)
		if err != nil {
			return nil, err
		}
		return applyProtocolFn(el, evaledParams.Value, callTok, env, tc, tail)
	case *ast.PartialFn:
		evaledParams, err := evalParams(params, env, tc, res)
		if err != nil {
			return nil, err
		}
		return applyPartialFn(el, evaledParams.Value, callTok, env, tc, tail)
	case *ast.EnumConstructor:
		evaledParams, err := evalParams(params, env, tc, res)
		if err != nil {
			return nil, err
		}
		if len(evaledParams.Value) != len(el.Variant.Payloads) {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s.%s: expected %d argument(s), got %d", el.Def.Name.Value, el.Variant.Name, len(el.Variant.Payloads), len(evaledParams.Value)),
			}
		}
		return &ast.EnumValue{
			Token:   callTok,
			Def:     el.Def,
			Variant: el.Variant.Name,
			Args:    evaledParams.Value,
		}, nil
	// values evaluates to themselves
	case *ast.Vector:
		return evalRuntime(el, env, nil, tc, res, false)
	case *ast.NominalValue:
		if el.Def.IsStruct {
			if innerStruct, ok := el.Value.(*ast.Struct); ok {
				return applyStructAccess(el, innerStruct, callTok, params, env, module, tc, res)
			}
		}
		if len(params.Value) != 0 {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s is not callable", el.String()),
			}
		}
		return el, nil
	case *ast.Struct:
		return applyStructAccess(el, el, callTok, params, env, module, tc, res)
	case *ast.NominalDef:
		if len(params.Value) == 0 {
			return el, nil
		}
		val, err := evalRuntime(ast.Car(params), env, module, tc, res, false)
		if err != nil {
			return nil, err
		}
		nv, err := el.ConstructInferred(val, callTok)
		if err != nil {
			return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
		}
		return nv, nil
	case *ast.NominalType:
		return applyTypeConstructor(el, callTok, params, env, module, tc, res)
	case *ast.TypeAlias:
		if len(params.Value) == 0 {
			return el, nil
		}
		if len(el.TypeParams) > 0 {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("parameterized alias %s cannot be called as a value constructor", el.Name.Value),
			}
		}
		return applyTypeConstructor(el.Resolved, callTok, params, env, module, tc, res)
	default:
		if typeAsserter, ok := el.(ast.TypeAsserter); ok {
			return applyTypeConstructor(typeAsserter, callTok, params, env, module, tc, res)
		}

		// values evaluate to themselves
		if len(params.Value) != 0 {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s is not callable", el.String()),
			}
		}
		return el, nil
	}
}

// applyStructAccess evaluates `:keyword` field reads (`s :k`) and immutable
// shallow copy-on-update writes (`s :k v`, returning a new struct or nominal
// wrapper without mutating the original).
func applyStructAccess(owner ast.Node, s *ast.Struct, callTok *tokens.Token, params *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx, res *ast.DotResolutionTable) (ast.Node, error) {
	numberOfArgs := len(params.Value)
	if numberOfArgs != 1 && numberOfArgs != 2 {
		return nil, &EvalError{Token: callTok, ErrorMsg: "A struct takes 1 or 2 arguments."}
	}
	arg1, err := evalRuntime(ast.Car(params), env, module, tc, res, false)
	if err != nil {
		return nil, err
	}
	kw, isKW := arg1.(*ast.Keyword)
	if !isKW {
		return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("struct field key must be a Keyword, got %s", ast.DescribeValueType(arg1))}
	}
	fieldName := kw.String()
	keyVal, ok := s.Entries[fieldName]
	if !ok {
		fieldTok := arg1.GetToken()
		if fieldTok == nil || (fieldTok.Line == 0 && fieldTok.Col == 0) {
			fieldTok = callTok
		}
		return nil, &EvalError{Token: fieldTok, ErrorMsg: fmt.Sprintf("field %s does not exist", fieldName)}
	}
	// get
	if numberOfArgs == 1 {
		return keyVal.Value, nil
	}
	// set (immutable shallow copy-on-update returning a new struct/nominal value)
	arg2 := ast.Car(ast.Cdr(params))
	val, err := evalRuntime(arg2, env, module, tc, res, false)
	if err != nil {
		return nil, err
	}
	copiedEntries := make(map[string]*ast.StructField, len(s.Entries))
	for k, entry := range s.Entries {
		if k == fieldName {
			copiedEntries[k] = &ast.StructField{Key: entry.Key, Value: val}
		} else {
			copiedEntries[k] = entry
		}
	}
	updatedStruct := &ast.Struct{
		Token:   s.Token,
		Entries: copiedEntries,
		Type:    s.Type,
	}
	if nv, isNominal := owner.(*ast.NominalValue); isNominal {
		return &ast.NominalValue{
			Token: nv.Token,
			Def:   nv.Def,
			Value: updatedStruct,
			Type:  nv.Type,
		}, nil
	}
	return updatedStruct, nil
}

// applyTypeConstructor constructs a runtime value for a concrete or instantiated
// TypeAsserter (e.g. `User {...}`, `MyInt 1`, `((Err Str) "bad")`). Zero-arg calls
// return the type node itself.
func applyTypeConstructor(ta ast.TypeAsserter, callTok *tokens.Token, params *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx, res *ast.DotResolutionTable) (ast.Node, error) {
	if len(params.Value) == 0 {
		if n, ok := ta.(ast.Node); ok {
			return n, nil
		}
		return ast.NilValue(), nil
	}
	val, err := evalRuntime(ast.Car(params), env, module, tc, res, false)
	if err != nil {
		return nil, err
	}
	if ta == ast.ASymbolType {
		if strVal, ok := val.(*ast.String); ok {
			if !lexer.IsValidSymbol(strVal.Value) {
				return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("Symbol: invalid symbol name %q", strVal.Value)}
			}
			return &ast.Symbol{
				Token: &tokens.Token{Type: tokens.SYMBOL, Literal: strVal.Value},
				Value: strVal.Value,
				Type:  ast.ASymbolType,
			}, nil
		}
	}
	if ta == ast.AKeywordType {
		if strVal, ok := val.(*ast.String); ok {
			name := strings.TrimPrefix(strVal.Value, ":")
			if !lexer.IsValidKeywordName(name) {
				return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("Keyword: invalid keyword name %q", strVal.Value)}
			}
			kw := ":" + name
			return &ast.Keyword{
				Token: &tokens.Token{Type: tokens.KEYWORD, Literal: kw},
				Value: kw,
				Type:  ast.AKeywordType,
			}, nil
		}
	}
	if ta == ast.AAnyStructType {
		if listVal, ok := val.(*ast.List); ok {
			return buildStructFromPairs(listVal, callTok)
		}
	}
	if ct, ok := ta.(*ast.ChanType); ok {
		if ct.ElementType == nil {
			return nil, &EvalError{Token: callTok, ErrorMsg: "Chan requires 1 type argument, e.g. ((Chan Int) 10)"}
		}
		capNode, isNum := val.(*ast.Number)
		if !isNum {
			return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("Chan capacity must be Int, got %s", ast.DescribeValueType(val))}
		}
		return newChanValue(ct, int(capNode.Value), callTok)
	}
	if nt, ok := ta.(*ast.NominalType); ok {
		nv, err := nt.ConstructValue(val, callTok)
		if err != nil {
			return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
		}
		return nv, nil
	}
	if err := ta.ConstructType(val); err != nil {
		return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
	}
	return val, nil
}
