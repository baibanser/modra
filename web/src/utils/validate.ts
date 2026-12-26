// 轻量表单校验：对齐 FastAdmin data-rule 的常用子集。
export type Rule = 'required' | 'username' | 'password' | 'email' | 'mobile' | 'integer' | 'number' | `length(${number},${number})`

const emailRe = /^[^@\s]+@[^@\s]+\.[^@\s]+$/
const mobileRe = /^1[3-9]\d{9}$/

export function validateValue(value: unknown, rules: Rule[], label = '该项'): string {
  const str = value === null || value === undefined ? '' : String(value)
  for (const rule of rules) {
    if (rule === 'required' && str.trim() === '') return `${label}不能为空`
    if (str === '' || str.trim() === '') continue
    if (rule === 'username' && !/^[A-Za-z0-9_]{3,20}$/.test(str)) return `${label}需为3-20位字母、数字或下划线`
    if (rule === 'password' && (str.length < 6 || str.length > 30)) return `${label}长度必须在6-30位`
    if (rule === 'email' && !emailRe.test(str)) return `${label}格式不正确`
    if (rule === 'mobile' && !mobileRe.test(str)) return `${label}格式不正确`
    if (rule === 'integer' && !/^-?\d+$/.test(str)) return `${label}必须为整数`
    if (rule === 'number' && !/^-?\d+(\.\d+)?$/.test(str)) return `${label}必须为数字`
    const lenMatch = /^length\((\d+),(\d+)\)$/.exec(rule)
    if (lenMatch) {
      const min = Number(lenMatch[1])
      const max = Number(lenMatch[2])
      if (str.length < min || str.length > max) return `${label}长度必须在${min}-${max}位`
    }
  }
  return ''
}

export interface FieldRules {
  [field: string]: { value: unknown; rules: Rule[]; label: string }
}

export function validateFields(fields: FieldRules): Record<string, string> {
  const errors: Record<string, string> = {}
  for (const [name, cfg] of Object.entries(fields)) {
    const msg = validateValue(cfg.value, cfg.rules, cfg.label)
    if (msg) errors[name] = msg
  }
  return errors
}
