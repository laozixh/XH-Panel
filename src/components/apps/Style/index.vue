<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import type { UploadFileInfo } from 'naive-ui'
import { NButton, NButtonGroup, NCard, NColorPicker, NGrid, NGridItem, NInput, NInputGroup, NPopconfirm, NSelect, NSpin, NSlider, NSwitch, NUpload, NUploadDragger, useMessage } from 'naive-ui'
import { getList } from '@/api/system/file'
import { getList as getWebBackgroundList, installFromUrl, remove as removeWebBackground, setEntry as setWebBackgroundEntry } from '@/api/panel/webBackground'
import { RoundCardModal } from '@/components/common'
import { useAuthStore, usePanelState } from '@/store'
import { set as setUserConfig } from '@/api/panel/userConfig'
import { PanelPanelConfigStyleEnum } from '@/enums/panel'
import { t } from '@/locales'

const authStore = useAuthStore()
const panelState = usePanelState()
const ms = useMessage()
const showWallpaperInput = ref(false)

const wallpaperPickerShow = ref(false)
const wallpaperPickerLoading = ref(false)
const wallpaperList = ref<File.Info[]>([])
// 图库按当前背景类型过滤：静态图片只看图片，动态视频只看视频
const videoExts = ['.mp4', '.webm', '.ogv']
function isVideoFile(src: string) {
  const lower = (src || '').toLowerCase()
  return videoExts.some(ext => lower.endsWith(ext))
}
const filteredWallpaperList = computed(() => {
  const wantVideo = panelState.panelConfig.backgroundType === 1
  return wallpaperList.value.filter(it => isVideoFile(it.src) === wantVideo)
})
const wallpaperCountLabel = computed(() => filteredWallpaperList.value.length)

const backgroundTypeOptions = [
  { label: t('apps.baseSettings.backgroundImage'), value: 0 },
  { label: t('apps.baseSettings.backgroundVideo'), value: 1 },
  { label: t('apps.baseSettings.backgroundWeb'), value: 2 },
]

const uploadAccept = computed(() => (panelState.panelConfig.backgroundType === 1 ? 'video/mp4,video/webm,video/ogg' : 'image/*'))

// ------- 动态网页背景 -------
// 面板不自带任何网页背景：这类背景通常是第三方作品（例如 MoYu 锦鲤池塘），
// 内置进镜像既有授权风险又会让镜像暴涨，所以做成“预设一键安装 + 自定义 zip + 上传”。
// 预设只是一条 zip 地址，安装时由后端下载解压到 uploads/webbackgrounds/<user>/ 下。
const WEB_BACKGROUND_PRESETS = [
  {
    key: 'moyu',
    name: 'MoYu 锦鲤池塘',
    url: 'https://github.com/YYTT20261026/moyu/releases/download/v1.2.8/MoYu-1.2.8-Web.zip',
    homepage: 'https://github.com/YYTT20261026/moyu',
  },
]

interface WebBgItem {
  id: string
  name: string
  url: string
  size: number
  installedAt: string
  candidates?: string[]
  needEntry?: boolean
}

const webBackgroundList = ref<WebBgItem[]>([])
const webBackgroundLoading = ref(false)
const webBackgroundInstalling = ref('')
const webBackgroundUploading = ref(false)
const webBackgroundHtmlUploading = ref(false)
const showWebBackgroundInput = ref(false)
const webBackgroundUrlInput = ref('')

async function loadWebBackgroundList() {
  webBackgroundLoading.value = true
  try {
    const { data } = await getWebBackgroundList<{ list: WebBgItem[] }>()
    webBackgroundList.value = data?.list || []
  }
  finally {
    webBackgroundLoading.value = false
  }
}

function pickWebBackground(url: string) {
  panelState.panelConfig.backgroundWebSrc = url
  panelState.panelConfig.backgroundType = 2
  setUserConfig({ panel: panelState.panelConfig })
  ms.success(t('apps.baseSettings.configSaved'))
}

async function installWebBackground(url: string, name?: string) {
  if (!url)
    return
  webBackgroundInstalling.value = url
  try {
    const res = await installFromUrl(url, name)
    if (res.code === 0) {
      ms.success(t('apps.baseSettings.webBackgroundInstalled'))
      await loadWebBackgroundList()
      if (res.data?.needEntry)
        openEntryPicker(res.data)
      else if (res.data?.url)
        pickWebBackground(res.data.url)
    }
    else {
      ms.error(`${t('apps.baseSettings.webBackgroundInstallFailed')}：${res.msg || ''}`)
    }
  }
  catch (e: any) {
    ms.error(`${t('apps.baseSettings.webBackgroundInstallFailed')}：${e?.message || ''}`)
  }
  finally {
    webBackgroundInstalling.value = ''
  }
}

