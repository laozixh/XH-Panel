import { post } from '@/utils/request'

export interface WebBackgroundMeta {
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

export interface WebBackgroundListResult {
  list: WebBackgroundMeta[]
}

/** 列出当前账号已安装的网页背景 */
export function list<T>() {
  return post<T>({
    url: '/panel/webBackground/list',
  })
}

/** 由服务器下载 zip 安装（内置预设、自建地址都走这里） */
export function installFromUrl<T>(url: string, name?: string) {
  return post<T>({
    url: '/panel/webBackground/install',
    data: { url, name },
  })
}

/** 为包内没有 index.html 的背景指定入口 html */
export function setEntry<T>(id: string, entry: string) {
  return post<T>({
    url: '/panel/webBackground/setEntry',
    data: { id, entry },
  })
}

/** 删除已安装的网页背景 */
export function remove<T>(id: string) {
  return post<T>({
    url: '/panel/webBackground/delete',
    data: { id },
  })
}

/** 上传 zip / 单个 html 的安装地址（配合 NUpload 使用） */
export const uploadAction = '/api/panel/webBackground/install'
