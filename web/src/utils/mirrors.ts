/**
 * 白虎面板统一镜像源与 GitHub 代理加速工具模块
 */


// 推荐的代理节点前缀 (按可用性与速度排序，gh-proxy.com 首选)
export const GH_PROXY_ENDPOINTS = [
  'https://gh-proxy.com/',
  'https://ghfast.top/',
  'https://ghproxy.net/',
  'https://mirror.ghproxy.com/',
  'https://ghp.ci/'
] as const


// 仓库同步代理选项 (统一供表单下拉框使用)
export const PROXY_TYPE_OPTIONS = [
  { label: '不使用代理 (直连)', value: 'none' },
  { label: 'gh-proxy.com (推荐)', value: 'ghproxy' },
  { label: 'mirror.ghproxy.com', value: 'mirror' },
  { label: '自定义代理', value: 'custom' }
]

/**
 * 为指定 Git / 文件 URL 注入加速代理前缀
 */
export function buildProxyUrl(rawUrl: string, proxyType: string, customProxy?: string): string {
  const cleanUrl = (rawUrl || '').trim()
  if (!cleanUrl || !proxyType || proxyType === 'none') {
    return cleanUrl
  }

  // 容错：若 URL 已经自带代理前缀，则跳过注入
  if (
    cleanUrl.includes('gh-proxy.com') ||
    cleanUrl.includes('ghproxy') ||
    cleanUrl.includes('ghfast.top') ||
    cleanUrl.includes('ghp.ci') ||
    cleanUrl.includes('googo.win') ||
    (proxyType === 'custom' && customProxy && cleanUrl.startsWith(customProxy))
  ) {
    return cleanUrl
  }

  let base = ''
  switch (proxyType) {
    case 'ghproxy':
      base = GH_PROXY_ENDPOINTS[0]
      break
    case 'mirror':
      base = 'https://mirror.ghproxy.com/'
      break
    case 'custom':
      if (customProxy) {
        base = customProxy.replace(/\/+$/, '') + '/'
      }
      break
    default:
      if (proxyType.startsWith('http://') || proxyType.startsWith('https://')) {
        base = proxyType.replace(/\/+$/, '') + '/'
      }
  }

  if (base && cleanUrl.startsWith('http') && !cleanUrl.startsWith(base)) {
    return `${base}${cleanUrl}`
  }
  return cleanUrl
}