async function removeWebBackgroundItem(id: string) {
  const res = await removeWebBackground(id)
  if (res.code === 0) {
    ms.success(t('apps.baseSettings.webBackgroundRemoved'))
    if (webBackgroundList.value.some(it => it.url === panelState.panelConfig.backgroundWebSrc))
      panelState.panelConfig.backgroundWebSrc = ''
    await loadWebBackgroundList()
  }
  else {
    ms.error(res.msg || '')
  }
}

// 上传 zip：走 multipart，字段名 file（后端 UploadImg 只接受图片，所以单独走这个接口）
async function handleWebBackgroundUploadFinish({ file, event }: { file: UploadFileInfo, event?: ProgressEvent }) {
  webBackgroundUploading.value = false
  webBackgroundHtmlUploading.value = false
  try {
    const res = JSON.parse((event?.target as XMLHttpRequest).response)
    if (res.code === 0) {
      ms.success(t('apps.baseSettings.webBackgroundInstalled'))
      await loadWebBackgroundList()
      if (res.data?.needEntry)
        openEntryPicker(res.data)
      else if (res.data?.url)
        pickWebBackground(res.data.url)
    }
    else {
      ms.error(`${t('apps.baseSettings.webBackgroundInstallFailed')}：${res.msg || ''}`)
    }
  }
  catch {
    ms.error(t('apps.baseSettings.webBackgroundInstallFailed'))
  }
  return file
}

