import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitepress'
import { seroOuterParensTransformer } from './seroParens'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(__dirname, '../..')

function loadGrammar(relPath: string, name: string, aliases: string[] = []) {
  const fullPath = path.join(repoRoot, relPath)
  const grammar = JSON.parse(fs.readFileSync(fullPath, 'utf-8'))
  return {
    ...grammar,
    name,
    aliases
  }
}

const seroGrammar = loadGrammar('editors/vscode/syntaxes/sero.tmLanguage.json', 'sero', ['sr'])
const xdnGrammar = loadGrammar('editors/vscode/syntaxes/xdn.tmLanguage.json', 'xdn')

const BASE = '/sero/'
const SITE_ORIGIN = 'https://sero-lang.github.io/sero'
const REPO_BLOB = 'https://github.com/sero-lang/sero/blob/main'

function renderLlmsTxt(): string | null {
  const src = path.join(repoRoot, 'llms.txt')
  if (!fs.existsSync(src)) return null
  const raw = fs.readFileSync(src, 'utf-8')
  return raw
    .replace(/\(docs\/design\/([^)]+)\)/g, `(${REPO_BLOB}/docs/design/$1)`)
    .replace(/\(AGENTS\.md\)/g, `(${REPO_BLOB}/AGENTS.md)`)
    .replace(/\(docs\/([^)]+)\.md\)/g, `(${SITE_ORIGIN}/$1)`)
}

export default defineConfig({
  base: BASE,
  title: 'Sero',
  description: 'A statically typed Lisp where 4-space indentation replaces outer parentheses.',
  cleanUrls: true,
  srcExclude: ['design/**', 'learn-sero-in-y-minutes.md'],

  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: `${BASE}favicon.svg` }]
  ],

  vite: {
    plugins: [
      {
        name: 'serve-llms-txt',
        configureServer(server) {
          server.middlewares.use((req, res, next) => {
            const url = req.url?.split('?')[0]
            if (url === `${BASE}llms.txt` || url === '/llms.txt') {
              const content = renderLlmsTxt()
              if (content !== null) {
                res.statusCode = 200
                res.setHeader('Content-Type', 'text/plain; charset=utf-8')
                res.end(content)
                return
              }
            }
            next()
          })
        }
      }
    ]
  },

  markdown: {
    languages: [seroGrammar, xdnGrammar],
    codeTransformers: [seroOuterParensTransformer()],
    config(md) {
      // Prevent Vue from interpreting Sero format brace escapes like `{{` / `}}`
      // inside inline code spans as Vue mustache interpolations.
      const defaultCodeInline = md.renderer.rules.code_inline!
      md.renderer.rules.code_inline = (tokens, idx, options, env, self) => {
        const rendered = defaultCodeInline(tokens, idx, options, env, self)
        if (rendered.includes('{{') || rendered.includes('}}')) {
          return rendered.replace(/^<code/, '<code v-pre')
        }
        return rendered
      }
    }
  },

  themeConfig: {
    logo: '/favicon.svg',

    nav: [
      { text: 'Cheat Sheet', link: '/cheatsheet' },
      { text: 'Getting Started', link: '/getting-started' },
      { text: 'Language', link: '/lang/01-syntax' },
      { text: 'Stdlib', link: '/std/builtins' }
    ],

    sidebar: [
      {
        text: 'Start Here',
        items: [
          { text: 'Sero Cheat Sheet', link: '/cheatsheet' },
          { text: 'Getting Started', link: '/getting-started' },
          { text: 'llms.txt', link: `${BASE}llms.txt`, target: '_blank' }
        ]
      },
      {
        text: 'Language Reference',
        items: [
          { text: '1. Syntax', link: '/lang/01-syntax' },
          { text: '2. Values & Collections', link: '/lang/02-literals-and-collections' },
          { text: '3. Bindings & Control Flow', link: '/lang/03-variables-and-control-flow' },
          { text: '4. Functions & Protocols', link: '/lang/04-functions-and-protocols' },
          { text: '5. Type System', link: '/lang/05-types' },
          { text: '6. Structs', link: '/lang/06-structs' },
          { text: '7. Pattern Matching', link: '/lang/07-pattern-matching' },
          { text: '8. Quoting & Macros', link: '/lang/08-quoting-and-macros' },
          { text: '9. Modules & Packages', link: '/lang/09-modules' }
        ]
      },
      {
        text: 'Standard Library',
        items: [
          { text: 'Built-ins & Prelude', link: '/std/builtins' },
          { text: 'System, Time, Crypto & Parsing', link: '/std/system' },
          { text: 'Networking, HTTP & JSON', link: '/std/web' },
          { text: 'External Commands', link: '/std/cmd' },
          { text: 'Testing', link: '/std/testing' },
          { text: 'Concurrency', link: '/std/conc' }
        ]
      }
    ],

    search: {
      provider: 'local'
    },

    editLink: {
      pattern: 'https://github.com/sero-lang/sero/edit/main/docs/:path',
      text: 'Edit this page on GitHub'
    },

    socialLinks: [
      { icon: 'github', link: 'https://github.com/sero-lang/sero' }
    ],

    footer: {
      message: 'Released under the MIT License. Status: Alpha.',
      copyright: 'Sero Language'
    }
  },

  buildEnd(siteConfig) {
    // Publish root llms.txt at /llms.txt with canonical absolute links.
    const content = renderLlmsTxt()
    if (content === null) return
    fs.writeFileSync(path.join(siteConfig.outDir, 'llms.txt'), content, 'utf-8')
  }
})
