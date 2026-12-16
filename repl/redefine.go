package repl

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/typechecker"
)

type stagedProtocol struct {
	orig  *ast.Protocol
	clone *ast.Protocol
}

type stagePrep struct {
	annoInInput      map[string]bool
	copiedAnnos      map[string]bool
	stagedProtos     map[string]*stagedProtocol
	replacedProtos   map[*ast.Protocol]bool
	stagedNominals   map[ast.MethodHost]ast.NominalMethodSnapshot
	cloneProtoToOrig map[*ast.Protocol]*ast.Protocol
	cloneFnToOrig    map[*ast.ProtocolFn]*ast.ProtocolFn
}

// evalStaged runs the 3-phase pipeline for a REPL input inside an isolated child frame
// (ast.ExtendEnvironment(s.Env)) so core ast/typechecker/evaluator code stays 100% strict
// with zero redefinition flags or runtime overhead in script/compile mode.
//
// If Phase 1, 2, or 3 returns an error, the staged frame and any cloned protocols /
// nominal method snapshots are rolled back, leaving s.Env and live dispatch tables untouched.
func (s *Session) evalStaged(program *ast.List) (ast.Node, ast.TypeAsserter, error) {
	var (
		val        ast.Node
		staticType ast.TypeAsserter
		evalErr    error
	)
	ctx := evaluator.ProcessContext{
		ScriptDir:    s.WorkDir,
		PackageGraph: s.PkgGraph,
	}
	evaluator.WithProcessContext(ctx, func() {
		stage := ast.ExtendEnvironment(s.Env)
		caller := evaluator.DefaultModuleContext()

		// Phase 1: Macro expansion (runs in its own internal extended env).
		expanded, err := evaluator.MacroExpandWithContext(program, stage, nil, caller)
		if err != nil {
			evalErr = err
			return
		}

		// REPL-only staging: prepare annotations, reused defn signatures, cloned protocols, and nominal snapshots.
		prep := s.prepareStage(expanded, stage)
		rollbackNominals := func() {
			for def, snap := range prep.stagedNominals {
				def.RestoreMethods(snap)
			}
		}

		// Phase 2: Strict static type checking and AST lowering (AllowTrailingDoc permits standalone `;;` across prompts).
		checker := typechecker.New(evaluator.MakeModuleLoader(caller))
		checker.AllowTrailingDoc = true
		checker.CurrentPackageID = caller.CurrentPkg
		lowered, st, err := checker.Check(expanded, typechecker.FromEnv(stage))
		if err != nil {
			rollbackNominals()
			evalErr = err
			return
		}

		// Phase 3: Strict runtime evaluation (zero REPL flags) on Phase 2's lowered AST.
		v, err := evaluator.EvalExpanded(lowered, stage, nil)
		if err != nil {
			rollbackNominals()
			evalErr = err
			return
		}

		// Commit staged bindings, annotations, protocol impls, and type functions back into flat s.Env.
		s.commitStage(stage, prep, lowered)

		// If the expression returned a staged clone node, remap it to the live original
		// and reparent any captured stage frames to s.Env.
		v = prep.remapToLive(v)
		reparentClosures(v, stage, s.Env, prep.cloneProtoToOrig, make(map[ast.Node]bool))
		val = v
		staticType = st
	})
	return val, staticType, evalErr
}