function formatSize(bytes: number) {
  if (!bytes)
    return '0 MB'
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

// 卡片上的使用开关：打开就切换到这个背景，关掉就清空（回到同一张静态底图）
function toggleWebBackground(item: { url: string, needEntry?: boolean }, on: boolean) {
  if (item.needEntry || !item.url)
    return
  if (on) {
    pickWebBackground(item.url)
    return
  }
  // 只有正在用的那个才允许关掉，避免误清空别的条目
  if (panelState.panelConfig.backgroundWebSrc === item.url) {
    panelState.panelConfig.backgroundWebSrc = ''
    setUserConfig({ panel: panelState.panelConfig })
    ms.success(t('apps.baseSettings.configSaved'))
  }
}

// 压缩包里没有 index.html 时，让用户从列出的 html 里挑一个当入口
const entryPickerShow = ref(false)
const entryPickerSaving = ref(false)
const entryPickerItem = ref<{ id: string, name: string, candidates?: string[] } | null>(null)
const entryPickerValue = ref('')

function openEntryPicker(item: { id: string, name: string, candidates?: string[] }) {
  entryPickerItem.value = item
  entryPickerValue.value = item.candidates?.[0] || ''
  entryPickerShow.value = true
}

const entryPickerOptions = computed(() => (entryPickerItem.value?.candidates || []).map(it => ({ label: it, value: it })))

async function confirmEntryPicker() {
  const item = entryPickerItem.value
  const entry = entryPickerValue.value
  if (!item || !entry)
    return
  entryPickerSaving.value = true
  try {
    const res = await setWebBackgroundEntry(item.id, entry)
    if (res.code === 0) {
      ms.success(t('apps.baseSettings.webBackgroundEntrySaved'))
      entryPickerShow.value = false
      await loadWebBackgroundList()
      if (res.data?.url)
        pickWebBackground(res.data.url)
    }
    else {
      ms.error(res.msg || '')
    }
  }
  finally {
    entryPickerSaving.value = false
  }
}

// 进入网页背景设置时才拉列表，避免每次打开设置面板都发请求
watch(() => panelState.panelConfig.backgroundType, (v) => {
  if (v === 2 && webBackgroundList.value.length === 0)
    loadWebBackgroundList()
})

async function loadWallpaperList() {
  wallpaperPickerLoading.value = true
  try {
    const { data } = await getList<Common.ListResponse<File.Info[]>>('wallpaper')
    wallpaperList.value = data.list || []
  }
  finally {
    wallpaperPickerLoading.value = false
  }
}

function openWallpaperPicker() {
  wallpaperPickerShow.value = true
  if (wallpaperList.value.length === 0)
    loadWallpaperList()
}

function handlePickWallpaper(src: string) {
  if (panelState.panelConfig.backgroundType === 1)
    panelState.panelConfig.backgroundVideoSrc = src
  else
    panelState.panelConfig.backgroundImageSrc = src
  setUserConfig({ panel: panelState.panelConfig })
  wallpaperPickerShow.value = false
}

const isSaveing = ref(false)

const iconTypeOptions = [
  {
    label: t('apps.baseSettings.detailIcon'),
    value: PanelPanelConfigStyleEnum.info,
  },
  {
    label: t('apps.baseSettings.smallIcon'),
    value: PanelPanelConfigStyleEnum.icon,
  },
]

const maxWidthUnitOption = [
  {
    label: 'px',
    value: 'px',
  },
  {
    label: '%',
    value: '%',
  },
]

const floatingToolsPositionOptions = [
  { label: '右上角', value: 'right-top' },
  { label: '右中间', value: 'right-middle' },
  { label: '右下角', value: 'right-bottom' },
]

// 面板配置改动后延迟保存：避免拖动滑块/连续切换时每帧都发请求。
// 注意：切换「背景类型」这类操作会立刻改变页面结构，用户往往在 1 秒内就关掉面板，
// 所以卸载时必须把未落盘的改动立刻刷出去，否则改动会丢，用户会觉得"得再回来保存一次"。
let saveTimer: ReturnType<typeof setTimeout> | null = null

function flushSave() {
  if (saveTimer) {
    clearTimeout(saveTimer)
    saveTimer = null
  }
  panelState.recordState() // 本地记录
  isSaveing.value = false
  uploadCloud()
}

watch(panelState.panelConfig, () => {
  if (saveTimer)
    clearTimeout(saveTimer)
  isSaveing.value = true
  saveTimer = setTimeout(flushSave, 1000)
}, { deep: true })

onUnmounted(() => {
  // 面板被关闭/切换时，把待保存的改动立刻写入
  if (saveTimer)
    flushSave()
})

function handleUploadBackgroundFinish({
  file,
  event,
}: {
  file: UploadFileInfo
  event?: ProgressEvent
}) {
  const res = JSON.parse((event?.target as XMLHttpRequest).response)
  if (panelState.panelConfig.backgroundType === 1)
    panelState.panelConfig.backgroundVideoSrc = res.data.imageUrl
  else
    panelState.panelConfig.backgroundImageSrc = res.data.imageUrl
  return file
}

function uploadCloud() {
  setUserConfig({ panel: panelState.panelConfig }).then((res) => {
    if (res.code === 0)
      ms.success(t('apps.baseSettings.configSaved'))
    else
      ms.error(t('apps.baseSettings.configFailed', { message: res.msg }))
  })
}

function resetPanelConfig() {
  panelState.resetPanelConfig()
  uploadCloud()
}
</script>

<template>
  <div class="bg-slate-200 dark:bg-zinc-900 rounded-[10px] p-[8px] overflow-auto">
    <NCard style="border-radius:10px" size="small">
      <div class="text-slate-500 mb-[5px] font-bold">
        LOGO
      </div>

      <div>
        <div class="flex items-center mt-[5px] mb-[5px]">
          <span class="mr-[10px]">显示顶部标题/时间</span>
          <NSwitch v-model:value="panelState.panelConfig.topHeaderShow" />
        </div>
        <div>
          {{ $t('apps.baseSettings.textContent') }}
        </div>
        <div class="flex items-center mt-[5px]">
          <NInput v-model:value="panelState.panelConfig.logoText" type="text" show-count :maxlength="20" placeholder="XH-Panel" />
        </div>
      </div>
    </NCard>

    <NCard style="border-radius:10px" class="mt-[10px]" size="small">
      <div class="text-slate-500 mb-[5px] font-bold">
        {{ $t('apps.baseSettings.clock') }}
      </div>
      <div class="flex items-center mt-[5px]">
        <span class="mr-[10px]">{{ $t('apps.baseSettings.clockSecondShow') }}</span>
        <NSwitch v-model:value="panelState.panelConfig.clockShowSecond" />
      </div>
    </NCard>

    <NCard style="border-radius:10px" class="mt-[10px]" size="small">
      <div class="text-slate-500 mb-[5px] font-bold">
        {{ $t('apps.baseSettings.searchBar') }}
      </div>
      <div class="flex items-center mt-[5px]">
        <span class="mr-[10px]">{{ $t('common.show') }}</span>
        <NSwitch v-model:value="panelState.panelConfig.searchBoxShow" />
      </div>
      <div v-if="panelState.panelConfig.searchBoxShow" class="flex items-center mt-[5px]">
        <span class="mr-[10px]">{{ $t('apps.baseSettings.searchBarSearchItem') }}</span>
        <NSwitch v-model:value="panelState.panelConfig.searchBoxSearchIcon" />
      </div>
    </NCard>

    <NCard style="border-radius:10px" class="mt-[10px]" size="small">
      <div class="text-slate-500 mb-[5px] font-bold">
        {{ $t('common.icon') }}
      </div>
      <div class="mt-[5px]">
        <div>
          {{ $t('common.style') }}
        </div>
        <div class="flex items-center mt-[5px]">
          <NSelect v-model:value="panelState.panelConfig.iconStyle" :options="iconTypeOptions" />
        </div>
      </div>

      <div v-if="panelState.panelConfig.iconStyle === PanelPanelConfigStyleEnum.info" class="mt-[5px]">
        <div>
          {{ $t('apps.baseSettings.hideDescription') }}
        </div>
        <div class="flex items-center mt-[5px]">
          <NSwitch v-model:value="panelState.panelConfig.iconTextInfoHideDescription" />
        </div>
      </div>

      <div v-if="panelState.panelConfig.iconStyle === PanelPanelConfigStyleEnum.icon" class="mt-[5px]">
        <div>
          {{ $t('apps.baseSettings.hideTitle') }}
        </div>
        <div class="flex items-center mt-[5px]">
          <NSwitch v-model:value="panelState.panelConfig.iconTextIconHideTitle" />
        </div>
      </div>

      <div class="mt-[5px]">
        <div>
          {{ $t('common.textColor') }}
        </div>
        <div class="flex items-center mt-[5px]">
          <NColorPicker
            v-model:value="panelState.panelConfig.iconTextColor"
            :show-alpha="false"
            size="small"
            :modes="['hex']"
            :swatches="[
              '#000000',
              '#ffffff',
              '#18A058',
              '#2080F0',
              '#F0A020',
            ]"
          />
        </div>
      </div>
    </NCard>
    <NCard style="border-radius:10px" class="mt-[10px]" size="small">
      <div class="text-slate-500 mb-[5px] font-bold">
        {{ $t('apps.baseSettings.wallpaper') }}
      </div>
      <div class="flex items-center mt-[5px]">
        <span class="mr-[10px]">{{ $t('apps.baseSettings.backgroundType') }}</span>
        <NSelect v-model:value="panelState.panelConfig.backgroundType" :options="backgroundTypeOptions" style="width: 160px" size="small" />
      </div>

      <!-- 动态网页背景：预设安装 / 已安装列表 / 自定义 zip 地址 / 上传 zip -->
      <div v-if="panelState.panelConfig.backgroundType === 2" class="mt-[8px]">
        <div class="flex items-center justify-between mb-1">
          <span class="text-slate-500 text-xs">{{ $t('apps.baseSettings.webBackgroundList') }}</span>
          <NButton size="tiny" quaternary type="info" :loading="webBackgroundLoading" @click="loadWebBackgroundList">
            {{ $t('apps.baseSettings.wallpaperRefresh') }}
          </NButton>
        </div>

        <div v-if="!webBackgroundLoading && webBackgroundList.length === 0" class="text-slate-500 text-xs mb-2">
          {{ $t('apps.baseSettings.webBackgroundEmpty') }}
        </div>

        <NGrid v-else cols="1 400:2" :x-gap="8" :y-gap="8">
          <NGridItem v-for="it in webBackgroundList" :key="it.id">
            <div
              class="web-bg-card"
              :class="{ 'web-bg-card-active': !!it.url && it.url === panelState.panelConfig.backgroundWebSrc }"
              @click="it.needEntry ? openEntryPicker(it) : pickWebBackground(it.url)"
            >
              <div class="flex items-center justify-between gap-2">
                <div class="web-bg-name">{{ it.name }}</div>
                <NSwitch
                  size="small"
                  :value="!!it.url && it.url === panelState.panelConfig.backgroundWebSrc"
                  :disabled="it.needEntry"
                  @update:value="(v: boolean) => toggleWebBackground(it, v)"
                />
              </div>
              <div class="web-bg-meta">
                <template v-if="it.needEntry">
                  {{ $t('apps.baseSettings.webBackgroundNeedEntry') }}
                </template>
                <template v-else>
                  {{ $t('apps.baseSettings.webBackgroundSize') }} {{ formatSize(it.size) }}
                </template>
              </div>
              <div class="flex items-center gap-1">
                <NButton
                  v-if="it.needEntry"
                  size="tiny"
                  quaternary
                  type="primary"
                  @click.stop="openEntryPicker(it)"
                >
                  {{ $t('apps.baseSettings.webBackgroundPickEntry') }}
                </NButton>
                <NButton size="tiny" quaternary type="error" @click.stop="removeWebBackgroundItem(it.id)">
                  {{ $t('apps.baseSettings.webBackgroundRemove') }}
                </NButton>
              </div>
            </div>
          </NGridItem>
        </NGrid>

        <div class="text-slate-500 text-xs mt-3 mb-1">
          {{ $t('apps.baseSettings.webBackgroundPreset') }}
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <NButton
            v-for="p in WEB_BACKGROUND_PRESETS"
            :key="p.key"
            size="small"
            secondary
            type="primary"
            :loading="webBackgroundInstalling === p.url"
            :disabled="!!webBackgroundInstalling"
            @click="installWebBackground(p.url, p.name)"
          >
            {{ p.name }}
          </NButton>
        </div>

        <div class="flex items-center mt-[8px]">
          <span class="mr-[10px]">{{ $t('apps.baseSettings.customWebAddress') }}</span>
          <NSwitch v-model:value="showWebBackgroundInput" />
        </div>
        <div v-if="showWebBackgroundInput" class="mt-1 flex items-center gap-2">
          <NInput
            v-model:value="webBackgroundUrlInput"
            type="text"
            size="small"
            clearable
            :placeholder="$t('apps.baseSettings.webBackgroundUrlPlaceholder')"
          />
          <NButton
            size="small"
            type="primary"
            :loading="webBackgroundInstalling === webBackgroundUrlInput"
            :disabled="!webBackgroundUrlInput || !!webBackgroundInstalling"
            @click="installWebBackground(webBackgroundUrlInput)"
          >
            {{ $t('apps.baseSettings.webBackgroundInstall') }}
          </NButton>
        </div>

        <div class="mt-[8px]">
          <div class="text-slate-500 text-xs mb-1">
            {{ $t('apps.baseSettings.webBackgroundUpload') }}
          </div>
          <NUpload
            action="/api/panel/webBackground/install"
            :show-file-list="false"
            name="file"
            accept=".zip"
            :headers="{ token: authStore.token as string }"
            @start="webBackgroundUploading = true"
            @finish="handleWebBackgroundUploadFinish"
            @error="webBackgroundUploading = false"
          >
            <NButton size="small" :loading="webBackgroundUploading">
              {{ $t('apps.baseSettings.webBackgroundUpload') }}
            </NButton>
          </NUpload>
          <div class="text-slate-400 text-xs mt-1">
            {{ $t('apps.baseSettings.webBackgroundUploadTip') }}
          </div>
        </div>

        <!-- 单个 html 文件：和 zip 走同一个接口，后端按扩展名分辨 -->
        <div class="mt-[8px]">
          <div class="text-slate-500 text-xs mb-1">
            {{ $t('apps.baseSettings.webBackgroundUploadHtml') }}
          </div>
          <NUpload
            action="/api/panel/webBackground/install"
            :show-file-list="false"
            name="file"
            accept=".html,.htm"
            :headers="{ token: authStore.token as string }"
            @start="webBackgroundHtmlUploading = true"
            @finish="handleWebBackgroundUploadFinish"
            @error="webBackgroundHtmlUploading = false"
          >
            <NButton size="small" :loading="webBackgroundHtmlUploading">
              {{ $t('apps.baseSettings.webBackgroundUploadHtml') }}
            </NButton>
          </NUpload>
          <div class="text-slate-400 text-xs mt-1">
            {{ $t('apps.baseSettings.webBackgroundUploadHtmlTip') }}
          </div>
        </div>
      </div>

      <NUpload
        v-if="panelState.panelConfig.backgroundType !== 2"
        action="/api/file/uploadImg?fileType=wallpaper"
        :show-file-list="false"
        name="imgfile"
        :accept="uploadAccept"
        :headers="{
          token: authStore.token as string,
        }"
        :directory-dnd="true"
        @finish="handleUploadBackgroundFinish"
      >
        <NUploadDragger style="width: 100%;">
          <div
            v-if="panelState.panelConfig.backgroundType === 1"
            class="h-[200px] w-full border bg-slate-100 flex justify-center items-center cursor-pointer rounded-[10px] overflow-hidden"
          >
            <video
              v-if="panelState.panelConfig.backgroundVideoSrc"
              :src="panelState.panelConfig.backgroundVideoSrc"
              class="w-full h-full object-cover"
              autoplay
              muted
              loop
              playsinline
            />
            <div v-else class="text-shadow text-white">
              {{ $t('apps.baseSettings.uploadVideoOrDragText') }}
            </div>
          </div>
          <div
            v-else
            class="h-[200px] w-full border bg-slate-100 flex justify-center items-center cursor-pointer rounded-[10px]"
            :style="{ background: `url(${panelState.panelConfig.backgroundImageSrc}) no-repeat`, backgroundSize: 'cover' }"
          >
            <div class="text-shadow text-white">
              {{ $t('apps.baseSettings.uploadOrDragText') }}
            </div>
          </div>
        </NUploadDragger>
      </NUpload>

      <div v-if="panelState.panelConfig.backgroundType !== 2" class="flex justify-end mt-2">
        <NButton size="small" quaternary type="info" @click="openWallpaperPicker">
          {{ $t('apps.baseSettings.pickWallpaper') }}（{{ wallpaperCountLabel }}）
        </NButton>
      </div>

      <RoundCardModal v-model:show="wallpaperPickerShow" style="max-width: 900px;" size="small" :title="$t('apps.baseSettings.pickWallpaper')">
        <div class="min-h-[180px]">
          <div class="flex items-center justify-between mb-2">
            <NButtonGroup size="small">
              <NButton @click="loadWallpaperList" :loading="wallpaperPickerLoading">
                {{ $t('apps.baseSettings.wallpaperRefresh') }}
              </NButton>
            </NButtonGroup>
          </div>

          <NSpin v-show="wallpaperPickerLoading" size="small" />
          <div v-if="!wallpaperPickerLoading && filteredWallpaperList.length === 0" class="text-slate-500 text-sm">
            {{ $t('apps.baseSettings.nothingWallpaper') }}
          </div>

          <NGrid v-else cols="2 500:3 800:4" :x-gap="10" :y-gap="10">
            <NGridItem v-for="(it, idx) in filteredWallpaperList" :key="`wall-pick-${idx}`">
              <div class="wall-pick-card" @click="handlePickWallpaper(it.src)">
                <video
                  v-if="isVideoFile(it.src)"
                  class="wall-pick-thumb"
                  :src="it.src"
                  muted
                  loop
                  playsinline
                  preload="metadata"
                  @mouseenter="($event.target as HTMLVideoElement).play()"
                  @mouseleave="($event.target as HTMLVideoElement).pause()"
                />
                <div v-else class="wall-pick-thumb" :style="{ background: `url(${it.src}) center / cover no-repeat` }" />
                <div class="wall-pick-name">{{ it.fileName }}</div>
              </div>
            </NGridItem>
          </NGrid>
        </div>
      </RoundCardModal>

      <!-- 入口页面选择：压缩包里没有 index.html 时弹出 -->
      <RoundCardModal v-model:show="entryPickerShow" style="max-width: 560px;" size="small" :title="$t('apps.baseSettings.webBackgroundPickEntry')">
        <div class="min-h-[90px]">
          <div class="text-slate-500 text-xs mb-2">
            {{ $t('apps.baseSettings.webBackgroundPickEntryTip') }}
          </div>
          <div v-if="entryPickerItem?.name" class="text-slate-600 text-xs mb-2">
            {{ entryPickerItem.name }}
          </div>
          <NSelect
            v-model:value="entryPickerValue"
            size="small"
            :options="entryPickerOptions"
            :placeholder="$t('apps.baseSettings.webBackgroundPickEntry')"
          />
        </div>
        <template #footer>
          <div class="flex justify-end gap-2">
            <NButton size="small" @click="entryPickerShow = false">
              {{ $t('common.cancel') }}
            </NButton>
            <NButton size="small" type="primary" :loading="entryPickerSaving" :disabled="!entryPickerValue" @click="confirmEntryPicker">
              {{ $t('common.confirm') }}
            </NButton>
          </div>
        </template>
      </RoundCardModal>

      <div v-if="panelState.panelConfig.backgroundType !== 2" class="flex items-center mt-[5px]">
        <span class="mr-[10px]">
          {{ panelState.panelConfig.backgroundType === 1 ? $t('apps.baseSettings.customVideoAddress') : $t('apps.baseSettings.customImageAddress') }}
        </span>
        <NSwitch v-model:value="showWallpaperInput" />
      </div>
      <div v-if="showWallpaperInput && panelState.panelConfig.backgroundType !== 2" class="mt-1">
        <NInput
          v-if="panelState.panelConfig.backgroundType === 1"
          v-model:value="panelState.panelConfig.backgroundVideoSrc"
          type="text"
          size="small"
          clearable
          :placeholder="$t('apps.baseSettings.videoUrlPlaceholder')"
        />
        <NInput v-else v-model:value="panelState.panelConfig.backgroundImageSrc" type="text" size="small" clearable />
      </div>

      <div class="flex items-center mt-[10px]">
        <span class="mr-[10px]">{{ $t('apps.baseSettings.vague') }}</span>
        <NSlider v-model:value="panelState.panelConfig.backgroundBlur" class="max-w-[200px]" :step="2" :max="20" />
      </div>

      <div class="flex items-center mt-[10px]">
        <span class="mr-[10px]">{{ $t('apps.baseSettings.mask') }}</span>
        <NSlider v-model:value="panelState.panelConfig.backgroundMaskNumber" class="max-w-[200px]" :step="0.1" :max="1" />
      </div>

      <!-- 动态网页背景：模糊 / 遮罩可以单独关掉，互动开关让鼠标穿透到背景网页 -->
      <template v-if="panelState.panelConfig.backgroundType === 2">
        <div class="flex items-center mt-[10px]">
          <span class="mr-[10px]">{{ $t('apps.baseSettings.webBackgroundIgnoreBlur') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.backgroundWebIgnoreBlur" />
        </div>
        <div class="flex items-center mt-[10px]">
          <span class="mr-[10px]">{{ $t('apps.baseSettings.webBackgroundIgnoreMask') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.backgroundWebIgnoreMask" />
        </div>
        <div class="flex items-center mt-[10px]">
          <span class="mr-[10px]">{{ $t('apps.baseSettings.webBackgroundInteract') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.backgroundWebInteract" />
        </div>
        <div v-if="panelState.panelConfig.backgroundWebInteract" class="text-slate-400 text-xs mt-1">
          {{ $t('apps.baseSettings.webBackgroundInteractTip') }}
        </div>
      </template>
    </NCard>

    <NCard style="border-radius:10px" class="mt-[10px]" size="small">
      <div class="text-slate-500 mb-[5px] font-bold">
        {{ $t('apps.baseSettings.contentArea') }}
      </div>

      <NGrid cols="2">
        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[5px]">
            <span class="mr-[10px]">{{ $t('apps.baseSettings.netModeChangeButtonShow') }}</span>
            <NSwitch v-model:value="panelState.panelConfig.netModeChangeButtonShow" />
          </div>
        </NGridItem>

        <!-- 摸鱼模式：和切换网络模式一样，在内容区域里开关。
             打开后内容区整块隐藏，页面全部交给背景网页。 -->
        <NGridItem v-if="panelState.panelConfig.backgroundType === 2" span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">{{ $t('apps.baseSettings.slackMode') }}</span>
            <NSwitch v-model:value="panelState.panelConfig.slackMode" />
          </div>
          <div class="text-slate-400 text-xs mt-1">
            {{ $t('apps.baseSettings.slackModeTip') }}
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">悬浮按钮位置</span>
            <NSelect
              v-model:value="panelState.panelConfig.floatingToolsPosition"
              :options="floatingToolsPositionOptions"
              :style="{ width: '140px' }"
              size="small"
            />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">左侧分组目录</span>
            <NSwitch v-model:value="panelState.panelConfig.leftCatalogShow" />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">右侧滚动进度条</span>
            <NSwitch v-model:value="panelState.panelConfig.rightScrollBarShow" />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">{{ $t('apps.baseSettings.maxWidth') }}</span>
            <div class="flex">
              <NInputGroup>
                <NInput v-model:value="panelState.panelConfig.maxWidth" size="small" type="number" :maxlength="10" :style="{ width: '100px' }" placeholder="1200" />
                <NSelect v-model:value="panelState.panelConfig.maxWidthUnit" :style="{ width: '80px' }" :options="maxWidthUnitOption" size="small" />
              </NInputGroup>
            </div>
          </div>
        </NGridItem>
        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">{{ $t('apps.baseSettings.leftRightMargin') }}</span>
            <NSlider v-model:value="panelState.panelConfig.marginX" class="max-w-[200px]" :step="1" :max="100" />
          </div>
        </NGridItem>
        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">{{ $t('apps.baseSettings.topMargin') }} (%)</span>
            <NSlider v-model:value="panelState.panelConfig.marginTop" class="max-w-[200px]" :step="1" :max="50" />
          </div>
        </NGridItem>
        <NGridItem span="12 400:6">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">{{ $t('apps.baseSettings.bottomMargin') }} (%)</span>
            <NSlider v-model:value="panelState.panelConfig.marginBottom" class="max-w-[200px]" :step="1" :max="50" />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">上内边距 (px)</span>
            <NSlider v-model:value="panelState.panelConfig.paddingTop" class="max-w-[200px]" :step="2" :max="200" />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">下内边距 (px)</span>
            <NSlider v-model:value="panelState.panelConfig.paddingBottom" class="max-w-[200px]" :step="2" :max="200" />
          </div>
        </NGridItem>

        <!-- Spacing -->
        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">搜索框到下面间距 (px)</span>
            <NSlider v-model:value="panelState.panelConfig.searchToBelowGapPx" class="max-w-[200px]" :step="1" :max="100" />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">网站/网页到第1分组间距 (px)</span>
            <NSlider v-model:value="panelState.panelConfig.tabsToFirstGroupGapPx" class="max-w-[200px]" :step="1" :max="120" />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">分组与分组间距 (px)</span>
            <NSlider v-model:value="panelState.panelConfig.groupToGroupGapPx" class="max-w-[200px]" :step="1" :max="120" />
          </div>
        </NGridItem>

        <NGridItem span="12 400:12">
          <div class="flex items-center mt-[10px]">
            <span class="mr-[10px]">网页收藏列表间距 (px)</span>
            <NSlider v-model:value="panelState.panelConfig.webpageListGapPx" class="max-w-[200px]" :step="1" :max="30" />
          </div>
        </NGridItem>
      </NGrid>
    </NCard>

    <NCard style="border-radius:10px" class="mt-[10px]" size="small">
      <div class="text-slate-500 mb-[5px] font-bold">
        {{ $t('apps.baseSettings.customFooter') }}
      </div>

      <NInput
        v-model:value="panelState.panelConfig.footerHtml"
        type="textarea"
        clearable
      />
    </NCard>

    <NCard style="border-radius:10px" class="mt-[10px]" size="small">
      <NPopconfirm
        @positive-click="resetPanelConfig"
      >
        <template #trigger>
          <NButton size="small" quaternary type="error">
            {{ $t('common.reset') }}
          </NButton>
        </template>
        {{ $t('apps.baseSettings.resetWarnText') }}
      </NPopconfirm>

      <NButton size="small" quaternary type="success" class="ml-[10px]" @click="uploadCloud">
        {{ $t('common.save') }}
      </NButton>
    </NCard>
  </div>
</template>

<style scoped>
.text-shadow{
  text-shadow: 0px 0px 5px gray;
}

.wall-pick-card {
  border: 1px solid rgba(148, 163, 184, 0.35);
  border-radius: 10px;
  overflow: hidden;
  cursor: pointer;
  background: rgba(255, 255, 255, 0.7);
}

.wall-pick-thumb {
  height: 120px;
  width: 100%;
}

.wall-pick-name {
  padding: 6px 8px;
  font-size: 12px;
  color: #475569;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.wall-pick-card {
  border: 1px solid rgba(148, 163, 184, 0.35);
  border-radius: 10px;
  overflow: hidden;
  cursor: pointer;
  background: rgba(255, 255, 255, 0.7);
}

.wall-pick-thumb {
  height: 140px;
  width: 100%;
}

.wall-pick-name {
  padding: 6px 8px;
  font-size: 12px;
  color: #475569;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.web-bg-card {
  border: 1px solid rgba(148, 163, 184, 0.35);
  border-radius: 10px;
  padding: 8px 10px;
  cursor: pointer;
  background: rgba(255, 255, 255, 0.7);
}

.web-bg-card-active {
  border-color: #18a058;
  box-shadow: 0 0 0 1px #18a058 inset;
}

.web-bg-name {
  font-size: 13px;
  color: #334155;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.web-bg-meta {
  font-size: 12px;
  color: #64748b;
  margin: 2px 0 6px;
}
</style>
