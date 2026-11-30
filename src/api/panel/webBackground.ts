import { post } from '@/utils/request'

export interface WebBackgroundItem {
  id: string
  name: string
  entry: string
  url: string
  source: string
  installedAt: string
  size: number
}

export function getList<T = { list: WebBackgroundItem[] }>() {
  return post<T>({
    url: '/panel/webBackground/list',
    data: {},
  })
}

// 从服务器地址安装（内置预设、或用户自己填的 zip 地址）
export function installFromUrl<T = WebBackgroundItem>(url: string, name?: string) {
  return post<T>({
    url: '/panel/webBackground/install',
    data: { url, name },
  })
}

export function remove<T>(id: string) {
  return post<T>({
    url: '/panel/webBackground/delete',
    data: { id },
  })
}
