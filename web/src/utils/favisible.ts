// favisible 表达式求值（FastAdmin config.visible）：作用于表单行值。
// 支持 && || !、比较 = == != <> > >= < <=、in [..]；未识别/语法错误一律返回 true（显示）。

interface Token {
  type: 'num' | 'str' | 'ident' | 'op' | 'punct'
  value: string
}

function tokenize(expr: string): Token[] {
  const out: Token[] = []
  let i = 0
  while (i < expr.length) {
    const ch = expr[i]
    if (/\s/.test(ch)) {
      i++
      continue
    }
    if (ch === "'" || ch === '"') {
      const quote = ch
      i++
      let s = ''
      while (i < expr.length && expr[i] !== quote) {
        if (expr[i] === '\\' && i + 1 < expr.length) {
          s += expr[i + 1]
          i += 2
        } else {
          s += expr[i]
          i++
        }
      }
      i++
      out.push({ type: 'str', value: s })
      continue
    }
    if (/[0-9]/.test(ch)) {
      let j = i
      while (j < expr.length && /[0-9.]/.test(expr[j])) j++
      out.push({ type: 'num', value: expr.slice(i, j) })
      i = j
      continue
    }
    const two = expr.slice(i, i + 2)
    if (['&&', '||', '==', '!=', '<=', '>='].includes(two)) {
      out.push({ type: 'op', value: two })
      i += 2
      continue
    }
    if ('=<>!'.includes(ch)) {
      out.push({ type: 'op', value: ch })
      i++
      continue
    }
    if ('()[],'.includes(ch)) {
      out.push({ type: 'punct', value: ch })
      i++
      continue
    }
    if (/[A-Za-z_$]/.test(ch)) {
      let j = i
      while (j < expr.length && /[A-Za-z0-9_$.[\]]/.test(expr[j])) j++
      out.push({ type: 'ident', value: expr.slice(i, j) })
      i = j
      continue
    }
    i++
  }
  return out
}

type Value = string | number | boolean | null | undefined
type Env = Record<string, unknown>

class Parser {
  private tokens: Token[]
  private pos = 0
  constructor(tokens: Token[], private env: Env) {
    this.tokens = tokens
  }
  peek(): Token | undefined {
    return this.tokens[this.pos]
  }
  next(): Token | undefined {
    return this.tokens[this.pos++]
  }
  parse(): boolean {
    const v = this.parseOr()
    return Boolean(v)
  }
  private parseOr(): unknown {
    let left = this.parseAnd()
    while (this.peek()?.value === '||') {
      this.next()
      const right = this.parseAnd()
      left = Boolean(left) || Boolean(right)
    }
    return left
  }
  private parseAnd(): unknown {
    let left = this.parseUnary()
    while (this.peek()?.value === '&&') {
      this.next()
      const right = this.parseUnary()
      left = Boolean(left) && Boolean(right)
    }
    return left
  }
  private parseUnary(): unknown {
    if (this.peek()?.value === '!') {
      this.next()
      return !this.parseUnary()
    }
    return this.parseComparison()
  }
  private parseComparison(): unknown {
    const left = this.parsePrimary()
    const tk = this.peek()
    if (!tk) return left
    if (tk.value === 'in') {
      this.next()
      const right = this.parseListOrValue()
      return contains(left, right)
    }
    if (tk.type === 'op' && ['=', '==', '!=', '<>', '>', '>=', '<', '<='].includes(tk.value)) {
      this.next()
      const right = this.parsePrimary()
      return compare(left, right, tk.value)
    }
    return left
  }
  private parseListOrValue(): unknown[] {
    const tk = this.peek()
    if (tk && (tk.value === '[' || tk.value === '(')) {
      const close = tk.value === '[' ? ']' : ')'
      this.next()
      const items: unknown[] = []
      while (this.peek() && this.peek()?.value !== close) {
        items.push(this.parsePrimary())
        if (this.peek()?.value === ',') this.next()
      }
      if (this.peek()?.value === close) this.next()
      return items
    }
    return [this.parsePrimary()]
  }
  private parsePrimary(): unknown {
    const tk = this.next()
    if (!tk) return ''
    if (tk.type === 'num') return Number(tk.value)
    if (tk.type === 'str') return tk.value
    if (tk.value === '(') {
      const v = this.parseOr()
      if (this.peek()?.value === ')') this.next()
      return v
    }
    if (tk.type === 'ident') {
      if (tk.value === 'true') return true
      if (tk.value === 'false') return false
      if (tk.value === 'null') return null
      return lookup(this.env, tk.value)
    }
    return ''
  }
}

function lookup(env: Env, ident: string): Value {
  let path = ident
  const rowMatch = /^row\[([^\]]+)\]$/.exec(ident)
  const itemMatch = /^row\.(.+)$/.exec(ident)
  if (rowMatch) path = rowMatch[1]
  else if (itemMatch) path = itemMatch[1]
  else if (ident.startsWith('row[')) {
    // 形如 row[type] 已被上一条匹配；其他不识别
  }
  const keys = path.split('.')
  let cur: unknown = env
  for (const k of keys) {
    if (cur === null || cur === undefined) return ''
    if (typeof cur === 'object' && k in (cur as Record<string, unknown>)) cur = (cur as Record<string, unknown>)[k]
    else return ''
  }
  return cur as Value
}

function normalize(v: unknown): string | number | boolean {
  if (v === null || v === undefined) return ''
  if (typeof v === 'boolean' || typeof v === 'number') return v
  return String(v)
}

function compare(a: unknown, b: unknown, op: string): boolean {
  const x = normalize(a)
  const y = normalize(b)
  let xv: string | number = x as string | number
  let yv: string | number = y as string | number
  if (typeof x === 'number' || typeof y === 'number' || (x !== '' && y !== '' && !Number.isNaN(Number(x)) && !Number.isNaN(Number(y)))) {
    xv = Number(x)
    yv = Number(y)
  }
  switch (op) {
    case '=':
    case '==':
      return xv === yv
    case '!=':
    case '<>':
      return xv !== yv
    case '>':
      return xv > yv
    case '>=':
      return xv >= yv
    case '<':
      return xv < yv
    case '<=':
      return xv <= yv
    default:
      return false
  }
}

function contains(left: unknown, list: unknown[]): boolean {
  const l = normalize(left)
  return list.some((item) => normalize(item) === l)
}

// evaluateFavisible 返回表达式是否应显示；空表达式或解析失败返回 true。
export function evaluateFavisible(expr: string | undefined | null, row: Record<string, unknown>): boolean {
  const raw = (expr || '').trim()
  if (!raw) return true
  try {
    const parser = new Parser(tokenize(raw), row)
    return parser.parse()
  } catch {
    return true
  }
}
