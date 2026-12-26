import { describe, expect, it } from 'vitest'
import { validateFields, validateValue } from './validate'

describe('validate', () => {
  it('required/username/email/mobile/password 规则', () => {
    expect(validateValue('', ['required'], '用户名')).toBe('用户名不能为空')
    expect(validateValue('ab', ['required', 'username'], '用户名')).toContain('3-20')
    expect(validateValue('admin_1', ['required', 'username'], '用户名')).toBe('')
    expect(validateValue('bad-email', ['email'], '邮箱')).toContain('格式')
    expect(validateValue('a@b.com', ['email'], '邮箱')).toBe('')
    expect(validateValue('12345', ['mobile'], '手机号')).toContain('格式')
    expect(validateValue('13800138000', ['mobile'], '手机号')).toBe('')
    expect(validateValue('123', ['password'], '密码')).toContain('6-30')
    expect(validateValue('123456', ['password'], '密码')).toBe('')
  })

  it('空的可选字段跳过格式校验，但 required 仍拦截', () => {
    expect(validateValue('', ['email'], '邮箱')).toBe('')
    expect(validateValue('', ['required', 'email'], '邮箱')).toBe('邮箱不能为空')
  })

  it('validateFields 汇总字段错误', () => {
    const errs = validateFields({
      username: { value: '', rules: ['required'], label: '用户名' },
      email: { value: 'x', rules: ['required', 'email'], label: '邮箱' },
      mobile: { value: '', rules: ['mobile'], label: '手机' }
    })
    expect(Object.keys(errs).sort()).toEqual(['email', 'username'])
  })
})
