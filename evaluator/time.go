package evaluator

import (
	"fmt"
	"net/http"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// monoEpoch anchors Go's monotonic clock for core/time.monotonic_now so Mono
// values are strictly monotonic nanoseconds elapsed since process startup.
var monoEpoch = time.Now()

func init() {
	RegisterNativeModulePreloader("core/time", preloadCoreTime)
}

func preloadCoreTime(modEnv *ast.Environment) error {
	tok := &tokens.Token{Type: "builtin", Literal: "time"}
	pairIntInt := &ast.VecLiteralType{
		Token:       tok,
		ElementType: []ast.TypeAsserter{ast.AIntType, ast.AIntType},
	}
	resPairStr := ast.ResultOf(pairIntInt, ast.AStrType)

	reg := func(name string, args []ast.TypeAsserter, ret ast.TypeAsserter, fn func(*ast.List) (ast.Node, error)) error {
		t := &tokens.Token{Type: "builtin", Literal: name}
		_, err := modEnv.Set(name, &ast.BuiltIn{
			Token:  t,
			EvalFn: fn,
			Type: &ast.FnType{
				Token:      t,
				Args:       args,
				ReturnType: ret,
			},
		})
		return err
	}

	if err := reg("__time_now", nil, pairIntInt, timeNowBuiltin); err != nil {
		return err
	}
	if err := reg("__time_mono_now", nil, ast.AIntType, timeMonoNowBuiltin); err != nil {
		return err
	}
	if err := reg("__time_from_unix_millis", []ast.TypeAsserter{ast.AIntType}, pairIntInt, timeFromUnixMillisBuiltin); err != nil {
		return err
	}
	if err := reg("__time_from_unix_nanos", []ast.TypeAsserter{ast.AIntType}, pairIntInt, timeFromUnixNanosBuiltin); err != nil {
		return err
	}
	if err := reg("__time_unix_millis", []ast.TypeAsserter{ast.AIntType, ast.AIntType}, ast.AIntType, timeUnixMillisBuiltin); err != nil {
		return err
	}
	if err := reg("__time_unix_nanos", []ast.TypeAsserter{ast.AIntType, ast.AIntType}, ast.AIntType, timeUnixNanosBuiltin); err != nil {
		return err
	}
	if err := reg("__time_add", []ast.TypeAsserter{ast.AIntType, ast.AIntType, ast.AIntType}, pairIntInt, timeAddBuiltin); err != nil {
		return err
	}
	if err := reg("__time_diff", []ast.TypeAsserter{ast.AIntType, ast.AIntType, ast.AIntType, ast.AIntType}, ast.AIntType, timeDiffBuiltin); err != nil {
		return err
	}
	if err := reg("__time_format_rfc3339", []ast.TypeAsserter{ast.AIntType, ast.AIntType}, ast.AStrType, timeFormatRFC3339Builtin); err != nil {
		return err
	}
	if err := reg("__time_parse_rfc3339", []ast.TypeAsserter{ast.AStrType}, resPairStr, timeParseRFC3339Builtin); err != nil {
		return err
	}
	if err := reg("__time_format_http_date", []ast.TypeAsserter{ast.AIntType, ast.AIntType}, ast.AStrType, timeFormatHTTPDateBuiltin); err != nil {
		return err
	}
	if err := reg("__time_parse_http_date", []ast.TypeAsserter{ast.AStrType}, resPairStr, timeParseHTTPDateBuiltin); err != nil {
		return err
	}
	if err := reg("__time_format_duration", []ast.TypeAsserter{ast.AIntType}, ast.AStrType, timeFormatDurationBuiltin); err != nil {
		return err
	}
	return nil
}

func makeSecNsecPair(t time.Time) *ast.Vector {
	u := t.UTC()
	tok := &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	return &ast.Vector{
		Token: tok,
		Value: []ast.Node{intNode(u.Unix()), intNode(int64(u.Nanosecond()))},
		Type: &ast.VecLiteralType{
			Token:       tok,
			ElementType: []ast.TypeAsserter{ast.AIntType, ast.AIntType},
		},
	}
}

func extractIntArg(l *ast.List, idx int, fnName string) (int64, error) {
	if idx >= len(l.Value) {
		return 0, fmt.Errorf("%s: missing argument %d", fnName, idx+1)
	}
	n, ok := l.Value[idx].(*ast.Number)
	if !ok {
		return 0, &EvalError{Token: l.Value[idx].GetToken(), ErrorMsg: fmt.Sprintf("%s: expected Int, got %s", fnName, ast.DescribeValueType(l.Value[idx]))}
	}
	return n.Value, nil
}

func timeNowBuiltin(_ *ast.List) (ast.Node, error) {
	return makeSecNsecPair(time.Now()), nil
}

func timeMonoNowBuiltin(_ *ast.List) (ast.Node, error) {
	return intNode(int64(time.Since(monoEpoch))), nil
}

func timeFromUnixMillisBuiltin(l *ast.List) (ast.Node, error) {
	ms, err := extractIntArg(l, 0, "__time_from_unix_millis")
	if err != nil {
		return nil, err
	}
	return makeSecNsecPair(time.UnixMilli(ms)), nil
}

func timeFromUnixNanosBuiltin(l *ast.List) (ast.Node, error) {
	ns, err := extractIntArg(l, 0, "__time_from_unix_nanos")
	if err != nil {
		return nil, err
	}
	return makeSecNsecPair(time.Unix(0, ns)), nil
}

func timeUnixMillisBuiltin(l *ast.List) (ast.Node, error) {
	sec, err := extractIntArg(l, 0, "__time_unix_millis")
	if err != nil {
		return nil, err
	}
	nsec, err := extractIntArg(l, 1, "__time_unix_millis")
	if err != nil {
		return nil, err
	}
	return intNode(time.Unix(sec, nsec).UTC().UnixMilli()), nil
}

func timeUnixNanosBuiltin(l *ast.List) (ast.Node, error) {
	sec, err := extractIntArg(l, 0, "__time_unix_nanos")
	if err != nil {
		return nil, err
	}
	nsec, err := extractIntArg(l, 1, "__time_unix_nanos")
	if err != nil {
		return nil, err
	}
	return intNode(time.Unix(sec, nsec).UTC().UnixNano()), nil
}

func timeAddBuiltin(l *ast.List) (ast.Node, error) {
	sec, err := extractIntArg(l, 0, "__time_add")
	if err != nil {
		return nil, err
	}
	nsec, err := extractIntArg(l, 1, "__time_add")
	if err != nil {
		return nil, err
	}
	delta, err := extractIntArg(l, 2, "__time_add")
	if err != nil {
		return nil, err
	}
	return makeSecNsecPair(time.Unix(sec, nsec).UTC().Add(time.Duration(delta))), nil
}

func timeDiffBuiltin(l *ast.List) (ast.Node, error) {
	sec2, err := extractIntArg(l, 0, "__time_diff")
	if err != nil {
		return nil, err
	}
	nsec2, err := extractIntArg(l, 1, "__time_diff")
	if err != nil {
		return nil, err
	}
	sec1, err := extractIntArg(l, 2, "__time_diff")
	if err != nil {
		return nil, err
	}
	nsec1, err := extractIntArg(l, 3, "__time_diff")
	if err != nil {
		return nil, err
	}
	t2 := time.Unix(sec2, nsec2).UTC()
	t1 := time.Unix(sec1, nsec1).UTC()
	return intNode(int64(t2.Sub(t1))), nil
}

func timeFormatRFC3339Builtin(l *ast.List) (ast.Node, error) {
	sec, err := extractIntArg(l, 0, "__time_format_rfc3339")
	if err != nil {
		return nil, err
	}
	nsec, err := extractIntArg(l, 1, "__time_format_rfc3339")
	if err != nil {
		return nil, err
	}
	return strNode(time.Unix(sec, nsec).UTC().Format(time.RFC3339Nano)), nil
}

func timeParseRFC3339Builtin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	s, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("__time_parse_rfc3339: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	t, err := time.Parse(time.RFC3339Nano, s.Value)
	if err != nil {
		return ast.ErrorValue(strNode(err.Error())), nil
	}
	return ast.OkValue(makeSecNsecPair(t)), nil
}

func timeFormatHTTPDateBuiltin(l *ast.List) (ast.Node, error) {
	sec, err := extractIntArg(l, 0, "__time_format_http_date")
	if err != nil {
		return nil, err
	}
	nsec, err := extractIntArg(l, 1, "__time_format_http_date")
	if err != nil {
		return nil, err
	}
	return strNode(time.Unix(sec, nsec).UTC().Format(http.TimeFormat)), nil
}

func timeParseHTTPDateBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	s, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("__time_parse_http_date: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	t, err := http.ParseTime(s.Value)
	if err != nil {
		return ast.ErrorValue(strNode(err.Error())), nil
	}
	return ast.OkValue(makeSecNsecPair(t)), nil
}

func timeFormatDurationBuiltin(l *ast.List) (ast.Node, error) {
	ns, err := extractIntArg(l, 0, "__time_format_duration")
	if err != nil {
		return nil, err
	}
	return strNode(time.Duration(ns).String()), nil
}
