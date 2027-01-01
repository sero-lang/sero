---
layout: home

hero:
  name: Sero
  text: Statically typed Lisp, without the parens.
  tagline: 4-space indentation replaces outer parentheses — designed in Go for building type-safe internal DSLs, automation tools, and scripts. (Alpha)
  actions:
    - theme: brand
      text: Cheat Sheet
      link: /cheatsheet
    - theme: alt
      text: Get Started
      link: /getting-started
    - theme: alt
      text: GitHub
      link: https://github.com/sero-lang/sero

features:
  - title: Config-clean syntax
    details: 4-space indentation replaces outer parentheses — DSL blocks read like YAML or Makefiles while remaining plain Lisp lists.
  - title: Hygienic Lisp macros
    details: Define custom domain syntax with defmacro, quasiquote, &doc capture, and compile-time MacroError diagnostics without writing a parser.
  - title: Static types after expansion
    details: MacroExpand → TypeCheck → Eval. Wrong field names, bad types, or unhandled enum cases fail before a single command runs.
  - title: Batteries + built-in LSP
    details: Single standalone Go binary with embedded core/* stdlib (cmd, http, json, conc, testing), offline MVS packages, and sero lsp.
---

## Install

Install the standalone `sero` binary (Linux & macOS, `amd64`/`arm64`) to `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/sero-lang/sero/main/install.sh | sh
```

Ready to dive in? Browse the **[Sero Cheat Sheet](cheatsheet.md)** or follow **[Getting Started](getting-started.md)**.
