package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newConcTestTypeEnv returns a TypeEnv populated with standard test builtins plus
// the Phase 3 concurrency type constructors, error enums, and primitive function
// signatures (mirroring what core/conc will export in Phase 4/5).
func newConcTestTypeEnv() *TypeEnv {
	env := newTestTypeEnv()
	tok := &tokens.Token{Type: "builtin", Literal: "conc"}

	// Concurrency built-in parameterized types and concrete error enums.
	env.SetReplace("Scope", Binding{Kind: BindType, Type: ast.AScopeType, Def: ast.AScopeType})
	env.SetReplace("Task", Binding{Kind: BindType, Type: ast.ATaskType, Def: ast.ATaskType})
	env.SetReplace("Chan", Binding{Kind: BindType, Type: ast.AChanType, Def: ast.AChanType})
	env.SetReplace("Atom", Binding{Kind: BindType, Type: ast.AAtomType, Def: ast.AAtomType})
	env.SetReplace("SelectCase", Binding{Kind: BindType, Type: ast.ASelectCaseType, Def: ast.ASelectCaseType})

	env.SetReplace("SendError", Binding{
		Kind: BindType,
		Type: ast.SendErrorType(),
		Def:  ast.SendErrorType(),
	})
	env.SetReplace("ChannelClosed", Binding{
		Kind: BindValue,
		Type: ast.SendErrorType(),
		Def:  ast.ChannelClosedValue(),
	})
	env.SetReplace("TimeoutError", Binding{Kind: BindEnumDef, Def: ast.TimeoutErrorDef})
	env.SetReplace("TimedOut", Binding{
		Kind: BindValue,
		Type: ast.TimeoutErrorDef.WildcardType(),
		Def:  ast.TimedOutValue(),
	})
	env.SetReplace("Failed", Binding{
		Kind: BindValue,
		Type: ast.FailedConstructor().Type,
		Def:  ast.FailedConstructor(),
	})

	tvA := &ast.TypeVar{Token: tok, Name: "a"}
	tvE := &ast.TypeVar{Token: tok, Name: "e"}
	tvR := &ast.TypeVar{Token: tok, Name: "r"}

	scopeCallback := &ast.FnType{
		Token:      tok,
		Args:       []ast.TypeAsserter{ast.ScopeOf(tvE)},
		ReturnType: ast.ResultOf(tvA, tvE),
	}

	env.SetReplace("with_scope", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"a", "e"},
			Args:       []ast.TypeAsserter{scopeCallback},
			ReturnType: ast.ResultOf(tvA, tvE),
		},
	})
	env.SetReplace("with_scope_timeout", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"a", "e"},
			Args:       []ast.TypeAsserter{ast.AIntType, scopeCallback},
			ReturnType: ast.ResultOf(tvA, ast.TimeoutErrorOf(tvE)),
		},
	})
	env.SetReplace("chan", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{ast.AIntType},
			ReturnType: ast.ChanOf(tvA),
		},
	})
	env.SetReplace("atom", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{tvA},
			ReturnType: ast.AtomOf(tvA),
		},
	})
	env.SetReplace("on_recv", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"a", "r"},
			Args: []ast.TypeAsserter{
				ast.ChanOf(tvA),
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{ast.OptionOf(tvA)}, ReturnType: tvR},
			},
			ReturnType: ast.SelectCaseOf(tvR),
		},
	})
	env.SetReplace("on_send", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"a", "r"},
			Args: []ast.TypeAsserter{
				ast.ChanOf(tvA),
				tvA,
				&ast.FnType{
					Token:      tok,
					Args:       []ast.TypeAsserter{ast.ResultOf(ast.ANilType, ast.SendErrorType())},
					ReturnType: tvR,
				},
			},
			ReturnType: ast.SelectCaseOf(tvR),
		},
	})
	env.SetReplace("on_after", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"r"},
			Args: []ast.TypeAsserter{
				ast.AIntType,
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{}, ReturnType: tvR},
			},
			ReturnType: ast.SelectCaseOf(tvR),
		},
	})
	env.SetReplace("select_run", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"r"},
			Args: []ast.TypeAsserter{
				ast.SelectCaseOf(tvR),
				&ast.VariadicType{Token: tok, ElementType: ast.SelectCaseOf(tvR)},
			},
			ReturnType: tvR,
		},
	})
	env.SetReplace("with_finally", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Token:      tok,
			TypeParams: []string{"a"},
			Args: []ast.TypeAsserter{
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{}, ReturnType: ast.ANilType},
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{}, ReturnType: tvA},
			},
			ReturnType: tvA,
		},
	})
	return env
}

