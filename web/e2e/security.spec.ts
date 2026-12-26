import { test, expect, request as pwRequest, type APIRequestContext } from '@playwright/test'
import { unique, shortUser } from './helpers'

const BASE = 'http://127.0.0.1:18080'

async function apiLogin(ctx: APIRequestContext, username = 'admin', password = 'Admin@123456'): Promise<string> {
  const initRes = await ctx.get('/admin/api/index/init')
  const initJson = await initRes.json()
  const csrf = initJson.data.csrf as string
  const loginRes = await ctx.post('/admin/api/index/login', {
    headers: { 'X-Csrf-Token': csrf },
    data: { username, password }
  })
  const loginJson = await loginRes.json()
  expect(loginJson.code).toBe(1)
  const init2 = await (await ctx.get('/admin/api/index/init')).json()
  return init2.data.csrf as string
}

test.describe('安全用例（API 级）', () => {
  test('CSRF 缺失 403、multi 禁用、非法上传与注入尝试', async () => {
    const ctx = await pwRequest.newContext({ baseURL: BASE })
    const init = await (await ctx.get('/admin/api/index/init')).json()
    // 登录缺 CSRF → 403
    const noCsrf = await ctx.post('/admin/api/index/login', { data: { username: 'admin', password: 'Admin@123456' } })
    expect(noCsrf.status()).toBe(403)

    const csrf = await apiLogin(ctx)
    // 写请求缺少 CSRF → 403
    const refreshNoCsrf = await ctx.post('/admin/api/index/refreshmenu', { data: {} })
    expect(refreshNoCsrf.status()).toBe(403)

    // multi 始终禁用
    const adminMulti = await (await ctx.post('/admin/api/auth/admin/multi', { headers: { 'X-Csrf-Token': csrf }, data: { ids: [1] } })).json()
    expect(adminMulti.code).toBe(0)
    expect(adminMulti.msg).toBe('管理员禁止批量操作')
    const groupMulti = await (await ctx.post('/admin/api/auth/group/multi', { headers: { 'X-Csrf-Token': csrf }, data: { ids: [2] } })).json()
    expect(groupMulti.code).toBe(0)
    expect(groupMulti.msg).toBe('组别禁止批量操作')

    // 非法上传类型
    const upload = await (await ctx.post('/admin/api/ajax/upload', {
      headers: { 'X-Csrf-Token': csrf },
      multipart: {
        file: { name: 'evil.php', mimeType: 'application/x-php', buffer: Buffer.from('<?php echo 1;') },
        category: 'category1'
      }
    })).json()
    expect(upload.code).toBe(0)
    expect(upload.msg).toBe('不支持的文件类型')

    // filter/sort 注入尝试被白名单忽略
    const inject = await ctx.get('/admin/api/user/user/index', {
      params: {
        sort: 'id;DROP TABLE "users"',
        order: 'desc',
        filter: JSON.stringify({ username: "x' OR 1=1 --" }),
        op: JSON.stringify({ username: 'LIKE %...%' })
      }
    })
    expect(inject.status()).toBe(200)
    const injectJson = await inject.json()
    expect(injectJson.total).toBe(0)
    // 表仍可用
    const list = await (await ctx.get('/admin/api/auth/admin/index?offset=0&limit=5')).json()
    expect(Array.isArray(list.rows)).toBe(true)
    await ctx.dispose()
  })

  test('受限角色：菜单/接口越权拒绝与 auth/rule 仅超管', async () => {
    const adminCtx = await pwRequest.newContext({ baseURL: BASE })
    const adminCsrf = await apiLogin(adminCtx)
    const groupName = unique('E2E受限组')
    const gRes = await (await adminCtx.post('/admin/api/auth/group/add', {
      headers: { 'X-Csrf-Token': adminCsrf },
      data: { row: { pid: 1, name: groupName, rules: '5,9,40,41,42,43', status: 'normal' } }
    })).json()
    expect(gRes.code).toBe(1)
    const gid = gRes.data.id as number
    const uname = shortUser('e2elim')
    const aRes = await (await adminCtx.post('/admin/api/auth/admin/add', {
      headers: { 'X-Csrf-Token': adminCsrf },
      data: { row: { username: uname, nickname: '受限', email: `${uname}@example.com`, mobile: '', password: 'E2eLimited@123', status: 'normal' }, group: [gid] }
    })).json()
    expect(aRes.code).toBe(1)
    const uid = aRes.data.id as number

    const limCtx = await pwRequest.newContext({ baseURL: BASE })
    const limCsrf = await apiLogin(limCtx, uname, 'E2eLimited@123')
    // 仅可见自己
    const list = await (await limCtx.get('/admin/api/auth/admin/index?offset=0&limit=10')).json()
    expect(list.total).toBe(1)
    // 规则接口仅超管
    const ruleRes = await (await limCtx.get('/admin/api/auth/rule/index')).json()
    expect(ruleRes.code).toBe(0)
    expect(ruleRes.msg).toBe('仅超级管理员可访问')
    // 无权限模块
    const userRes = await (await limCtx.get('/admin/api/user/user/index?offset=0&limit=5')).json()
    expect(userRes.code).toBe(0)
    expect(userRes.msg).toBe('你没有权限访问')
    const dashRes = await (await limCtx.get('/admin/api/dashboard/index')).json()
    expect(dashRes.code).toBe(0)
    expect(dashRes.msg).toBe('你没有权限访问')
    // multi 硬规则
    const multiRes = await (await limCtx.post('/admin/api/auth/admin/multi', { headers: { 'X-Csrf-Token': limCsrf }, data: { ids: [uid] } })).json()
    expect(multiRes.code).toBe(0)
    expect(multiRes.msg).toBe('管理员禁止批量操作')

    // 清理
    await limCtx.dispose()
    await adminCtx.post('/admin/api/auth/admin/del', { headers: { 'X-Csrf-Token': adminCsrf }, data: { ids: [uid] } })
    await adminCtx.post('/admin/api/auth/group/del', { headers: { 'X-Csrf-Token': adminCsrf }, data: { ids: [gid] } })
    await adminCtx.dispose()
  })

  test('退出后旧会话与旧 CSRF 失效', async () => {
    const ctx = await pwRequest.newContext({ baseURL: BASE })
    const csrf = await apiLogin(ctx)
    const out = await (await ctx.post('/admin/api/index/logout', { headers: { 'X-Csrf-Token': csrf }, data: {} })).json()
    expect(out.code).toBe(1)
    const init = await (await ctx.get('/admin/api/index/init')).json()
    expect(init.data.logged_in).toBe(false)
    const after = await ctx.post('/admin/api/index/refreshmenu', { headers: { 'X-Csrf-Token': csrf }, data: {} })
    const body = after.status() === 403 ? null : await after.json()
    expect(after.status() === 403 || body?.code === 0).toBe(true)
    await ctx.dispose()
  })
})
