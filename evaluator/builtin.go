package evaluator

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

type Reducer func(ast.Node, ast.Node) ast.Node

// LoadBuiltinTypes loads type definitions from core/types module.
// Returns a map of type names to TypeAsserter, or error if loading fails.
func LoadBuiltinTypes() (map[string]ast.TypeAsserter, error) {
	module, err := LoadModule("core/types")
	if err != nil {
		return nil, fmt.Errorf("failed to load core/types: %w", err)
	}

	types := make(map[string]ast.TypeAsserter)
	for name, export := range module.Exports {
		if ta, ok := export.(ast.TypeAsserter); ok {
			types[name] = ta
		}
	}
	return types, nil
}

func appendList(list ast.Node, item ast.Node) (ast.Node, error) {
	// fmt.Println("-------->", list, item)
	l, ok := list.(*ast.List)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: "expected a list",
			Token:    item.GetToken(),
		}
	}
	i, ok := item.(*ast.List)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: "expected a list",
			Token:    item.GetToken(),
		}
	}
	l.Value = append(l.Value, i.Value...)
	return l, nil
}

func Append(l *ast.List) (ast.Node, error) {
	firstNode := ast.Car(l)
	firstParam, ok := firstNode.(*ast.List)
	if !ok {
		return nil, fmt.Errorf("expected error")
	}
	final := &ast.List{Type: ast.AListType}
	for _, node := range firstParam.Value {
		el, ok := node.(*ast.List)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a list",
				Token:    node.GetToken(),
			}
		}

		final.Value = append(final.Value, el.Value...)
	}
	return final, nil
}

// TODO: split this into type based functions
func Equal(params *ast.List) (ast.Node, error) {
	val := &ast.Boolean{Value: false, Type: ast.ABoolType}
	first := ast.Car(params)
	second := ast.Car(ast.Cdr(params))

	switch a := first.(type) {
	case *ast.Number:
		b, ok := second.(*ast.Number)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value, Type: ast.ABoolType}, nil
	case *ast.String:
		b, ok := second.(*ast.String)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value, Type: ast.ABoolType}, nil
	case *ast.Boolean:
		b, ok := second.(*ast.Boolean)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value, Type: ast.ABoolType}, nil
	case *ast.Nil:
		_, ok := second.(*ast.Nil)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: true, Type: ast.ABoolType}, nil
	case *ast.Keyword:
		b, ok := second.(*ast.Keyword)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value, Type: ast.ABoolType}, nil
	case *ast.Symbol:
		b, ok := second.(*ast.Symbol)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value, Type: ast.ABoolType}, nil
	}
	return val, nil
}

// func Add(params *ast.List, env *ast.Environment) (ast.Node, error) {
// return evalReduce(ast.Add, params, &ast.Number{Value: 0})
// }

// func Sub(params *ast.List, env *ast.Environment) (ast.Node, error) {
// 	val, err := Eval(ast.Car(params), env, nil)
// 	if err != nil {
// 		return nil, err
// 	}
// 	return evalReduce(ast.Sub, ast.Cdr(params), val)
// }

func Concat(params *ast.List) (ast.Node, error) {
	final := &ast.String{Value: "", Type: ast.AStrType}
	for _, node := range ast.Car(params).(*ast.List).Value {
		val, ok := node.(*ast.String)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a string",
				Token:    node.GetToken(),
			}
		}
		final.Value += val.Value
	}
	return final, nil
}

func evalReduce(reducer Reducer, list *ast.List, start ast.Node) (ast.Node, error) {
	acc := start
	for _, node := range list.Value {
		acc = reducer(acc, node)
	}
	return acc, nil
}

func Car(l *ast.List) (ast.Node, error) {
	first := ast.Car(l).(*ast.List)
	return ast.Car(first), nil
}

func Cdr(l *ast.List) (ast.Node, error) {
	first := ast.Car(l).(*ast.List)
	return ast.Cdr(first), nil
}

