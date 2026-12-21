# Sero for Zed

Sero's built-in Language Server (`sero lsp`) provides diagnostics, semantic highlighting, hover docs, go-to-definition, completion, document symbols, signature help, references, and rename for `.sr` and `.xdn` files.

## Prerequisites

Ensure `sero` is installed and available on your `PATH`.

## Configuration

Merge the following into your Zed `settings.json` (`~/.config/zed/settings.json`):

```json
{
  "file_types": {
    "Sero": ["sr"],
    "XDN": ["xdn"]
  },
  "lsp": {
    "sero": {
      "binary": {
        "path": "sero",
        "arguments": ["lsp"]
      }
    }
  },
  "languages": {
    "Sero": {
      "tab_size": 4,
      "hard_tabs": false,
      "language_servers": ["sero"]
    },
    "XDN": {
      "tab_size": 4,
      "hard_tabs": false,
      "language_servers": ["sero"]
    }
  }
}
```
