package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// Concurrency built-in parameterized types and runtime value nodes:
//   - (Scope e)      — structured concurrency scope handle
//   - (Task a)       — spawned task handle (awaitable via .await : a)
//   - (Chan a)       — safe typed bounded/unbuffered channel
//   - (SelectCase r) — typed select branch producing r
//   - (Atom a)       — lock-free shared mutable reference holding an immutable value
//
// Plus concrete concurrency error enums (exported by core/conc):
//
//	enum SendError
//	    ChannelClosed
//
//	enum TimeoutError [e]
//	    TimedOut
//	    Failed e
var (
	AScopeType      = &ScopeType{Token: &tokens.Token{Type: "builtin", Literal: "Scope"}}
	ATaskType       = &TaskType{Token: &tokens.Token{Type: "builtin", Literal: "Task"}}
	AChanType       = &ChanType{Token: &tokens.Token{Type: "builtin", Literal: "Chan"}}
	ASelectCaseType = &SelectCaseType{Token: &tokens.Token{Type: "builtin", Literal: "SelectCase"}}
	AAtomType       = &AtomType{Token: &tokens.Token{Type: "builtin", Literal: "Atom"}}

	SendErrorDef    *EnumDef
	TimeoutErrorDef *EnumDef

	channelClosedVariant    *EnumVariant
	timeoutErrorTimedOutVar *EnumVariant
	timeoutErrorFailedVar   *EnumVariant
)

func init() {
	seTok := &tokens.Token{Type: "builtin", Literal: "SendError"}
	ccTok := &tokens.Token{Type: "builtin", Literal: "ChannelClosed"}
	channelClosedVariant = &EnumVariant{Token: ccTok, Name: "ChannelClosed"}
	SendErrorDef = &EnumDef{
		Token:     seTok,
		Name:      &Symbol{Token: seTok, Value: "SendError", Type: ASymbolType},
		PackageID: "core",
		Variants:  []*EnumVariant{channelClosedVariant},
		VariantByName: map[string]*EnumVariant{
			"ChannelClosed": channelClosedVariant,
		},
	}
	SendErrorDef.ZeroType = &EnumType{Token: seTok, Def: SendErrorDef}

	teTok := &tokens.Token{Type: "builtin", Literal: "TimeoutError"}
	timedOutTok := &tokens.Token{Type: "builtin", Literal: "TimedOut"}
	failedTok := &tokens.Token{Type: "builtin", Literal: "Failed"}
	tvE := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "e"}, Name: "e"}

	timeoutErrorTimedOutVar = &EnumVariant{Token: timedOutTok, Name: "TimedOut"}
	timeoutErrorFailedVar = &EnumVariant{Token: failedTok, Name: "Failed", Payloads: []TypeAsserter{tvE}}
	TimeoutErrorDef = &EnumDef{
		Token:      teTok,
		Name:       &Symbol{Token: teTok, Value: "TimeoutError", Type: ASymbolType},
		PackageID:  "core",
		TypeParams: []string{"e"},
		Variants:   []*EnumVariant{timeoutErrorTimedOutVar, timeoutErrorFailedVar},
		VariantByName: map[string]*EnumVariant{
			"TimedOut": timeoutErrorTimedOutVar,
			"Failed":   timeoutErrorFailedVar,
		},
	}
}

// SendErrorType returns the concrete static EnumType `SendError`.
func SendErrorType() *EnumType {
	return SendErrorDef.ZeroType
}

// ChannelClosedValue returns a runtime `ChannelClosed` *EnumValue of type `SendError`.
func ChannelClosedValue() *EnumValue {
	return &EnumValue{
		Token:   channelClosedVariant.Token,
		Def:     SendErrorDef,
		Variant: "ChannelClosed",
		Type:    SendErrorDef.ZeroType,
	}
}

// TimeoutErrorOf constructs the static type `(TimeoutError errType)`.
func TimeoutErrorOf(errType TypeAsserter) *EnumType {
	return &EnumType{
		Token:    TimeoutErrorDef.Token,
		Def:      TimeoutErrorDef,
		TypeArgs: []TypeAsserter{errType},
	}
}

// TimedOutValue returns a runtime `TimedOut` *EnumValue.
func TimedOutValue() *EnumValue {
	return &EnumValue{
		Token:   timeoutErrorTimedOutVar.Token,
		Def:     TimeoutErrorDef,
		Variant: "TimedOut",
		Type:    TimeoutErrorDef.WildcardType(),
	}
}

// FailedValue wraps errVal in a runtime `(Failed errVal)` *EnumValue.
func FailedValue(errVal Node) *EnumValue {
	return &EnumValue{
		Token:   timeoutErrorFailedVar.Token,
		Def:     TimeoutErrorDef,
		Variant: "Failed",
		Args:    []Node{errVal},
	}
}

// FailedConstructor returns the first-class `Failed` variant constructor.
func FailedConstructor() *EnumConstructor {
	return &EnumConstructor{
		Token:   timeoutErrorFailedVar.Token,
		Def:     TimeoutErrorDef,
		Variant: timeoutErrorFailedVar,
		Type:    TimeoutErrorDef.VariantConstructorFnType(timeoutErrorFailedVar),
	}
}

