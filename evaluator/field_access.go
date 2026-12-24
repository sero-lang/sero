package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// applyFieldAccess evaluates keyword-first struct field reads (`(:k s)`) and
// immutable shallow copy-on-update writes (`(:k s v)`, returning a new struct
// or nominal wrapper without mutating the original).
func applyFieldAccess(kw *ast.Keyword, callTok *tokens.Token, params []ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	numberOfArgs := len(params)
	if numberOfArgs != 1 && numberOfArgs != 2 {
		return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("%s takes 1 or 2 arguments (struct [value])", kw.String())}
	}
	owner, err := evalRuntime(params[0], env, module, tc, false)
	if err != nil {
		return nil, err
	}
	var s *ast.Struct
	switch r := owner.(type) {
	case *ast.Struct:
		s = r
	case *ast.NominalValue:
		if r.Def.IsStruct {
			if inner, ok := r.Value.(*ast.Struct); ok {
				s = inner
			}
		}
	}
	if s == nil {
		return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("%s: expected a struct, got %s", kw.String(), ast.DescribeValueType(owner))}
	}

	fieldName := kw.String()
	keyVal, ok := s.Entries[fieldName]
	if !ok {
		fieldTok := kw.GetToken()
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
	val, err := evalRuntime(params[1], env, module, tc, false)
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
