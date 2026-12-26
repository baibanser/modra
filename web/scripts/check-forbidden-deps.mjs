// 依赖守门：禁止引入与 FastAdmin 原 CSS（Bootstrap 3 / AdminLTE 2）冲突的前端框架。
// 同时校验 fa-assets 关键资产（backend.min.css 与 18 套皮肤）已随仓库提供。
import { readFileSync, readdirSync, existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

const webRoot = join(dirname(fileURLToPath(import.meta.url)), '..')
const pkg = JSON.parse(readFileSync(join(webRoot, 'package.json'), 'utf8'))
const allDeps = { ...(pkg.dependencies ?? {}), ...(pkg.devDependencies ?? {}) }

const forbidden = ['element-plus', 'jquery', 'bootstrap', '@adminlte/vue', 'admin-lte']
const hits = forbidden.filter((name) => Object.prototype.hasOwnProperty.call(allDeps, name))
if (hits.length > 0) {
  console.error(`[check:deps] package.json 中存在被禁止的依赖: ${hits.join(', ')}`)
  process.exit(1)
}

const faAssets = join(webRoot, 'public', 'fa-assets')
const required = [
  join(faAssets, 'css', 'backend.min.css'),
  join(faAssets, 'fonts', 'glyphicons-halflings-regular.woff2'),
  join(faAssets, 'libs', 'font-awesome', 'fonts', 'fontawesome-webfont.woff2')
]
const missing = required.filter((file) => !existsSync(file))
const skinsDir = join(faAssets, 'css', 'skins')
const skins = existsSync(skinsDir)
  ? readdirSync(skinsDir).filter((name) => /^skin-.*\.css$/.test(name))
  : []
if (skins.length !== 18) {
  missing.push(`${skinsDir}（期望 18 套皮肤，实际 ${skins.length}）`)
}
if (missing.length > 0) {
  console.error(`[check:deps] fa-assets 缺失或数量不符:\n  - ${missing.join('\n  - ')}`)
  process.exit(1)
}

console.log(`[check:deps] OK：无禁止依赖，fa-assets 含 18 套皮肤`)