// ScopeOf constructs the static type `(Scope errType)`.
func ScopeOf(errType TypeAsserter) *ScopeType {
	return &ScopeType{
		Token:     AScopeType.Token,
		ErrorType: errType,
	}
}

// TaskOf constructs the static type `(Task elemType)`.
func TaskOf(elemType TypeAsserter) *TaskType {
	return &TaskType{
		Token:       ATaskType.Token,
		ElementType: elemType,
	}
}

// ChanOf constructs the static type `(Chan elemType)`.
func ChanOf(elemType TypeAsserter) *ChanType {
	return &ChanType{
		Token:       AChanType.Token,
		ElementType: elemType,
	}
}

// SelectCaseOf constructs the static type `(SelectCase resultType)`.
func SelectCaseOf(resultType TypeAsserter) *SelectCaseType {
	return &SelectCaseType{
		Token:      ASelectCaseType.Token,
		ResultType: resultType,
	}
}

// AtomOf constructs the static type `(Atom elemType)`.
func AtomOf(elemType TypeAsserter) *AtomType {
	return &AtomType{
		Token:       AAtomType.Token,
		ElementType: elemType,
	}
}

// ScopeType represents `(Scope e)` (invariant in e). When ErrorType == nil,
// it represents the uninstantiated type constructor `Scope`.
type ScopeType struct {
	Token     *tokens.Token
	ErrorType TypeAsserter
}

func (s *ScopeType) String() string {
	if s.ErrorType == nil {
		return "Scope"
	}
	return fmt.Sprintf("(Scope %s)", TypeName(s.ErrorType))
}
func (s *ScopeType) TokenLiteral() string    { return s.String() }
func (s *ScopeType) GetToken() *tokens.Token { return s.Token }
func (s *ScopeType) SetType(TypeAsserter)    {}
func (s *ScopeType) GetType() TypeAsserter   { return s }
func (s *ScopeType) AssertType(node Node) (Node, error) {
	if sv, ok := node.(*ScopeValue); ok {
		return sv, nil
	}
	return nil, fmt.Errorf("expected %s", s.String())
}
func (s *ScopeType) ConstructType(Node) error {
	return fmt.Errorf("cannot construct %s directly; obtain one from with_scope", s.String())
}
func (s *ScopeType) ZeroValue() Node { return NilValue() }

// ScopeValue is the runtime handle for a structured concurrency scope.
type ScopeValue struct {
	Token  *tokens.Token
	Type   *ScopeType
	Handle any
}

func (v *ScopeValue) TokenLiteral() string    { return "<scope>" }
func (v *ScopeValue) String() string          { return "<scope>" }
func (v *ScopeValue) GetToken() *tokens.Token { return v.Token }
func (v *ScopeValue) SetType(t TypeAsserter) {
	if st, ok := t.(*ScopeType); ok {
		v.Type = st
	}
}
func (v *ScopeValue) GetType() TypeAsserter {
	if v.Type != nil {
		return v.Type
	}
	return AScopeType
}

// TaskType represents `(Task a)` (covariant in a). When ElementType == nil,
// it represents the uninstantiated type constructor `Task`.
type TaskType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (t *TaskType) String() string {
	if t.ElementType == nil {
		return "Task"
	}
	return fmt.Sprintf("(Task %s)", TypeName(t.ElementType))
}
func (t *TaskType) TokenLiteral() string    { return t.String() }
func (t *TaskType) GetToken() *tokens.Token { return t.Token }
func (t *TaskType) SetType(TypeAsserter)    {}
func (t *TaskType) GetType() TypeAsserter   { return t }
func (t *TaskType) AssertType(node Node) (Node, error) {
	if tv, ok := node.(*TaskValue); ok {
		return tv, nil
	}
	return nil, fmt.Errorf("expected %s", t.String())
}
func (t *TaskType) ConstructType(Node) error {
	return fmt.Errorf("cannot construct %s directly; spawn a task on a Scope", t.String())
}
func (t *TaskType) ZeroValue() Node { return NilValue() }

// TaskValue is the runtime handle for a spawned task.
type TaskValue struct {
	Token  *tokens.Token
	Type   *TaskType
	Handle any
}

func (v *TaskValue) TokenLiteral() string    { return "<task>" }
func (v *TaskValue) String() string          { return "<task>" }
func (v *TaskValue) GetToken() *tokens.Token { return v.Token }
func (v *TaskValue) SetType(t TypeAsserter) {
	if tt, ok := t.(*TaskType); ok {
		v.Type = tt
	}
}
func (v *TaskValue) GetType() TypeAsserter {
	if v.Type != nil {
		return v.Type
	}
	return ATaskType
}

