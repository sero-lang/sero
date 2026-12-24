package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// checkFieldAccess validates keyword-first struct field access:
//   - `(:field s)`     (get, returning the field's static type)
//   - `(:field s val)` (immutable shallow copy-on-update, returning s's struct type)
//
// Only concrete unnamed structs (`{:field Type}`) and nominal structs (`struct Name {...}`)
// are accepted; untyped `Struct` and non-struct receivers are rejected statically.
func (c *Checker) checkFieldAccess(form *ast.List, callTok *tokens.Token, kw *ast.Keyword, argNodes []ast.Node, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(argNodes) != 1 && len(argNodes) != 2 {
		return nil, nil, typeErr(callTok, "%s takes 1 or 2 arguments (struct [value])", kw.String())
	}

	loweredRecv, recvType, err := c.Check(argNodes[0], env)
	if err != nil {
		return nil, nil, err
	}
	if len(c.ambientFrames) > 0 {
		recvType = c.resolveAmbientType(recvType)
	}
	if ast.IsErrorType(recvType) {
		return form, ast.AErrorType, nil
	}

	var st *ast.StructType
	var ownerName, ownerModKey string
	switch rt := recvType.(type) {
	case *ast.StructType:
		st = rt
	case *ast.NominalType:
		if rt.Def.IsStruct {
			if body, ok := rt.InstantiatedBody().(*ast.StructType); ok {
				st = body
				ownerName = rt.Def.Name.Value
				ownerModKey = rt.Def.ModuleKey
			}
		}
	}
	if st == nil {
		return nil, nil, typeErr(nodeToken(argNodes[0], callTok), "%s: expected a struct, got %s", kw.String(), ast.TypeName(recvType))
	}
	if st.Entries == nil {
		return nil, nil, typeErr(callTok, "cannot access fields on untyped Struct; use a concrete struct type")
	}

	field, exists := st.Entries[kw.String()]
	if !exists {
		if c.Observer != nil {
			c.observeRef(RefEvent{
				Kind:         RefStructField,
				Token:        kw.GetToken(),
				Name:         kw.String(),
				TargetModKey: ownerModKey,
				TargetOwner:  ownerName,
				TargetName:   kw.String(),
				Type:         recvType,
				IsWrite:      len(argNodes) == 2,
			})
		}
		return nil, nil, typeErr(kw.GetToken(), "field %s does not exist on %s", kw.String(), ast.TypeName(recvType))
	}
	if c.Observer != nil {
		var targetTok *tokens.Token
		if field.Field != nil {
			targetTok = field.Field.GetToken()
		}
		c.observeRef(RefEvent{
			Kind:         RefStructField,
			Token:        kw.GetToken(),
			Name:         kw.String(),
			Type:         field.Type,
			TargetToken:  targetTok,
			TargetModKey: ownerModKey,
			TargetOwner:  ownerName,
			TargetName:   kw.String(),
			TargetDoc:    field.Doc,
			IsWrite:      len(argNodes) == 2,
		})
	}

	if len(argNodes) == 1 {
		return rebuildListWithHead(form, kw, []ast.Node{loweredRecv}), field.Type, nil
	}

	loweredVal, valType, err := c.checkExprWithExpected(argNodes[1], field.Type, env)
	if err != nil {
		return nil, nil, err
	}
	if len(c.ambientFrames) > 0 {
		valType = c.resolveAmbientType(valType)
	}
	if !isAssignableInEnv(valType, field.Type, env) {
		if !(c.hasUnboundAmbientFresh(valType) && c.unifyWithAmbient(field.Type, valType, env)) {
			return nil, nil, typeErr(nodeToken(argNodes[1], callTok), "field %s: expected %s, got %s",
				kw.String(), ast.TypeName(field.Type), ast.TypeName(valType))
		}
	}
	return rebuildListWithHead(form, kw, []ast.Node{loweredRecv, loweredVal}), recvType, nil
}