func checkConcCode(t *testing.T, code string) (ast.TypeAsserter, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors for %s", code)
	_, typ, err := New(nil).Check(p.Program, newConcTestTypeEnv())
	return typ, err
}

func TestConcurrencyBuiltinTypesAndVariance(t *testing.T) {
	t.Run("root TypeEnv stays clean so user code can define Task or Scope", func(t *testing.T) {
		got, err := checkCode(t, `
struct Task {:id Int}
struct Scope {:name Str}
[(Task {:id 1}) (Scope {:name "s"})]
`)
		require.NoError(t, err)
		assert.Equal(t, "[Task Scope]", ast.TypeName(got))
	})

	t.Run("parameterized types parse cleanly and reject missing/extra args", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno f [(Scope Str) (Task Int) (Chan Bool) (SelectCase Str)] Nil
defn f [_ _ _ _]
    Nil
f
`)
		require.NoError(t, err)
		assert.Equal(t, "(Fn [(Scope Str) (Task Int) (Chan Bool) (SelectCase Str)] Nil)", ast.TypeName(got))

		for _, tc := range []struct {
			name    string
			code    string
			wantErr string
		}{
			{"bare Scope", "anno f [Scope] Nil", "generic type Scope expects 1 type argument"},
			{"bare Task", "anno f [Task] Nil", "generic type Task expects 1 type argument"},
			{"bare Chan", "anno f [Chan] Nil", "generic type Chan expects 1 type argument"},
			{"bare SelectCase", "anno f [SelectCase] Nil", "generic type SelectCase expects 1 type argument"},
			{"Chan 2 args", "anno f [(Chan Int Str)] Nil", "Chan type requires 1 type argument"},
			{"Scope 2 args", "anno f [(Scope Int Str)] Nil", "Scope type requires 1 type argument"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkConcCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})

	t.Run("invariance on Chan/Scope and covariance on Task/SelectCase", func(t *testing.T) {
		assert.True(t, ast.IsAssignableTo(ast.ChanOf(ast.AIntType), ast.ChanOf(ast.AIntType)))
		unionIntStr := &ast.Union{Variants: []ast.TypeAsserter{ast.AIntType, ast.AStrType}}
		assert.False(t, ast.IsAssignableTo(ast.ChanOf(ast.AIntType), ast.ChanOf(unionIntStr)))
		assert.False(t, ast.IsAssignableTo(ast.ChanOf(unionIntStr), ast.ChanOf(ast.AIntType)))
		assert.False(t, ast.IsAssignableTo(ast.ScopeOf(ast.AIntType), ast.ScopeOf(unionIntStr)))
		assert.False(t, ast.IsAssignableTo(ast.ScopeOf(unionIntStr), ast.ScopeOf(ast.AIntType)))

		assert.True(t, ast.IsAssignableTo(ast.TaskOf(ast.AIntType), ast.TaskOf(unionIntStr)))
		assert.False(t, ast.IsAssignableTo(ast.TaskOf(unionIntStr), ast.TaskOf(ast.AIntType)))
		assert.True(t, ast.IsAssignableTo(ast.SelectCaseOf(ast.AIntType), ast.SelectCaseOf(unionIntStr)))
		assert.False(t, ast.IsAssignableTo(ast.SelectCaseOf(unionIntStr), ast.SelectCaseOf(ast.AIntType)))
	})

	t.Run("struct fields with concurrency handles require explicit initialization", func(t *testing.T) {
		_, err := checkConcCode(t, `
struct Worker {:jobs (Chan Str)}
Worker {}
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required field :jobs (type (Chan Str) has no default value)")
	})

	t.Run("ChannelClosed and TimeoutError support built-in Eq", func(t *testing.T) {
		got, err := checkConcCode(t, `
def c1 (ChannelClosed.= ChannelClosed)
anno mk_te [Bool] (TimeoutError Str)
defn mk_te [b]
    if b TimedOut (Failed "oops")
def c2 ((mk_te true).= (mk_te false))
[c1 c2]
`)
		require.NoError(t, err)
		assert.Equal(t, "[Bool Bool]", ast.TypeName(got))
	})
}