func (s *Session) prepareStage(expanded ast.Node, stage *ast.Environment) *stagePrep {
	prep := &stagePrep{
		annoInInput:      make(map[string]bool),
		copiedAnnos:      make(map[string]bool),
		stagedProtos:     make(map[string]*stagedProtocol),
		replacedProtos:   make(map[*ast.Protocol]bool),
		stagedNominals:   make(map[ast.MethodHost]ast.NominalMethodSnapshot),
		cloneProtoToOrig: make(map[*ast.Protocol]*ast.Protocol),
		cloneFnToOrig:    make(map[*ast.ProtocolFn]*ast.ProtocolFn),
	}

	forms := flattenTopForms(expanded)
	protoInInput := make(map[string]bool)

	// First pass: identify names with explicit `anno` or `protocol` declarations in this input.
	for _, form := range forms {
		if len(form.Value) < 2 {
			continue
		}
		head := ast.Car(form).TokenLiteral()
		switch head {
		case "anno":
			if sym, ok := form.Value[1].(*ast.Symbol); ok {
				prep.annoInInput[sym.Value] = true
			}
		case "protocol":
			if sym, ok := form.Value[1].(*ast.Symbol); ok {
				protoInInput[sym.Value] = true
				if origVal, exists := s.Env.GetLocal(sym.Value); exists {
					if origProto, isProto := origVal.(*ast.Protocol); isProto {
						prep.replacedProtos[origProto] = true
						stage.HideProtocol(origProto)
						s.rewriteNominalProtoRefs(origProto, nil, prep)
					}
				}
			}
		}
	}

	// Copy pending annotations from s.Env into stage unless overwritten by a new `anno` in this input.
	for name, t := range s.Env.LocalAnnos() {
		if !prep.annoInInput[name] {
			_ = stage.SetAnno(name, t)
			prep.copiedAnnos[name] = true
		}
	}

	// Copy pending doc comment from s.Env into stage unless its target anno is being replaced.
	if pd := s.Env.PendingDoc(); pd != nil {
		if pd.TargetAnno == "" || !prep.annoInInput[pd.TargetAnno] {
			stage.SetPendingDocState(pd)
		}
	}

	// Second pass: seed reused signatures for `defn` edits and stage cloned protocols for `impl` edits.
	for _, form := range forms {
		if len(form.Value) < 2 {
			continue
		}
		head := ast.Car(form).TokenLiteral()
		switch head {
		case "defn":
			sym, ok := form.Value[1].(*ast.Symbol)
			if !ok {
				continue
			}
			if prep.annoInInput[sym.Value] || prep.copiedAnnos[sym.Value] {
				continue
			}
			if prev, exists := s.Env.GetLocal(sym.Value); exists {
				if prevFn, isFn := prev.(*ast.Fn); isFn && prevFn.Type != nil {
					_ = stage.SetAnno(sym.Value, prevFn.Type)
				}
			}

		case "impl":
			s.stageImplForm(form, stage, protoInInput, prep)
		}
	}

	return prep
}

func (s *Session) stageImplForm(form *ast.List, stage *ast.Environment, protoInInput map[string]bool, prep *stagePrep) {
	rest := ast.Cdr(form)
	if len(rest.Value) < 2 {
		return
	}
	if protoSym, ok := rest.Value[0].(*ast.Symbol); ok && !protoInInput[protoSym.Value] {
		if origVal, exists := s.Env.GetLocal(protoSym.Value); exists {
			if origProto, isProto := origVal.(*ast.Protocol); isProto {
				s.stageProtocolImpl(rest, origProto, protoSym.Value, stage, prep)
				return
			}
		}
	}

	// Inherent `impl Type` / `impl (Box t)` staging: snapshot NominalDef methods and clear redefined defn names.
	directTypeEnv := typechecker.FromEnvDirect(stage)
	def, _, _, err := typechecker.ParseInherentImplTarget(rest.Value[0], directTypeEnv)
	if err != nil || def == nil {
		return
	}
	if _, already := prep.stagedNominals[def]; !already {
		prep.stagedNominals[def] = def.SnapshotMethods()
	}
	for _, clause := range rest.Value[1:] {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 2 {
			continue
		}
		head := ast.Car(clauseList).TokenLiteral()
		if head == "anno" || head == "defn" {
			if nameSym, ok := clauseList.Value[1].(*ast.Symbol); ok && def.GetMethods() != nil {
				delete(def.GetMethods(), nameSym.Value)
			}
		}
	}
}

