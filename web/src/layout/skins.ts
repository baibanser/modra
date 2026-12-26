// 18 套 FastAdmin 皮肤（与 fa-assets/css/skins/skin-*.css 一一对应；不含 _all-skins.css）。
export interface SkinDef {
  name: string
  label: string
  color: string
}

export const SKINS: SkinDef[] = [
  { name: 'skin-black-blue', label: 'Black Blue', color: '#4e73df' },
  { name: 'skin-black-purple', label: 'Black Purple', color: '#605ca8' },
  { name: 'skin-black-green', label: 'Black Green', color: '#00a65a' },
  { name: 'skin-black-red', label: 'Black Red', color: '#dd4b39' },
  { name: 'skin-black-yellow', label: 'Black Yellow', color: '#f39c12' },
  { name: 'skin-black-pink', label: 'Black Pink', color: '#e0457b' },
  { name: 'skin-black', label: 'Black', color: '#333333' },
  { name: 'skin-black-light', label: 'Black Light', color: '#f4f4f4' },
  { name: 'skin-blue', label: 'Blue', color: '#367fa9' },
  { name: 'skin-blue-light', label: 'Blue Light', color: '#3c8dbc' },
  { name: 'skin-purple', label: 'Purple', color: '#555299' },
  { name: 'skin-purple-light', label: 'Purple Light', color: '#605ca8' },
  { name: 'skin-green', label: 'Green', color: '#008d4c' },
  { name: 'skin-green-light', label: 'Green Light', color: '#00a65a' },
  { name: 'skin-red', label: 'Red', color: '#d33724' },
  { name: 'skin-red-light', label: 'Red Light', color: '#dd4b39' },
  { name: 'skin-yellow', label: 'Yellow', color: '#db8b0b' },
  { name: 'skin-yellow-light', label: 'Yellow Light', color: '#f39c12' }
]

export const SKIN_NAMES = SKINS.map((s) => s.name)
export const DEFAULT_SKIN = 'skin-black-blue'

export function isValidSkin(name: string): boolean {
  return SKIN_NAMES.includes(name)
}

// 切换皮肤：只替换皮肤 <link> 的 href 与 body 上的 skin-* 类，不重新加载页面。
export function applySkin(name: string, doc: Document = document): void {
  const skin = isValidSkin(name) ? name : DEFAULT_SKIN
  const link = doc.getElementById('fa-skin-link') as HTMLLinkElement | null
  if (link) {
    link.setAttribute('href', `/admin/fa-assets/css/skins/${skin}.css`)
  }
  const body = doc.body
  body.classList.remove(...SKIN_NAMES)
  body.classList.add(skin)
}