// ChanType represents `(Chan a)` (invariant in a). When ElementType == nil,
// it represents the uninstantiated type constructor `Chan`.
type ChanType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (c *ChanType) String() string {
	if c.ElementType == nil {
		return "Chan"
	}
	return fmt.Sprintf("(Chan %s)", TypeName(c.ElementType))
}
func (c *ChanType) TokenLiteral() string    { return c.String() }
func (c *ChanType) GetToken() *tokens.Token { return c.Token }
func (c *ChanType) SetType(TypeAsserter)    {}
func (c *ChanType) GetType() TypeAsserter   { return c }
func (c *ChanType) AssertType(node Node) (Node, error) {
	if cv, ok := node.(*ChanValue); ok {
		return cv, nil
	}
	return nil, fmt.Errorf("expected %s", c.String())
}
func (c *ChanType) ConstructType(Node) error {
	return fmt.Errorf("cannot construct %s via generic AssertType; use ((Chan T) cap) or (chan cap)", c.String())
}
func (c *ChanType) ZeroValue() Node { return NilValue() }

// ChanValue is the runtime handle for a safe typed channel.
type ChanValue struct {
	Token  *tokens.Token
	Type   *ChanType
	Handle any
}

func (v *ChanValue) TokenLiteral() string    { return "<chan>" }
func (v *ChanValue) String() string          { return "<chan>" }
func (v *ChanValue) GetToken() *tokens.Token { return v.Token }
func (v *ChanValue) SetType(t TypeAsserter) {
	if ct, ok := t.(*ChanType); ok {
		v.Type = ct
	}
}
func (v *ChanValue) GetType() TypeAsserter {
	if v.Type != nil {
		return v.Type
	}
	return AChanType
}

// SelectCaseType represents `(SelectCase r)` (covariant in r). When ResultType == nil,
// it represents the uninstantiated type constructor `SelectCase`.
type SelectCaseType struct {
	Token      *tokens.Token
	ResultType TypeAsserter
}

func (s *SelectCaseType) String() string {
	if s.ResultType == nil {
		return "SelectCase"
	}
	return fmt.Sprintf("(SelectCase %s)", TypeName(s.ResultType))
}
func (s *SelectCaseType) TokenLiteral() string    { return s.String() }
func (s *SelectCaseType) GetToken() *tokens.Token { return s.Token }
func (s *SelectCaseType) SetType(TypeAsserter)    {}
func (s *SelectCaseType) GetType() TypeAsserter   { return s }
func (s *SelectCaseType) AssertType(node Node) (Node, error) {
	if sv, ok := node.(*SelectCaseValue); ok {
		return sv, nil
	}
	return nil, fmt.Errorf("expected %s", s.String())
}
func (s *SelectCaseType) ConstructType(Node) error {
	return fmt.Errorf("cannot construct %s directly; use on_recv, on_send, or on_after", s.String())
}
func (s *SelectCaseType) ZeroValue() Node { return NilValue() }

// SelectCaseValue is the runtime handle for a typed select branch.
type SelectCaseValue struct {
	Token  *tokens.Token
	Type   *SelectCaseType
	Handle any
}

func (v *SelectCaseValue) TokenLiteral() string    { return "<select-case>" }
func (v *SelectCaseValue) String() string          { return "<select-case>" }
func (v *SelectCaseValue) GetToken() *tokens.Token { return v.Token }
func (v *SelectCaseValue) SetType(t TypeAsserter) {
	if st, ok := t.(*SelectCaseType); ok {
		v.Type = st
	}
}
func (v *SelectCaseValue) GetType() TypeAsserter {
	if v.Type != nil {
		return v.Type
	}
	return ASelectCaseType
}

// AtomType represents `(Atom a)` (invariant in a). When ElementType == nil,
// it represents the uninstantiated type constructor `Atom`.
type AtomType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (a *AtomType) String() string {
	if a.ElementType == nil {
		return "Atom"
	}
	return fmt.Sprintf("(Atom %s)", TypeName(a.ElementType))
}
func (a *AtomType) TokenLiteral() string    { return a.String() }
func (a *AtomType) GetToken() *tokens.Token { return a.Token }
func (a *AtomType) SetType(TypeAsserter)    {}
func (a *AtomType) GetType() TypeAsserter   { return a }
func (a *AtomType) AssertType(node Node) (Node, error) {
	if av, ok := node.(*AtomValue); ok {
		return av, nil
	}
	return nil, fmt.Errorf("expected %s", a.String())
}
func (a *AtomType) ConstructType(Node) error {
	return fmt.Errorf("cannot construct %s directly; use (atom initial_val)", a.String())
}
func (a *AtomType) ZeroValue() Node { return nil }

// AtomValue is the runtime handle for a thread-safe atomic reference cell.
type AtomValue struct {
	Token  *tokens.Token
	Type   *AtomType
	Handle any
}

func (v *AtomValue) TokenLiteral() string    { return "<atom>" }
func (v *AtomValue) String() string          { return "<atom>" }
func (v *AtomValue) GetToken() *tokens.Token { return v.Token }
func (v *AtomValue) SetType(t TypeAsserter) {
	if at, ok := t.(*AtomType); ok {
		v.Type = at
	}
}
func (v *AtomValue) GetType() TypeAsserter {
	if v.Type != nil {
		return v.Type
	}
	return AAtomType
}