func TestChannelConstructionAndMethodsTypechecking(t *testing.T) {
	t.Run("explicit ((Chan T) cap) and bidirectional (chan cap) both work", func(t *testing.T) {
		got, err := checkConcCode(t, `
struct Server {:jobs (Chan Str)}

anno make_queue [] (Chan Str)
defn make_queue []
    chan 16

anno accept_chan [(Chan Int)] (Option Int)
defn accept_chan [ch]
    ch.recv

def q1 ((Chan Str) 10)
def q2 (make_queue)
def srv (Server {:jobs (chan 4)})
def sent (q1.send "hello")
def got_opt (q2.recv)
def closed_nil (q1.close)
def arg_inf (accept_chan (chan 0))
[q1 q2 (srv :jobs) sent got_opt closed_nil arg_inf]
`)
		require.NoError(t, err)
		assert.Equal(t, "[(Chan Str) (Chan Str) (Chan Str) (Result Nil SendError) (Option Str) Nil (Option Int)]", ast.TypeName(got))
	})

	t.Run("rejects unannotated chan, bad capacity, bad send type, and direct Scope/Task construction", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "unconstrained chan 10",
				code:    `chan 10`,
				wantErr: "chan: cannot infer return type",
			},
			{
				name:    "non-Int capacity",
				code:    `((Chan Str) "ten")`,
				wantErr: "channel capacity must be Int, got Str",
			},
			{
				name:    "wrong element type sent to channel",
				code:    "def ch ((Chan Str) 1)\nch.send 42",
				wantErr: "Chan.send: argument 2: expected Str, got Int",
			},
			{
				name:    "cannot construct Scope directly",
				code:    `((Scope Str) 1)`,
				wantErr: "cannot construct (Scope Str) directly",
			},
			{
				name:    "cannot construct Task directly",
				code:    `((Task Int) 1)`,
				wantErr: "cannot construct (Task Int) directly",
			},
			{
				name:    "cannot construct SelectCase directly",
				code:    `((SelectCase Int) 1)`,
				wantErr: "cannot construct (SelectCase Int) directly",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkConcCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})

	t.Run("unbound inherent methods resolve on Scope, Task, and Chan", func(t *testing.T) {
		got, err := checkConcCode(t, `
def f_send Chan.send
def f_recv Chan.recv
def f_close Chan.close
def f_spawn Scope.spawn
def f_cancel Scope.cancel
def f_await Task.await
def ch ((Chan Int) 1)
[ (f_send ch 7) (f_recv ch) (f_close ch) ]
`)
		require.NoError(t, err)
		assert.Equal(t, "[(Result Nil SendError) (Option Int) Nil]", ast.TypeName(got))
	})
}

