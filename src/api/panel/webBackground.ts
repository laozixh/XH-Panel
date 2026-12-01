import { post } from '@/utils/request'

export interface WebBackgroundItem {
  id: string
  name: string
  entry: string
  url: string
  source: string
  installedAt: string
  size: number
  candidates?: string[]
  needEntry?: boolean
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

// 给一个还没定入口的网页背景指定 html 页面
export function setEntry<T = WebBackgroundItem>(id: string, entry: string) {
  return post<T>({
    url: '/panel/webBackground/setEntry',
    data: { id, entry },
  })
}
