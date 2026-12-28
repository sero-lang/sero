// Package repl implements sero's interactive read-eval-print loop.
//
// Start picks a mode:
//   - TTY: a raw-terminal multi-line editor (Editor) with cumulative "[N] " line
//     prompts that match diagnostic line:col locations, 4-space auto-indent,
//     smart Tab / Shift+Tab / Backspace, bracketed paste and block-level history.
//   - Non-TTY (piped stdin): reads whole blocks and tracks exact input lines.
//
// Session (NewSession) holds the env, pre-loaded with builtins (including prelude
// Option/Result/Utf8Error, Eq, ToStr) and the core exports cond, ->, ->>, and, or,
// derive, format, try, Empty.
// EvalInput/EvalInputAt parse with
// the cumulative start line and evaluate through evalStaged, which runs the
// 3-phase pipeline in an isolated child frame and commits on success. This is
// what allows top-level redefinition in the REPL only (the core evaluator and
// typechecker stay strict).
//
// File map:
//
//	repl.go      Session, NewSession, EvalInput(At), non-TTY loop, Start(WithVersion)
//	redefine.go  staged evaluation + commit (top-level redefinition, impl restaging)
//	editor.go    Editor.ReadExpression: the interactive read loop
//	buffer.go    2D rune buffer and editing operations
//	indent.go    auto-indent / block-open heuristics (comments, commas, delimiters)
//	keys.go      terminal key decoding (escape sequences, bracketed paste)
//	render.go    flicker-free ANSI rendering with aligned prompts
//	history.go   block history with draft preservation and file persistence
//	format.go    FormatValue / FormatResult / FormatBanner for REPL display
package repl
