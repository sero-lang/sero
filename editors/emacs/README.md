# Sero for Emacs

Sero's built-in Language Server (`sero lsp`) works with both built-in `eglot` (Emacs 29+) and `lsp-mode` for `.sr` and `.xdn` files.

## Prerequisites

Ensure `sero` is installed and available on your `PATH`.

## Major Mode Setup (4-space indentation, `;` comments)

Add a minimal derived major mode to your `init.el`:

```elisp
(define-derived-mode sero-mode prog-mode "Sero"
  "Major mode for Sero (.sr) and XDN (.xdn) files."
  (setq-local indent-tabs-mode nil)
  (setq-local tab-width 4)
  (setq-local standard-indent 4)
  (setq-local comment-start "; ")
  (setq-local comment-end "")
  (modify-syntax-entry ?\; "<" sero-mode-syntax-table)
  (modify-syntax-entry ?\n ">" sero-mode-syntax-table))

(add-to-list 'auto-mode-alist '("\\.sr\\'" . sero-mode))
(add-to-list 'auto-mode-alist '("\\.xdn\\'" . sero-mode))
(add-to-list 'interpreter-mode-alist '("sero" . sero-mode))
```

## Option A: Eglot (Built-in on Emacs 29+)

```elisp
(with-eval-after-load 'eglot
  (add-to-list 'eglot-server-programs '(sero-mode . ("sero" "lsp"))))

(add-hook 'sero-mode-hook #'eglot-ensure)
```

## Option B: `lsp-mode`

```elisp
(with-eval-after-load 'lsp-mode
  (add-to-list 'lsp-language-id-configuration '(sero-mode . "sero"))
  (lsp-register-client
   (make-lsp-client
    :new-connection (lsp-stdio-connection '("sero" "lsp"))
    :activation-fn (lsp-activate-on "sero")
    :server-id 'sero-lsp)))

(add-hook 'sero-mode-hook #'lsp-deferred)
```