func (s *Session) stageProtocolImpl(rest *ast.List, origProto *ast.Protocol, protoName string, stage *ast.Environment, prep *stagePrep) {
	// Clone origProto once per input and bind the clone into stage so
	// failed edits leave origProto completely untouched.
	sp, alreadyCloned := prep.stagedProtos[protoName]
	if !alreadyCloned {
		clone := origProto.Clone()
		sp = &stagedProtocol{orig: origProto, clone: clone}
		prep.stagedProtos[protoName] = sp
		prep.cloneProtoToOrig[clone] = origProto

		stage.Unset(protoName)
		_, _ = stage.Set(protoName, clone)
		stage.HideProtocol(origProto)
		stage.RegisterProtocol(clone)
		for mName, clonePF := range clone.Fns {
			if origPF, ok := origProto.Fns[mName]; ok {
				prep.cloneFnToOrig[clonePF] = origPF
			}
		}
		s.rewriteNominalProtoRefs(origProto, clone, prep)
	}

	// Resolve target type arguments (including lowercase type variables for blanket impls)
	// so we can strip any prior conflicting impl from the staged clone before running strict checkImpl/evalImpl.
	numParams := len(origProto.TypeParams)
	if len(rest.Value) < 1+numParams {
		return
	}

	baseTypeEnv := typechecker.FromEnvDirect(stage)
	implHeadEnv := baseTypeEnv.Extend()
	headVars := make(map[string]bool)
	for i := 0; i < numParams; i++ {
		collectLowercaseSymbols(rest.Value[1+i], headVars)
	}
	for name := range headVars {
		if _, exists := baseTypeEnv.Get(name); !exists {
			tv := &ast.TypeVar{Name: name}
			implHeadEnv.SetReplace(name, typechecker.Binding{Kind: typechecker.BindType, Type: tv, Def: tv})
		}
	}
	typeEnv := implHeadEnv.Extend()
	concreteTypes := make([]ast.TypeAsserter, numParams)
	for i := 0; i < numParams; i++ {
		ct, err := typechecker.EvalTypeExpr(nil, rest.Value[1+i], implHeadEnv)
		if err != nil {
			// New type defined earlier in this input or invalid type expr: skip removal and let
			// strict typechecker validate/report normally.
			return
		}
		concreteTypes[i] = ct
		if nt, ok := ct.(*ast.NominalType); ok {
			if _, already := prep.stagedNominals[nt.Def]; !already {
				prep.stagedNominals[nt.Def] = nt.Def.SnapshotMethods()
			}
		} else if et, ok := ct.(*ast.EnumType); ok {
			if _, already := prep.stagedNominals[et.Def]; !already {
				prep.stagedNominals[et.Def] = et.Def.SnapshotMethods()
			}
		}
		ctNode, _ := ct.(ast.Node)
		typeEnv.SetReplace(origProto.TypeParams[i].Value, typechecker.Binding{Kind: typechecker.BindType, Type: ct, Def: ctNode})
	}

	dispatchKeys := computeMethodDispatchKeys(origProto, typeEnv)
	sp.clone.RemoveImpl(concreteTypes, dispatchKeys)
}

func computeMethodDispatchKeys(proto *ast.Protocol, typeEnv *typechecker.TypeEnv) map[string]string {
	keys := make(map[string]string, len(proto.MethodList))
	protoParamSet := make(map[string]bool, len(proto.TypeParams))
	for _, tp := range proto.TypeParams {
		protoParamSet[tp.Value] = true
	}

	for _, spec := range proto.MethodList {
		if spec.RawArgs == nil || len(spec.DispatchIndices) == 0 {
			continue
		}
		dispatchTypes := make([]ast.TypeAsserter, 0, len(spec.DispatchIndices))
		okAll := true
		for _, idx := range spec.DispatchIndices {
			if idx >= len(spec.RawArgs.Value) {
				okAll = false
				break
			}
			argNode := spec.RawArgs.Value[idx]
			argEnv := bindMethodLocalTypeVars(argNode, typeEnv, protoParamSet)
			dt, err := typechecker.EvalTypeExpr(nil, argNode, argEnv)
			if err != nil {
				okAll = false
				break
			}
			dispatchTypes = append(dispatchTypes, dt)
		}
		if okAll {
			keys[spec.Name] = ast.CanonicalTupleTypeKey(dispatchTypes)
		}
	}
	return keys
}

