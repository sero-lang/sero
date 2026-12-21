# Sero for Neovim

Sero ships a built-in Language Server (`sero lsp`) that provides diagnostics, semantic token highlighting, hover docs, go-to-definition, completion, document symbols, signature help, find references, and workspace rename for `.sr` and `.xdn` files.

## Prerequisites

Ensure `sero` is installed and available on your `PATH`.

## Configuration (Neovim 0.11+)

Add the following to your Neovim configuration (e.g. `~/.config/nvim/init.lua`):

```lua
-- Register .sr and .xdn filetypes
vim.filetype.add({
  extension = {
    sr = "sero",
    xdn = "xdn",
  },
  pattern = {
    -- Match executable Sero scripts with a #!/usr/bin/env sero shebang
    [".*"] = {
      priority = -math.huge,
      function(_, bufnr)
        local line = vim.api.nvim_buf_get_lines(bufnr, 0, 1, false)[1] or ""
        if line:match("^#!.*%f[%w]sero%f[%W]") then
          return "sero"
        end
      end,
    },
  },
})

-- Configure built-in LSP client
vim.lsp.config("sero", {
  cmd = { "sero", "lsp" },
  filetypes = { "sero", "xdn" },
  root_markers = { "pkg.xdn", ".git" },
})

vim.lsp.enable("sero")
```

## Indentation & Comment Settings (4 spaces, `;` comments)

Sero requires 4-space indentation and rejects tabs outside string literals. Add `~/.config/nvim/after/ftplugin/sero.lua` (and optionally symlink or copy it to `xdn.lua`):

```lua
vim.bo.expandtab = true
vim.bo.shiftwidth = 4
vim.bo.tabstop = 4
vim.bo.softtabstop = 4
vim.bo.commentstring = "; %s"
```

## Semantic Highlighting

Neovim enables LSP semantic token highlighting automatically when the server advertises `semanticTokensProvider`. Any modern colorscheme that defines `@lsp.type.*` highlight groups will highlight Sero's keywords, macros, types, enums, protocols, methods, `:keyword` fields, and `;;` doc comments out of the box.
