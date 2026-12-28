package repl

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/ast"
)

// FormatValue pretty-prints a runtime AST node for REPL display without mutating
// or changing the existing ast.Node.String() behavior relied on by tests.
func FormatValue(node ast.Node) string {
	if node == nil {
		return "Nil"
	}
	switch v := node.(type) {
	case *ast.Nil:
		return "Nil"
	case *ast.String:
		return strconv.Quote(v.Value)
	case *ast.Bytes:
		return v.String()
	case *ast.Number:
		return v.String()
	case *ast.Float:
		return v.String()
	case *ast.Boolean:
		return v.String()
	case *ast.Symbol:
		return v.String()
	case *ast.Keyword:
		return v.String()
	case *ast.Vector:
		parts := make([]string, len(v.Value))
		for i, elem := range v.Value {
			parts[i] = FormatValue(elem)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case *ast.List:
		if len(v.Value) == 0 {
			return "()"
		}
		parts := make([]string, len(v.Value))
		for i, elem := range v.Value {
			parts[i] = FormatValue(elem)
		}
		return "( " + strings.Join(parts, " ") + " )"
	case *ast.Struct:
		keys := make([]string, 0, len(v.Entries))
		for k := range v.Entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			entry := v.Entries[k]
			parts = append(parts, entry.Key.String()+" "+FormatValue(entry.Value))
		}
		return "{" + strings.Join(parts, " ") + "}"
	case *ast.Map:
		if v.Size == 0 {
			return "Map{}"
		}
		parts := make([]string, 0, v.Size)
		for _, bucket := range v.Buckets {
			for _, entry := range bucket {
				parts = append(parts, FormatValue(entry.Key)+" "+FormatValue(entry.Value))
			}
		}
		sort.Strings(parts)
		return "Map{" + strings.Join(parts, " ") + "}"
	case *ast.Fn:
		if v.Name != "" {
			return fmt.Sprintf("<fn %s>", v.Name)
		}
		return "<fn>"
	case *ast.BuiltIn:
		return fmt.Sprintf("<builtin %s>", v.TokenLiteral())
	case *ast.Macro:
		return fmt.Sprintf("<macro %s>", v.Name.String())
	case *ast.Protocol:
		return fmt.Sprintf("<protocol %s>", v.Name.Value)
	case *ast.ProtocolFn:
		return fmt.Sprintf("<protocol-fn %s.%s>", v.Protocol.Name.Value, v.Name)
	case *ast.PartialFn:
		return fmt.Sprintf("<fn %s>", v.Name)
	case *ast.NominalValue:
		return fmt.Sprintf("(%s %s)", v.Def.Name.Value, FormatValue(v.Value))
	case *ast.NominalDef:
		if v.IsStruct {
			return fmt.Sprintf("<struct %s>", v.Name.Value)
		}
		return fmt.Sprintf("<type %s>", v.Name.Value)
	case *ast.EnumValue:
		if len(v.Args) == 0 {
			return v.Variant
		}
		parts := make([]string, len(v.Args))
		for i, a := range v.Args {
			parts[i] = FormatValue(a)
		}
		return fmt.Sprintf("(%s %s)", v.Variant, strings.Join(parts, " "))
	case *ast.EnumDef:
		return fmt.Sprintf("<enum %s>", v.Name.Value)
	case *ast.EnumConstructor:
		return fmt.Sprintf("<variant %s.%s>", v.Def.Name.Value, v.Variant.Name)
	case *ast.TypeAlias:
		return fmt.Sprintf("<alias %s>", v.Name.Value)
	case *ast.Module:
		return fmt.Sprintf("<module %s>", v.String())
	default:
		if ta, ok := node.(ast.TypeAsserter); ok {
			return ast.TypeName(ta)
		}
		return node.String()
	}
}

// FormatResult formats an evaluated REPL value together with its inferred static type.
// For compile-time definition nodes (types, protocols, macros, modules) the type suffix
// is omitted when it would be redundant.
func FormatResult(val ast.Node, staticType ast.TypeAsserter) string {
	valStr := FormatValue(val)
	if staticType == nil {
		return valStr
	}
	switch val.(type) {
	case *ast.Protocol, *ast.NominalDef, *ast.EnumDef, *ast.TypeAlias, *ast.Macro, *ast.Module:
		return valStr
	}
	if _, isTypeAsserter := val.(ast.TypeAsserter); isTypeAsserter {
		return valStr
	}
	typeStr := ast.TypeName(staticType)
	if typeStr == "" || typeStr == "<nil>" {
		return valStr
	}
	return fmt.Sprintf("%s : %s", valStr, typeStr)
}

// FormatBanner builds the plain-text startup banner displayed when launching
// the interactive TTY REPL. When pkgName is non-empty, it includes the active
// package path from pkg.xdn.
func FormatBanner(version, pkgName string) string {
	ver := strings.TrimSpace(version)
	if ver == "" {
		ver = "dev"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Sero %s (alpha)\n", ver)
	if pkg := strings.TrimSpace(pkgName); pkg != "" {
		fmt.Fprintf(&sb, "Package: %s\n", pkg)
	}
	sb.WriteString("Alt+Enter for newline, Ctrl+C to cancel, Ctrl+D to exit.\n")
	return sb.String()
}