func bindMethodLocalTypeVars(node ast.Node, parent *typechecker.TypeEnv, protoParamSet map[string]bool) *typechecker.TypeEnv {
	vars := make(map[string]bool)
	collectLowercaseSymbols(node, vars)
	var extra []string
	for name := range vars {
		if protoParamSet[name] {
			continue
		}
		if _, exists := parent.Get(name); !exists {
			extra = append(extra, name)
		}
	}
	if len(extra) == 0 {
		return parent
	}
	env := parent.Extend()
	for _, name := range extra {
		tv := &ast.TypeVar{Name: name}
		env.SetReplace(name, typechecker.Binding{Kind: typechecker.BindType, Type: tv, Def: tv})
	}
	return env
}

func collectLowercaseSymbols(node ast.Node, out map[string]bool) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.Symbol:
		if ast.IsLowercaseIdent(n.Value) {
			out[n.Value] = true
		}
	case *ast.List:
		for _, el := range n.Value {
			collectLowercaseSymbols(el, out)
		}
	case *ast.Vector:
		for _, el := range n.Value {
			collectLowercaseSymbols(el, out)
		}
	case *ast.Struct:
		for _, kv := range n.Entries {
			collectLowercaseSymbols(kv.Value, out)
		}
	}
}

func (s *Session) commitStage(stage *ast.Environment, prep *stagePrep, lowered ast.Node) {
	// Remap staged protocol clones on Phase 2's lowered *ast.ResolvedRef nodes back to live protocols.
	ast.RemapResolvedProtocols(lowered, prep.cloneProtoToOrig)

	stageAnnos := stage.LocalAnnos()

	// Remove any pending annotations in s.Env that were consumed during this evaluation.
	for name := range prep.copiedAnnos {
		if _, stillPending := stageAnnos[name]; !stillPending {
			s.Env.PopAnno(name)
		}
	}
	for name := range prep.annoInInput {
		if _, stillPending := stageAnnos[name]; !stillPending {
			s.Env.PopAnno(name)
		}
	}
	// Commit any new or overwritten pending annotations into s.Env.
	for name, t := range stageAnnos {
		s.Env.PopAnno(name)
		_ = s.Env.SetAnno(name, t)
	}

	// Atomically copy validated impl tables from staged protocol clones onto live protocols,
	// remapping constraint Protocol pointers and reparenting captured stage frames to s.Env.
	seen := make(map[ast.Node]bool)
	for _, sp := range prep.stagedProtos {
		prep.remapProtocolConstraintRefs(sp.clone)
		sp.orig.CopyImplsFrom(sp.clone)
		for _, pf := range sp.orig.Fns {
			for _, impl := range pf.AllImpls {
				if impl.Fn != nil {
					reparentClosures(impl.Fn, stage, s.Env, prep.cloneProtoToOrig, seen)
				}
			}
		}
	}

	// Remap staged clone ProtocolFn references and reparent type function closures on NominalDefs / EnumDefs.
	for def := range prep.stagedNominals {
		for _, m := range def.GetMethods() {
			if m != nil {
				reparentClosures(m.Fn, stage, s.Env, prep.cloneProtoToOrig, seen)
			}
		}
		pm := def.GetProtocolMethods()
		for name, list := range pm {
			remapped := make([]*ast.ProtocolFn, 0, len(list))
			seenPF := make(map[*ast.ProtocolFn]bool, len(list))
			for _, pf := range list {
				if origPF, mapped := prep.cloneFnToOrig[pf]; mapped {
					pf = origPF
				}
				if !seenPF[pf] {
					seenPF[pf] = true
					remapped = append(remapped, pf)
				}
			}
			pm[name] = remapped
		}
	}

	// Propagate newly registered protocols from stage onto s.Env, dropping replaced ones.
	for origProto := range prep.replacedProtos {
		s.Env.UnregisterProtocol(origProto)
	}
	for _, p := range stage.LocalProtocols() {
		if orig, mapped := prep.cloneProtoToOrig[p]; mapped {
			p = orig
		}
		s.Env.RegisterProtocol(p)
	}

	// Commit pending doc state back to s.Env (cleared when consumed by a declaration).
	s.Env.SetPendingDocState(stage.PendingDoc())

	// Commit staged bindings into flat s.Env, skipping temporary staged clone bindings.
	for name, node := range stage.LocalStore() {
		if prep.isStagedCloneBinding(name, node) {
			continue
		}
		node = prep.remapToLive(node)
		reparentClosures(node, stage, s.Env, prep.cloneProtoToOrig, seen)
		s.Env.Unset(name)
		_, _ = s.Env.Set(name, node)
	}
	for name, doc := range stage.LocalBindingDocs() {
		s.Env.SetBindingDoc(name, doc)
	}
}