func TestScopeCallbackTypeInference(t *testing.T) {
	t.Run("annotated defn with with_scope and Result.map_err tagged errors", func(t *testing.T) {
		got, err := checkConcCode(t, `
enum DashErr
    UserFailed Str
    OrdersFailed Int

anno fetch_user [Int] (Result Str Str)
defn fetch_user [id]
    Ok (id.to_str)

anno fetch_orders [Int] (Result Int Int)
defn fetch_orders [id]
    Ok id

anno load_dashboard [Int] (Result [Str Int] DashErr)
defn load_dashboard [id]
    with_scope
        fn [s]
            def u (s.spawn (fn [] ((fetch_user id).map_err UserFailed)))
            def o (s.spawn (fn [] ((fetch_orders id).map_err OrdersFailed)))
            Ok [(u.await) (o.await)]

load_dashboard 7
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result [Str Int] DashErr)", ast.TypeName(got))
	})

	t.Run("annotated defn with with_scope_timeout infers TimeoutError e", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno work [] (Result Int Str)
defn work []
    Ok 42

anno timed [] (Result Int (TimeoutError Str))
defn timed []
    with_scope_timeout 2000
        fn [s]
            def t (s.spawn (fn [] (work)))
            Ok (t.await)

timed
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int (TimeoutError Str))", ast.TypeName(got))
	})

	t.Run("unannotated top-level with_scope infers error type from s.spawn and let __scope s", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno fetch [Int] (Result Int Str)
defn fetch [n]
    if (n.= 0) (Error "zero") (Ok n)

with_scope
    fn [s]
        def __scope s
        def t1 (__scope.spawn (fn [] (fetch 1)))
        def t2 (__scope.spawn (fn [] (fetch 2)))
        Ok ((t1.await).+ (t2.await))
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int Str)", ast.TypeName(got))
	})

	t.Run("macro-style parenthesized with_scope expansion also infers cleanly", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno fetch [Int] (Result Int Str)
defn fetch [n]
    if (n.= 0) (Error "zero") (Ok n)

(with_scope (fn [__scope] (def t1 (__scope.spawn (fn [] (fetch 1)))) (Ok (t1.await))))
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int Str)", ast.TypeName(got))
	})

	t.Run("unannotated with_scope supports pure/infallible, try_spawn, and error-only spawns", func(t *testing.T) {
		gotPure, err := checkConcCode(t, `
with_scope
    fn [s]
        def t (s.spawn (fn [] (Ok (1.+ 2))))
        Ok (t.await)
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int _)", ast.TypeName(gotPure))

		gotTry, err := checkConcCode(t, `
anno risky [] (Result Int Str)
defn risky []
    Error "nonfatal"

with_scope
    fn [s]
        def t (s.spawn (fn [] (Ok (risky))))
        Ok ((t.await).unwrap_or 0)
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int _)", ast.TypeName(gotTry))

		gotErrOnly, err := checkConcCode(t, `
with_scope
    fn [s]
        def _ (s.spawn (fn [] (Error "boom")))
        Ok Nil
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Nil Str)", ast.TypeName(gotErrOnly))
	})

	t.Run("unannotated with_scope infers error type via monomorphic helper taking (Scope e)", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno start_worker [(Scope Str)] (Task Int)
defn start_worker [s]
    s.spawn (fn [] (Ok 10))

with_scope
    fn [s]
        def t1 (start_worker s)
        def t2 (s.spawn (fn [] (if true (Ok 20) (Error "bad"))))
        Ok ((t1.await).+ (t2.await))
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int Str)", ast.TypeName(got))
	})

	t.Run("nested scopes keep independent error types", func(t *testing.T) {
		got, err := checkConcCode(t, `
with_scope
    fn [outer]
        def t_outer (outer.spawn (fn [] (if true (Ok 1) (Error "outer_err"))))
        def inner_res
            with_scope
                fn [inner]
                    def t_inner (inner.spawn (fn [] (if true (Ok 2) (Error 99))))
                    Ok (t_inner.await)
        Ok [(t_outer.await) inner_res]
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result [Int (Result Int Int)] Str)", ast.TypeName(got))
	})

	t.Run("rejects mismatched sibling errors, helper mismatch, and non-Result bodies", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name: "mismatched sibling spawn error types in unannotated scope",
				code: `
with_scope
    fn [s]
        def _ (s.spawn (fn [] (Error "str_err")))
        def _ (s.spawn (fn [] (Error 42)))
        Ok Nil
`,
				wantErr: "expected Str, got Int",
			},
			{
				name: "helper pins scope error type and later spawn violates it",
				code: `
anno start_worker [(Scope Str)] (Task Int)
defn start_worker [s]
    s.spawn (fn [] (Ok 1))

with_scope
    fn [s]
        def _ (start_worker s)
        def _ (s.spawn (fn [] (Error 42)))
        Ok Nil
`,
				wantErr: "expected Str, got Int",
			},
			{
				name: "body returns Error incompatible with spawn error type",
				code: `
with_scope
    fn [s]
        def _ (s.spawn (fn [] (Error "str_err")))
        Error 42
`,
				wantErr: "expected Str, got Int",
			},
			{
				name: "scope body does not return Result",
				code: `
with_scope
    fn [s]
        42
`,
				wantErr: "expected (Result",
			},
			{
				name: "spawn thunk does not return Result",
				code: `
with_scope
    fn [s]
        def _ (s.spawn (fn [] 42))
        Ok Nil
`,
				wantErr: "expected (Result",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkConcCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}

func TestSelectAndWithFinallyTypechecking(t *testing.T) {
	t.Run("on_recv, on_send, on_after, select_run, and with_finally infer cleanly", func(t *testing.T) {
		got, err := checkConcCode(t, `
def rx ((Chan Str) 1)
def tx ((Chan Int) 1)

def chosen
    select_run
        on_recv rx
            fn [opt]
                match opt
                    None
                        "closed"
                    (Some msg)
                        msg
        on_send tx 42
            fn [res]
                match res
                    (Ok _)
                        "sent"
                    (Error _)
                        "tx-closed"
        on_after 100 (fn [] "timeout")

def cleaned
    with_finally (fn [] (tx.close)) (fn [] (40.+ 2))

[chosen cleaned]
`)
		require.NoError(t, err)
		assert.Equal(t, "[Str Int]", ast.TypeName(got))
	})

	t.Run("with_finally rejects non-Nil cleanup thunk", func(t *testing.T) {
		_, err := checkConcCode(t, `
def tx ((Chan Int) 1)
with_finally (fn [] (tx.send 0)) (fn [] 42)
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected (Fn [] Nil), got (Fn [] (Result Nil SendError))")
	})

	t.Run("select_run rejects mismatched branch return types", func(t *testing.T) {
		_, err := checkConcCode(t, `
def rx ((Chan Str) 1)
select_run
    on_recv rx (fn [_] "str")
    on_after 10 (fn [] 42)
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Str, got Int")
	})
}