func Cons(l *ast.List) (ast.Node, error) {
	return ast.Cons(ast.Car(l), ast.Car(ast.Cdr(l)).(*ast.List)), nil
}

func stringifyNodes(nodes []ast.Node) *ast.String {
	final := &ast.String{Value: "", Type: ast.AStrType}
	for _, node := range nodes {
		final.Value += node.String()
	}
	return final
}

func Str(l *ast.List) (ast.Node, error) {
	return stringifyNodes(ast.Car(l).(*ast.List).Value), nil
}

func Print(l *ast.List) (ast.Node, error) {
	fmt.Print(stringifyNodes(ast.Car(l).(*ast.List).Value))
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}

func Println(l *ast.List) (ast.Node, error) {
	fmt.Println(stringifyNodes(ast.Car(l).(*ast.List).Value))
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}

func Add(l *ast.List) (ast.Node, error) {
	final := &ast.Number{Value: 0, Type: ast.AIntType}
	for _, node := range ast.Car(l).(*ast.List).Value {
		val, ok := node.(*ast.Number)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a number",
				Token:    node.GetToken(),
			}
		}
		final.Value += val.Value
	}
	return final, nil
}

// Exec executes a shell command and returns ExecResult.
// On success, returns StdOut wrapped in ExecResult.
// On failure, returns ExecErr [ExitCode StdErr] wrapped in ExecResult.
// Usage:
//
//	exec "echo hello" {}
//	exec "echo hello" {:dir "/tmp" :env ["KEY" "value"]}
func Exec(l *ast.List, builtinTypes map[string]ast.TypeAsserter) (ast.Node, error) {
	// Get the command string from the first argument
	cmdArg := ast.Car(l)
	cmdStr, ok := cmdArg.(*ast.String)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: fmt.Sprintf("exec: expected a string, got %T", cmdArg),
			Token:    cmdArg.GetToken(),
		}
	}

	// Get config (2nd argument - ExecConfig struct with zero values filled)
	configArg := ast.Car(ast.Cdr(l))
	config, ok := configArg.(*ast.Struct)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: fmt.Sprintf("exec: expected ExecConfig struct, got %T", configArg),
			Token:    configArg.GetToken(),
		}
	}

	var workDir string
	var envVars []string

	// Extract :dir (empty string means use current dir)
	if dirEntry, exists := config.Entries[":dir"]; exists {
		if dirStr, ok := dirEntry.Value.(*ast.String); ok && dirStr.Value != "" {
			workDir = dirStr.Value
		}
	}

	// Extract :env as ["KEY" "value" "KEY2" "value2"]
	if envEntry, exists := config.Entries[":env"]; exists {
		if envVec, ok := envEntry.Value.(*ast.Vector); ok {
			for _, item := range envVec.Value {
				if str, ok := item.(*ast.String); ok {
					envVars = append(envVars, str.Value)
				}
			}
		}
	}

	// Execute via shell: sh -c "command"
	cmd := exec.Command("sh", "-c", cmdStr.Value)

	if workDir != "" {
		cmd.Dir = workDir
	}

	if len(envVars) > 0 {
		// Convert ["KEY", "value", "KEY2", "value2"] to ["KEY=value", "KEY2=value2"]
		cmd.Env = os.Environ() // Start with current environment
		for i := 0; i < len(envVars)-1; i += 2 {
			cmd.Env = append(cmd.Env, envVars[i]+"="+envVars[i+1])
		}
	}

	output, err := cmd.CombinedOutput()

	if err != nil {
		// Try to get exit code from the error
		exitCode := 1
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}

		// Create ExitCode typed value
		exitCodeVal := &ast.Number{
			Value: int64(exitCode),
			Token: &tokens.Token{Type: "number", Literal: fmt.Sprintf("%d", exitCode)},
		}
		builtinTypes["ExitCode"].ConstructType(exitCodeVal)

		// Create StdErr typed value
		stderrVal := &ast.String{
			Value: string(output),
			Token: &tokens.Token{Type: "string", Literal: string(output)},
		}
		builtinTypes["StdErr"].ConstructType(stderrVal)

		// Create ExecErr tuple [ExitCode StdErr]
		execErrVec := &ast.Vector{
			Token: &tokens.Token{Type: "vector", Literal: "[]"},
			Value: []ast.Node{exitCodeVal, stderrVal},
		}
		builtinTypes["ExecErr"].ConstructType(execErrVec)

		// Wrap in ExecResult
		builtinTypes["ExecResult"].ConstructType(execErrVec)
		return execErrVec, nil
	}

	// Success: wrap stdout in StdOut, then ExecResult
	stdoutVal := &ast.String{
		Value: string(output),
		Token: &tokens.Token{Type: "string", Literal: string(output)},
	}
	builtinTypes["StdOut"].ConstructType(stdoutVal)
	builtinTypes["ExecResult"].ConstructType(stdoutVal)
	return stdoutVal, nil
}