// reparentClosures detaches temporary staged REPL frames from committed closures
// (recursively through containers and nominal values) so committed closures point
// directly to s.Env and see future top-level REPL redefinitions without retaining
// temporary cloned protocols.
func reparentClosures(node ast.Node, stage, live *ast.Environment, protoRemap map[*ast.Protocol]*ast.Protocol, seen map[ast.Node]bool) {
	if node == nil || seen[node] {
		return
	}
	seen[node] = true

	switch n := node.(type) {
	case *ast.Fn:
		if n == nil {
			return
		}
		n.Env = n.Env.ReplaceFrame(stage, live)
		ast.RemapResolvedProtocols(n.Body, protoRemap)
	case *ast.Macro:
		if n == nil {
			return
		}
		n.Env = n.Env.ReplaceFrame(stage, live)
		ast.RemapResolvedProtocols(n.Body, protoRemap)
	case *ast.PartialFn:
		if n == nil {
			return
		}
		reparentClosures(n.Receiver, stage, live, protoRemap, seen)
		if n.Fn != nil {
			reparentClosures(n.Fn, stage, live, protoRemap, seen)
		}
	case *ast.NominalValue:
		if n == nil {
			return
		}
		reparentClosures(n.Value, stage, live, protoRemap, seen)
	case *ast.NominalDef:
		if n == nil {
			return
		}
		for _, m := range n.Methods {
			if m != nil && m.Fn != nil {
				reparentClosures(m.Fn, stage, live, protoRemap, seen)
			}
		}
	case *ast.NominalType:
		if n != nil && n.Def != nil {
			reparentClosures(n.Def, stage, live, protoRemap, seen)
		}
	case *ast.EnumValue:
		if n == nil {
			return
		}
		for _, a := range n.Args {
			reparentClosures(a, stage, live, protoRemap, seen)
		}
	case *ast.EnumDef:
		if n == nil {
			return
		}
		for _, m := range n.Methods {
			if m != nil && m.Fn != nil {
				reparentClosures(m.Fn, stage, live, protoRemap, seen)
			}
		}
	case *ast.EnumType:
		if n != nil && n.Def != nil {
			reparentClosures(n.Def, stage, live, protoRemap, seen)
		}
	case *ast.List:
		if n == nil {
			return
		}
		for _, elem := range n.Value {
			reparentClosures(elem, stage, live, protoRemap, seen)
		}
	case *ast.Vector:
		if n == nil {
			return
		}
		for _, elem := range n.Value {
			reparentClosures(elem, stage, live, protoRemap, seen)
		}
	case *ast.Struct:
		if n == nil {
			return
		}
		for _, entry := range n.Entries {
			reparentClosures(entry.Value, stage, live, protoRemap, seen)
		}
	case *ast.Protocol:
		if n == nil {
			return
		}
		for _, pf := range n.Fns {
			for _, impl := range pf.AllImpls {
				if impl.Fn != nil {
					reparentClosures(impl.Fn, stage, live, protoRemap, seen)
				}
			}
		}
	}
}

