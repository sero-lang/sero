import type { ShikiTransformer } from '@shikijs/types'

export interface LineParenMeta {
  openCol: number | null
  closeCount: number
}

function stripComment(line: string): string {
  let inString = false
  let escaped = false
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]
    if (inString) {
      if (escaped) {
        escaped = false
      } else if (ch === '\\') {
        escaped = true
      } else if (ch === '"') {
        inString = false
      }
    } else if (ch === '"') {
      inString = true
    } else if (ch === ';') {
      return line.slice(0, i)
    }
  }
  return line
}

function hasMultipleTokens(trimmed: string): boolean {
  let inString = false
  let escaped = false
  let depth = 0
  let inToken = false
  let tokens = 0

  for (let i = 0; i < trimmed.length; i++) {
    const ch = trimmed[i]
    if (inString) {
      if (escaped) {
        escaped = false
      } else if (ch === '\\') {
        escaped = true
      } else if (ch === '"') {
        inString = false
      }
      continue
    }

    if (depth === 0) {
      if (ch === ' ' || ch === '\t') {
        inToken = false
        continue
      }
      if (!inToken) {
        tokens++
        if (tokens >= 2) return true
        inToken = true
      }
    }

    if (ch === '"') {
      inString = true
    } else if (ch === '(' || ch === '[' || ch === '{') {
      depth++
    } else if (ch === ')' || ch === ']' || ch === '}') {
      if (depth > 0) depth--
    }
  }

  return false
}

/**
 * Computes idiomatic Lisp outer parentheses for each line of a Sero snippet.
 * Single-atom leaf lines (e.g. `Point`, `"point"`) stay bare; every block and
 * multi-token line gets balanced `(` and stacked `)` annotations.
 */
export function computeOuterParens(source: string): LineParenMeta[] {
  const lines = source.split(/\r?\n/)
  const result: LineParenMeta[] = lines.map(() => ({ openCol: null, closeCount: 0 }))

  interface CodeLine {
    index: number
    indent: number
    trimmed: string
    isContinuation: boolean
  }

  const codeLines: CodeLine[] = []
  for (let i = 0; i < lines.length; i++) {
    const cleaned = stripComment(lines[i])
    const trimmed = cleaned.trim()
    if (!trimmed) continue
    const indent = cleaned.length - cleaned.trimStart().length
    codeLines.push({
      index: i,
      indent,
      trimmed,
      isContinuation: trimmed.startsWith(',')
    })
  }

  const stack: number[] = []
  let lastCodeLine = -1

  for (let k = 0; k < codeLines.length; k++) {
    const cur = codeLines[k]
    if (cur.isContinuation) {
      lastCodeLine = cur.index
      continue
    }

    while (stack.length > 0 && stack[stack.length - 1] >= cur.indent) {
      stack.pop()
      if (lastCodeLine >= 0) {
        result[lastCodeLine].closeCount++
      }
    }

    let nextIndent = -1
    for (let j = k + 1; j < codeLines.length; j++) {
      if (!codeLines[j].isContinuation) {
        nextIndent = codeLines[j].indent
        break
      }
    }

    const hasChildren = nextIndent > cur.indent
    if (hasChildren || hasMultipleTokens(cur.trimmed)) {
      result[cur.index].openCol = cur.indent
      stack.push(cur.indent)
    }

    lastCodeLine = cur.index
  }

  if (lastCodeLine >= 0 && stack.length > 0) {
    result[lastCodeLine].closeCount += stack.length
  }

  return result
}

function isLineElement(node: unknown): node is {
  type: 'element'
  tagName: string
  properties: Record<string, unknown>
} {
  if (!node || typeof node !== 'object') return false
  const el = node as { type?: unknown; tagName?: unknown; properties?: Record<string, unknown> }
  if (el.type !== 'element' || el.tagName !== 'span' || !el.properties) return false
  const cls = el.properties.class
  if (typeof cls === 'string') return cls.split(/\s+/).includes('line')
  if (Array.isArray(cls)) return cls.includes('line')
  return false
}

/**
 * Shiki transformer that annotates `sero` code blocks carrying the
 * `animate-parens` fence flag with `data-sero-open` / `data-sero-close`
 * attributes on each `.line` span at build time (zero SSR flicker, copy-safe).
 */
export function seroOuterParensTransformer(): ShikiTransformer {
  return {
    name: 'sero:outer-parens',
    code(hast) {
      const rawMeta = this.options.meta?.__raw ?? ''
      if (!/\banimate-parens\b/.test(rawMeta)) return

      const parens = computeOuterParens(this.source)
      let lineIdx = 0

      for (const child of hast.children) {
        if (!isLineElement(child)) continue

        const meta = parens[lineIdx++]
        if (!meta) continue

        if (meta.openCol !== null) {
          child.properties['data-sero-open'] = '('
          const existingStyle = typeof child.properties.style === 'string' ? child.properties.style : ''
          const sep = existingStyle && !existingStyle.trimEnd().endsWith(';') ? ';' : ''
          child.properties.style = `${existingStyle}${sep}--sero-open-col:${meta.openCol}`
        }

        if (meta.closeCount > 0) {
          child.properties['data-sero-close'] = ')'.repeat(meta.closeCount)
        }
      }
    }
  }
}