func LoadBuiltins(env *ast.Environment) (*ast.Environment, error) {
	// to prevent circular initialization
	ast.ConnectCircularReferences()

	// Load Lisp-defined types for builtins
	builtinTypes, err := LoadBuiltinTypes()
	if err != nil {
		return nil, fmt.Errorf("LoadBuiltins: %w", err)
	}

	tvA := &ast.TypeVar{Token: &tokens.Token{Literal: "a"}, Name: "a"}
	listOfA := &ast.ListType{Token: &tokens.Token{Literal: "List"}, ElementType: tvA}
	maybeOfA := &ast.Union{Token: &tokens.Token{Literal: "Union"}, Variants: []ast.TypeAsserter{ast.ANilType, tvA}}

	env.Set("append", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "append"},
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: listOfA,
				},
			},
			ReturnType: listOfA,
		},
		EvalFn: Append,
	})
	env.Set("=", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "="},
		EvalFn: Equal,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				ast.ExpType,
				ast.ExpType,
			},
			ReturnType: ast.ABoolType,
		},
	})
	// list
	env.Set("car", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "car"},
		EvalFn: Car,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{listOfA},
			ReturnType: maybeOfA,
		},
	})
	env.Set("cdr", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cdr"},
		EvalFn: Cdr,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{listOfA},
			ReturnType: listOfA,
		},
	})
	env.Set("cons", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cons"},
		EvalFn: Cons,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{tvA, listOfA},
			ReturnType: listOfA,
		},
	})
	// string
	// type concat (Fn [..Str] Str)
	env.Set("concat", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "concat"},
		EvalFn: Concat,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AStrType,
				},
			},
			ReturnType: ast.AStrType,
		},
	})
	env.Set("str", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "str"},
		EvalFn: Str,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.ExpType,
				},
			},
			ReturnType: ast.AStrType,
		},
	})
	env.Set("print", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "print"},
		EvalFn: Print,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.ExpType,
				},
			},
			ReturnType: ast.ANilType,
		},
	})
	env.Set("println", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "println"},
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.ExpType,
				},
			},
			ReturnType: ast.ANilType,
		},
		EvalFn: Println,
	})
	// match
	env.Set("+", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "+"},
		EvalFn: Add,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AIntType,
				},
			},
			ReturnType: ast.AIntType,
		},
	})
	// exec - executes a shell command
	// Type from Lisp: (Fn [Str ExecConfig] ExecResult)
	execType, ok := builtinTypes["Exec"]
	if !ok {
		return nil, fmt.Errorf("LoadBuiltins: missing Exec type definition in core/types")
	}
	env.Set("exec", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "exec"},
		EvalFn: func(l *ast.List) (ast.Node, error) {
			return Exec(l, builtinTypes)
		},
		Type: execType,
	})
	// map, reduce, filter
	return env, nil
}