func (p *stagePrep) isStagedCloneBinding(name string, node ast.Node) bool {
	if proto, ok := node.(*ast.Protocol); ok {
		if orig, mapped := p.cloneProtoToOrig[proto]; mapped && orig.Name.Value == name {
			return true
		}
	}
	if pf, ok := node.(*ast.ProtocolFn); ok {
		if origPF, mapped := p.cloneFnToOrig[pf]; mapped && origPF.Name == name {
			return true
		}
	}
	return false
}

func (p *stagePrep) remapProtocolConstraintRefs(proto *ast.Protocol) {
	if proto == nil || len(p.cloneProtoToOrig) == 0 {
		return
	}
	remapConstraints := func(cs []*ast.TypeConstraint) {
		for _, c := range cs {
			if c != nil && c.Protocol != nil {
				if orig, ok := p.cloneProtoToOrig[c.Protocol]; ok {
					c.Protocol = orig
				}
			}
		}
	}
	for _, rule := range proto.ImplRules {
		remapConstraints(rule.Constraints)
	}
	for _, pf := range proto.Fns {
		for _, impl := range pf.AllImpls {
			if impl.Sig != nil {
				remapConstraints(impl.Sig.Constraints)
			}
		}
	}
}

func (p *stagePrep) remapToLive(node ast.Node) ast.Node {
	if proto, ok := node.(*ast.Protocol); ok {
		if orig, mapped := p.cloneProtoToOrig[proto]; mapped {
			return orig
		}
	}
	if pf, ok := node.(*ast.ProtocolFn); ok {
		if origPF, mapped := p.cloneFnToOrig[pf]; mapped {
			return origPF
		}
	}
	if pfVal, ok := node.(*ast.PartialFn); ok && pfVal != nil && pfVal.ProtocolFn != nil {
		if origPF, mapped := p.cloneFnToOrig[pfVal.ProtocolFn]; mapped {
			cp := *pfVal
			cp.ProtocolFn = origPF
			return &cp
		}
	}
	return node
}

func (s *Session) rewriteNominalProtoRefs(origProto, cloneProto *ast.Protocol, prep *stagePrep) {
	for _, node := range s.Env.LocalStore() {
		var def ast.MethodHost
		switch n := node.(type) {
		case *ast.NominalDef:
			def = n
		case *ast.NominalType:
			if n != nil {
				def = n.Def
			}
		case *ast.EnumDef:
			def = n
		case *ast.EnumType:
			if n != nil {
				def = n.Def
			}
		}
		if def == nil || len(def.GetProtocolMethods()) == 0 {
			continue
		}
		hasRef := false
		for _, list := range def.GetProtocolMethods() {
			for _, pf := range list {
				if pf != nil && pf.Protocol == origProto {
					hasRef = true
					break
				}
			}
			if hasRef {
				break
			}
		}
		if !hasRef {
			continue
		}
		if _, already := prep.stagedNominals[def]; !already {
			prep.stagedNominals[def] = def.SnapshotMethods()
		}
		pm := def.GetProtocolMethods()
		for mName, list := range pm {
			updated := make([]*ast.ProtocolFn, 0, len(list))
			for _, pf := range list {
				if pf != nil && pf.Protocol == origProto {
					if cloneProto != nil {
						if clonePF, ok := cloneProto.Fns[pf.Name]; ok {
							updated = append(updated, clonePF)
						}
					}
					continue
				}
				updated = append(updated, pf)
			}
			if len(updated) == 0 {
				delete(pm, mName)
			} else {
				pm[mName] = updated
			}
		}
	}
}

func flattenTopForms(node ast.Node) []*ast.List {
	list, ok := node.(*ast.List)
	if !ok || len(list.Value) == 0 {
		return nil
	}
	if ast.Car(list).TokenLiteral() == "do" {
		var out []*ast.List
		for _, elem := range list.Value[1:] {
			out = append(out, flattenTopForms(elem)...)
		}
		return out
	}
	return []*ast.List{list}
}
