<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { UploadFileInfo } from 'naive-ui'
import { NButton, NColorPicker, NGrid, NGridItem, NInput, NInputGroup, NPopconfirm, NSelect, NSpin, NSwitch, NUpload, NUploadDragger, useMessage } from 'naive-ui'
import SliderStepperRow from './SliderStepperRow.vue'
import { getList } from '@/api/system/file'
import { installFromUrl, list as listWebBackgrounds, remove as removeWebBackground, setEntry, uploadAction } from '@/api/panel/webBackground'
import type { WebBackgroundListResult, WebBackgroundMeta } from '@/api/panel/webBackground'
import { RoundCardModal, SvgIcon } from '@/components/common'
import { useAuthStore, usePanelState } from '@/store'
import {
  DEFAULT_CONTROL_BG_OPACITY,
  clampControlBgOpacity,
  controlBgRgba,
  opacityToTransparency,
  resolveControlBgHoverOpacity,
  transparencyToOpacity,
} from '@/utils/surfaceAppearance'
import {
  DEFAULT_HERO_DATE_SIZE_PX,
  DEFAULT_HERO_SEP_TEXT,
  DEFAULT_HERO_TIME_SIZE_PX,
  DEFAULT_HERO_TITLE_SIZE_PX,
  DEFAULT_LOGO_TEXT,
  HERO_DATE_SIZE_MAX_PX,
  HERO_DATE_SIZE_MIN_PX,
  HERO_TIME_SIZE_MAX_PX,
  HERO_TIME_SIZE_MIN_PX,
  HERO_TITLE_SIZE_MAX_PX,
  HERO_TITLE_SIZE_MIN_PX,
  resolveBackgroundImageSrc,
  sanitizeHeroCssColor,
  sanitizeHeroSepText,
  splitGraphemes,
} from '@/store/modules/panel/helper'
import { toSafeCssUrl } from '@/utils/cmn'
import { t } from '@/locales'

const authStore = useAuthStore()
const panelState = usePanelState()
const ms = useMessage()

// ---------------- 背景类型：静态图片 / 动态视频 / 动态网页 ----------------
const activeBackgroundType = computed({
  get: () => {
    const raw = Number(panelState.panelConfig.backgroundType ?? 0)
    return raw === 1 || raw === 2 ? raw : 0
  },
  set: (value: number) => {
    panelState.panelConfig.backgroundType = value
  },
})

const backgroundTypeOptions = computed(() => [
  { label: t('apps.baseSettings.backgroundTypeImage'), value: 0 },
  { label: t('apps.baseSettings.backgroundTypeVideo'), value: 1 },
  { label: t('apps.baseSettings.backgroundTypeWeb'), value: 2 },
])

const webBgList = ref<WebBackgroundMeta[]>([])
const webBgLoading = ref(false)
const webBgInstalling = ref(false)
const webBgUrl = ref('')
const webBackgroundUploadAction = uploadAction

// 包里有多个 html 时的入口选择 / 更换
const webBgEntryPickerShow = ref(false)
const webBgEntrySaving = ref(false)
const webBgEntryTarget = ref<WebBackgroundMeta | null>(null)
const webBgEntryValue = ref('')
const webBgEntryOptions = computed(() =>
  (webBgEntryTarget.value?.candidates || []).map(entry => ({ label: entry, value: entry })),
)

function webBackgroundErrorMessage(error: unknown) {
  return error instanceof Error && error.message ? error.message : t('common.failed')
}

async function loadWebBackgrounds() {
  if (webBgLoading.value)
    return
  webBgLoading.value = true
  try {
    const res = await listWebBackgrounds<WebBackgroundListResult>()
    if (res.code === 0)
      webBgList.value = Array.isArray(res.data?.list) ? res.data.list : []
    else
      ms.error(res.msg || t('common.failed'))
  }
  catch (error) {
    ms.error(webBackgroundErrorMessage(error))
  }
  finally {
    webBgLoading.value = false
  }
}

function isWebBackgroundActive(bg: WebBackgroundMeta) {
  const current = String(panelState.panelConfig.backgroundWebSrc || '').trim()
  return current !== '' && current === bg.url
}

function openWebBackgroundEntryPicker(bg: WebBackgroundMeta) {
  if (!Array.isArray(bg.candidates) || bg.candidates.length === 0) {
    ms.warning(t('apps.baseSettings.webBackgroundNoHtmlEntry'))
    return
  }
  webBgEntryTarget.value = bg
  webBgEntryValue.value = bg.entry || bg.candidates[0]
  webBgEntryPickerShow.value = true
}

function useBuiltinWebBackground() {
  panelState.panelConfig.backgroundWebSrc = ''
  panelState.panelConfig.backgroundType = 2
  panelState.panelConfig.cleanCanvasMode = false
  ms.success(t('common.success'))
}

function useWebBackground(bg: WebBackgroundMeta) {
  if (bg.needEntry || !bg.url) {
    openWebBackgroundEntryPicker(bg)
    return
  }
  panelState.panelConfig.backgroundWebSrc = bg.url
  panelState.panelConfig.backgroundType = 2
  panelState.panelConfig.cleanCanvasMode = false
  ms.success(t('common.success'))
}

async function confirmWebBackgroundEntry() {
  const target = webBgEntryTarget.value
  const entry = webBgEntryValue.value
  if (!target || !entry || webBgEntrySaving.value)
    return
  webBgEntrySaving.value = true
  try {
    const res = await setEntry<WebBackgroundMeta>(target.id, entry)
    if (res.code !== 0 || !res.data) {
      ms.error(res.msg || t('common.failed'))
      return
    }
    const updated = res.data
    const previousUrl = target.url
    webBgList.value = webBgList.value.map(item => (item.id === updated.id ? updated : item))
    // 正在使用的背景换了入口，同步刷新 iframe 地址
    if (panelState.panelConfig.backgroundWebSrc === previousUrl)
      panelState.panelConfig.backgroundWebSrc = updated.url
    webBgEntryPickerShow.value = false
    ms.success(t('common.success'))
  }
  catch (error) {
    ms.error(webBackgroundErrorMessage(error))
  }
  finally {
    webBgEntrySaving.value = false
  }
}

async function applyInstalledBackground(meta: WebBackgroundMeta) {
  // 只有一个 html（名字随意）直接用；多个 html 时交给用户选入口
  if (meta.needEntry && Array.isArray(meta.candidates) && meta.candidates.length === 1) {
    const candidate = meta.candidates[0]
    try {
      const res = await setEntry<WebBackgroundMeta>(meta.id, candidate)
      if (res.code === 0 && res.data)
        meta = res.data
      else
        ms.warning(res.msg || t('common.failed'))
    }
    catch (error) {
      ms.warning(webBackgroundErrorMessage(error))
    }
  }
  webBgList.value = [meta, ...webBgList.value.filter(item => item.id !== meta.id)]
  if (meta.needEntry && Array.isArray(meta.candidates) && meta.candidates.length > 1) {
    openWebBackgroundEntryPicker(meta)
    return
  }
  useWebBackground(meta)
}

async function installWebBackgroundFromUrl() {
  const url = webBgUrl.value.trim()
  if (url === '') {
    ms.warning(t('apps.baseSettings.webBackgroundUrlRequired'))
    return
  }
  if (webBgInstalling.value)
    return
  webBgInstalling.value = true
  try {
    const res = await installFromUrl<WebBackgroundMeta>(url)
    if (res.code === 0 && res.data) {
      webBgUrl.value = ''
      await applyInstalledBackground(res.data)
    }
    else {
      ms.error(res.msg || t('common.failed'))
    }
  }
  catch (error) {
    ms.error(webBackgroundErrorMessage(error))
  }
  finally {
    webBgInstalling.value = false
  }
}

function handleWebBackgroundUploadFinish({ file, event }: { file: UploadFileInfo; event?: ProgressEvent }) {
  try {
    const raw = (event?.target as XMLHttpRequest | null)?.response
    const res = raw ? JSON.parse(raw) : null
    if (res?.code === 0 && res.data) {
      void applyInstalledBackground(res.data as WebBackgroundMeta)
    }
    else {
      ms.error(res?.msg || t('common.uploadFail'))
    }
  }
  catch {
    ms.error(t('common.uploadFail'))
  }
  return file
}

async function deleteWebBackground(bg: WebBackgroundMeta) {
  try {
    const res = await removeWebBackground<null>(bg.id)
    if (res.code !== 0) {
      ms.error(res.msg || t('common.failed'))
      return
    }
    webBgList.value = webBgList.value.filter(item => item.id !== bg.id)
    if (isWebBackgroundActive(bg)) {
      panelState.panelConfig.backgroundWebSrc = ''
    }
    ms.success(t('common.success'))
  }
  catch (error) {
    ms.error(webBackgroundErrorMessage(error))
  }
}

watch(activeBackgroundType, (value) => {
  if (value === 2 && webBgList.value.length === 0)
    void loadWebBackgrounds()
}, { immediate: true })

const showWallpaperInput = ref(false)
const wallpaperPickerShow = ref(false)
const wallpaperPickerLoading = ref(false)
const videoPickerShow = ref(false)
const videoPickerLoading = ref(false)
const videoList = ref<File.Info[]>([])
const wallpaperList = ref<File.Info[]>([])
const saving = ref(false)

const currentControlOpacity = computed(() =>
  clampControlBgOpacity(panelState.panelConfig.controlBgOpacity, DEFAULT_CONTROL_BG_OPACITY),
)

const currentControlHoverOpacity = computed(() =>
  resolveControlBgHoverOpacity(panelState.panelConfig.controlBgHoverOpacity, currentControlOpacity.value),
)

// UI 展示为“背景透明度”（越大越透明：0% 实色 -> 100% 全透），底层 controlBgOpacity / controlBgHoverOpacity 保持不透明度语义以兼容历史配置
const currentControlTransparency = computed(() => opacityToTransparency(currentControlOpacity.value))
const currentControlHoverTransparency = computed(() => opacityToTransparency(currentControlHoverOpacity.value))

const lightControlPreviewBg = computed(() => controlBgRgba(false, currentControlOpacity.value))
const darkControlPreviewBg = computed(() => controlBgRgba(true, currentControlOpacity.value))

function handleUpdateControlTransparency(val: number | number[] | null) {
  const num = Array.isArray(val) ? val[0] : val
  if (typeof num !== 'number' || !Number.isFinite(num))
    return
  const clamped = Math.max(0, Math.min(100, Math.round(num)))
  panelState.panelConfig.controlBgOpacity = transparencyToOpacity(clamped)
}

function handleUpdateControlHoverTransparency(val: number | number[] | null) {
  const num = Array.isArray(val) ? val[0] : val
  if (typeof num !== 'number' || !Number.isFinite(num))
    return
  const clamped = Math.max(0, Math.min(100, Math.round(num)))
  panelState.panelConfig.controlBgHoverOpacity = transparencyToOpacity(clamped)
}

const currentGlobalRadiusPx = computed(() => {
  const raw = Number(panelState.panelConfig.globalRadiusPx)
  if (!Number.isFinite(raw))
    return 16
  return Math.max(0, Math.min(30, Math.round(raw)))
})

function handleUpdateGlobalRadiusPx(val: number | number[] | null) {
  const num = Array.isArray(val) ? val[0] : val
  if (typeof num !== 'number' || !Number.isFinite(num))
    return
  panelState.panelConfig.globalRadiusPx = Math.max(0, Math.min(30, Math.round(num)))
}

const currentBackgroundBlur = computed(() => {
  const raw = Number(panelState.panelConfig.backgroundBlur)
  if (!Number.isFinite(raw))
    return 20
  return Math.max(0, Math.min(40, Math.round(raw)))
})

function handleUpdateBackgroundBlur(val: number | number[] | null) {
  const num = Array.isArray(val) ? val[0] : val
  if (typeof num !== 'number' || !Number.isFinite(num))
    return
  panelState.panelConfig.backgroundBlur = Math.max(0, Math.min(40, Math.round(num)))
}

const currentMaskLightPercent = computed(() => {
  const raw = Number(panelState.panelConfig.backgroundMaskLight)
  if (!Number.isFinite(raw))
    return 10
  return Math.max(0, Math.min(90, Math.round(raw * 100)))
})

const currentMaskDarkPercent = computed(() => {
  const raw = Number(panelState.panelConfig.backgroundMaskDark)
  if (!Number.isFinite(raw))
    return 60
  return Math.max(0, Math.min(90, Math.round(raw * 100)))
})

function handleUpdateMaskPercent(key: 'backgroundMaskLight' | 'backgroundMaskDark', val: number | number[] | null) {
  const num = Array.isArray(val) ? val[0] : val
  if (typeof num !== 'number' || !Number.isFinite(num))
    return
  const clamped = Math.max(0, Math.min(90, Math.round(num)))
  panelState.panelConfig[key] = clamped / 100
}

const wallpaperEnabled = computed({
  get: () => panelState.panelConfig.cleanCanvasMode !== true,
  set: (enabled: boolean) => {
    panelState.panelConfig.cleanCanvasMode = !enabled
  },
})

const effectiveWallpaperPreviewSrc = computed(() =>
  resolveBackgroundImageSrc(panelState.panelConfig.backgroundImageSrc),
)

const effectiveWallpaperPreviewCss = computed(() =>
  toSafeCssUrl(effectiveWallpaperPreviewSrc.value),
)

let suppressNextWatch = false
const maxWidthDraft = ref(String(panelState.panelConfig.maxWidth ?? 1300))
const maxWidthError = ref('')

const wallpaperUrlError = computed(() => {
  const raw = (panelState.panelConfig.backgroundImageSrc || '').trim()
  if (!raw)
    return ''
  return toSafeCssUrl(raw) === 'none' ? t('apps.baseSettings.invalidImageUrl') : ''
})

watch(
  () => panelState.panelConfig.maxWidth,
  (val) => {
    const nextStr = String(val ?? 1300)
    if (maxWidthDraft.value !== nextStr)
      maxWidthDraft.value = nextStr
  },
)

const wallpaperCountLabel = computed(() => wallpaperList.value.length)

const maxWidthUnitOption = [
  { label: 'px', value: 'px' },
  { label: '%', value: '%' },
]

const SPACING_MAX_PX = 100

type SpacingConfigKey =
  | 'marginTop'
  | 'marginBottom'
  | 'marginX'
  | 'groupToGroupGapPx'
  | 'searchToBelowGapPx'
  | 'tabsToFirstGroupGapPx'
  | 'iconRowGapPx'
  | 'iconColGapPx'

const spacingSliderItems = computed<Array<{ key: SpacingConfigKey; label: string; defaultVal: number }>>(() => [
  { key: 'marginTop', label: t('apps.baseSettings.topMargin'), defaultVal: 35 },
  { key: 'marginBottom', label: t('apps.baseSettings.bottomMargin'), defaultVal: 35 },
  { key: 'marginX', label: t('apps.baseSettings.leftRightMargin'), defaultVal: 50 },
  { key: 'groupToGroupGapPx', label: t('apps.baseSettings.groupGap'), defaultVal: 35 },
  { key: 'searchToBelowGapPx', label: t('apps.baseSettings.headerToTopbarGap'), defaultVal: 35 },
  { key: 'tabsToFirstGroupGapPx', label: t('apps.baseSettings.topbarToFirstGroupGap'), defaultVal: 35 },
  { key: 'iconRowGapPx', label: t('apps.baseSettings.iconRowGap'), defaultVal: 15 },
  { key: 'iconColGapPx', label: t('apps.baseSettings.iconColGap'), defaultVal: 5 },
])

function getSpacingValue(key: SpacingConfigKey, defaultVal: number): number {
  const raw = Number(panelState.panelConfig[key])
  if (!Number.isFinite(raw))
    return defaultVal
  return Math.max(0, Math.min(SPACING_MAX_PX, Math.round(raw)))
}

function handleSpacingChange(key: SpacingConfigKey, val: number | number[] | null) {
  const num = Array.isArray(val) ? val[0] : val
  if (typeof num !== 'number' || !Number.isFinite(num))
    return
  panelState.panelConfig[key] = Math.max(0, Math.min(SPACING_MAX_PX, Math.round(num)))
}

const effectiveRadiusLabel = computed(() => {
  if (panelState.panelConfig.globalRadiusEnabled === false)
    return t('apps.baseSettings.radiusSquareLabel')
  const val = Number(panelState.panelConfig.globalRadiusPx ?? 16)
  return `${val}px`
})

type HeroSizeKey = 'topHeaderTitleSizePx' | 'topClockTimeSizePx' | 'topClockDateSizePx'
type HeroColorKey = 'topHeaderTitleColor' | 'topHeaderSepColor' | 'topClockTimeColor' | 'topClockDateColor'

const heroColorSwatches = [
  '#FFFFFF',
  'rgba(255, 255, 255, 0.72)',
  'rgba(255, 255, 255, 0.38)',
  '#111827',
  '#4B5563',
  'rgba(17, 24, 39, 0.26)',
  '#0F766E',
  '#2DD4BF',
  '#F59E0B',
  '#EF4444',
]

function getHeroSizeValue(key: HeroSizeKey, fallback: number, min: number, max: number): number {
  const raw = Number(panelState.panelConfig[key])
  if (!Number.isFinite(raw))
    return fallback
  return Math.max(min, Math.min(max, Math.round(raw)))
}

function handleHeroSizeChange(key: HeroSizeKey, val: number | number[] | null, min: number, max: number) {
  const num = Array.isArray(val) ? val[0] : val
  if (typeof num !== 'number' || !Number.isFinite(num))
    return
  panelState.panelConfig[key] = Math.max(min, Math.min(max, Math.round(num)))
}

function handleHeroColorChange(key: HeroColorKey, val: string | null) {
  panelState.panelConfig[key] = sanitizeHeroCssColor(val)
}

function renderHeroColorLabel(color: string | null): string {
  return color || t('apps.baseSettings.colorAuto')
}

const currentHeroTitleSize = computed(() =>
  getHeroSizeValue('topHeaderTitleSizePx', DEFAULT_HERO_TITLE_SIZE_PX, HERO_TITLE_SIZE_MIN_PX, HERO_TITLE_SIZE_MAX_PX),
)
const currentHeroTimeSize = computed(() =>
  getHeroSizeValue('topClockTimeSizePx', DEFAULT_HERO_TIME_SIZE_PX, HERO_TIME_SIZE_MIN_PX, HERO_TIME_SIZE_MAX_PX),
)
const currentHeroDateSize = computed(() =>
  getHeroSizeValue('topClockDateSizePx', DEFAULT_HERO_DATE_SIZE_PX, HERO_DATE_SIZE_MIN_PX, HERO_DATE_SIZE_MAX_PX),
)

const heroTitleBold = computed({
  get: () => panelState.panelConfig.topHeaderTitleBold !== false,
  set: (v: boolean) => { panelState.panelConfig.topHeaderTitleBold = v },
})
const heroSepBold = computed({
  get: () => panelState.panelConfig.topHeaderSepBold === true,
  set: (v: boolean) => { panelState.panelConfig.topHeaderSepBold = v },
})
const heroSepInputDraft = ref(sanitizeHeroSepText(panelState.panelConfig.topHeaderSepText) || DEFAULT_HERO_SEP_TEXT)
const isHeroSepComposing = ref(false)

watch(
  () => panelState.panelConfig.topHeaderSepText,
  (val) => {
    if (isHeroSepComposing.value)
      return
    const next = sanitizeHeroSepText(val)
    if (next === '' && heroSepInputDraft.value === '')
      return
    heroSepInputDraft.value = next || DEFAULT_HERO_SEP_TEXT
  },
)

function applyHeroSepText(raw: string, inputEl?: HTMLInputElement | null) {
  const trimmed = raw.trim()
  const chars = splitGraphemes(trimmed)
  let single = ''
  if (chars.length === 1) {
    single = chars[0]
  }
  else if (chars.length > 1) {
    const prev = sanitizeHeroSepText(panelState.panelConfig.topHeaderSepText)
    if (chars.length === 2 && prev)
      single = chars[0] === prev ? chars[1] : (chars[1] === prev ? chars[0] : chars[0])
    else
      single = chars[0]
  }
  heroSepInputDraft.value = single
  panelState.panelConfig.topHeaderSepText = single
  if (inputEl && inputEl.value !== single)
    inputEl.value = single
}

function handleHeroSepInput(e: Event) {
  const target = e.target as HTMLInputElement | null
  if (!target)
    return
  if (isHeroSepComposing.value) {
    heroSepInputDraft.value = target.value
    return
  }
  applyHeroSepText(target.value, target)
}

function handleHeroSepCompositionStart() {
  isHeroSepComposing.value = true
}

function handleHeroSepCompositionEnd(e: CompositionEvent) {
  isHeroSepComposing.value = false
  const target = e.target as HTMLInputElement | null
  if (!target)
    return
  applyHeroSepText(target.value, target)
}

function handleHeroSepFocus(e: FocusEvent) {
  const target = e.target as HTMLInputElement | null
  target?.select?.()
}

function handleHeroSepBlur(e: FocusEvent) {
  const target = e.target as HTMLInputElement | null
  const single = sanitizeHeroSepText(target ? target.value : heroSepInputDraft.value) || DEFAULT_HERO_SEP_TEXT
  heroSepInputDraft.value = single
  panelState.panelConfig.topHeaderSepText = single
  if (target && target.value !== single)
    target.value = single
}
const heroTimeBold = computed({
  get: () => panelState.panelConfig.topClockTimeBold !== false,
  set: (v: boolean) => { panelState.panelConfig.topClockTimeBold = v },
})
const heroDateBold = computed({
  get: () => panelState.panelConfig.topClockDateBold === true,
  set: (v: boolean) => { panelState.panelConfig.topClockDateBold = v },
})

const hasCustomLogoText = computed(() =>
  (panelState.panelConfig.logoText || '').trim() !== DEFAULT_LOGO_TEXT,
)

function resetLogoText() {
  if (!hasCustomLogoText.value)
    return
  panelState.panelConfig.logoText = DEFAULT_LOGO_TEXT
}

const hasCustomHeroStyle = computed(() => {
  const cfg = panelState.panelConfig
  return currentHeroTitleSize.value !== DEFAULT_HERO_TITLE_SIZE_PX
    || Boolean(cfg.topHeaderTitleColor)
    || cfg.topHeaderTitleBold === false
    || (sanitizeHeroSepText(cfg.topHeaderSepText) || DEFAULT_HERO_SEP_TEXT) !== DEFAULT_HERO_SEP_TEXT
    || Boolean(cfg.topHeaderSepColor)
    || cfg.topHeaderSepBold === true
    || currentHeroTimeSize.value !== DEFAULT_HERO_TIME_SIZE_PX
    || Boolean(cfg.topClockTimeColor)
    || cfg.topClockTimeBold === false
    || currentHeroDateSize.value !== DEFAULT_HERO_DATE_SIZE_PX
    || Boolean(cfg.topClockDateColor)
    || cfg.topClockDateBold === true
})

function resetHeroStyles() {
  panelState.panelConfig.topHeaderTitleSizePx = DEFAULT_HERO_TITLE_SIZE_PX
  panelState.panelConfig.topHeaderTitleColor = ''
  panelState.panelConfig.topHeaderTitleBold = true
  panelState.panelConfig.topHeaderSepText = DEFAULT_HERO_SEP_TEXT
  heroSepInputDraft.value = DEFAULT_HERO_SEP_TEXT
  panelState.panelConfig.topHeaderSepColor = ''
  panelState.panelConfig.topHeaderSepBold = false
  panelState.panelConfig.topClockTimeSizePx = DEFAULT_HERO_TIME_SIZE_PX
  panelState.panelConfig.topClockTimeColor = ''
  panelState.panelConfig.topClockTimeBold = true
  panelState.panelConfig.topClockDateSizePx = DEFAULT_HERO_DATE_SIZE_PX
  panelState.panelConfig.topClockDateColor = ''
  panelState.panelConfig.topClockDateBold = false
}

function handleUpdateMaxWidth(v: string) {
  maxWidthDraft.value = v
  const trimmed = v.trim()
  if (trimmed === '') {
    maxWidthError.value = t('apps.baseSettings.maxWidthInvalid')
    return
  }
  const n = Number(trimmed)
  if (Number.isFinite(n) && n > 0) {
    maxWidthError.value = ''
    panelState.panelConfig.maxWidth = n
  }
  else {
    maxWidthError.value = t('apps.baseSettings.maxWidthInvalid')
  }
}

function handleMaxWidthBlur() {
  const n = Number(maxWidthDraft.value.trim())
  if (Number.isFinite(n) && n > 0) {
    panelState.panelConfig.maxWidth = n
    maxWidthDraft.value = String(n)
    maxWidthError.value = ''
  }
  else {
    ms.warning(t('apps.baseSettings.maxWidthInvalid'))
    const cur = panelState.panelConfig.maxWidth
    const fallback = (cur && cur > 0) ? cur : 1300
    panelState.panelConfig.maxWidth = fallback
    maxWidthDraft.value = String(fallback)
    maxWidthError.value = ''
  }
}

async function loadWallpaperList() {
  wallpaperPickerLoading.value = true
  try {
    const { code, data, msg } = await getList<Common.ListResponse<File.Info[]>>('wallpaper')
    if (code === 0)
      wallpaperList.value = data.list || []
    else if (msg)
      ms.error(msg)
  }
  catch {
    ms.error(t('common.networkError'))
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
  panelState.panelConfig.backgroundImageSrc = src
  panelState.panelConfig.cleanCanvasMode = false
  wallpaperPickerShow.value = false
}

async function loadVideoList() {
  videoPickerLoading.value = true
  try {
    const { code, data, msg } = await getList<Common.ListResponse<File.Info[]>>('video')
    if (code === 0)
      videoList.value = data.list || []
    else if (msg)
      ms.error(msg)
  }
  catch {
    ms.error(t('common.networkError'))
  }
  finally {
    videoPickerLoading.value = false
  }
}

function openVideoPicker() {
  videoPickerShow.value = true
  if (videoList.value.length === 0)
    loadVideoList()
}

function handlePickVideo(src: string) {
  panelState.panelConfig.backgroundVideoSrc = src
  panelState.panelConfig.backgroundType = 1
  panelState.panelConfig.cleanCanvasMode = false
  videoPickerShow.value = false
}

function parseUploadResponse(event?: ProgressEvent) {
  const raw = (event?.target as XMLHttpRequest | null)?.response
  if (!raw)
    return null
  if (typeof raw === 'string') {
    try {
      return JSON.parse(raw)
    }
    catch {
      return null
    }
  }
  return raw as any
}

function handleUploadBackgroundError() {
  ms.error(t('common.uploadFail'))
}

async function handleUploadBackgroundFinish({
  file,
  event,
}: {
  file: UploadFileInfo
  event?: ProgressEvent
}) {
  try {
    const res = parseUploadResponse(event)
    if (res?.code === 0 && res.data?.imageUrl) {
      panelState.panelConfig.backgroundImageSrc = res.data.imageUrl
      panelState.panelConfig.backgroundType = 0
      panelState.panelConfig.cleanCanvasMode = false
      // 刷新壁纸库缓存，使新上传壁纸在“从已上传选择”中立即可见
      wallpaperList.value = []
      if (wallpaperPickerShow.value)
        loadWallpaperList()
      // 上传后立即保存面板配置，避免刷新后丢失
      await uploadCloud(false)
      ms.success(t('common.success'))
    }
    else {
      ms.error(res?.msg || t('common.uploadFail'))
    }
  }
  catch {
    ms.error(t('common.uploadFail'))
  }
  return file
}

function handleUploadVideoError() {
  ms.error(t('common.uploadFail'))
}

async function handleUploadVideoFinish({
  file,
  event,
}: {
  file: UploadFileInfo
  event?: ProgressEvent
}) {
  try {
    const res = parseUploadResponse(event)
    if (res?.code === 0 && (res.data?.videoUrl || res.data?.imageUrl)) {
      panelState.panelConfig.backgroundVideoSrc = res.data.videoUrl || res.data.imageUrl
      panelState.panelConfig.backgroundType = 1
      panelState.panelConfig.cleanCanvasMode = false
      await uploadCloud(false)
      ms.success(t('common.success'))
    }
    else {
      ms.error(res?.msg || t('common.uploadFail'))
    }
  }
  catch {
    ms.error(t('common.uploadFail'))
  }
  return file
}

async function uploadCloud(showToast = true) {
  saving.value = true
  try {
    const { ok, msg } = await panelState.savePanelConfigToCloud()
    if (ok) {
      if (showToast)
        ms.success(t('apps.baseSettings.configSaved'))
    }
    else {
      ms.error(t('apps.baseSettings.configFailed', { message: msg || '' }))
    }
  }
  finally {
    saving.value = false
  }
}

function resetPanelConfig() {
  const preservedLinkSlotNames = { ...(panelState.panelConfig.linkSlotNames || {}) }
  const preservedLinkSlotFilterOnly = Boolean(panelState.panelConfig.linkSlotFilterOnly)
  suppressNextWatch = true
  panelState.resetPanelConfig()
  panelState.panelConfig.linkSlotNames = preservedLinkSlotNames
  panelState.panelConfig.linkSlotFilterOnly = preservedLinkSlotFilterOnly
  uploadCloud(true)
  nextTick(() => {
    suppressNextWatch = false
  })
}

// 从「直角 0px」重新开启全局圆角开关时，自动恢复默认 16px 避免界面无响应
watch(
  () => panelState.panelConfig.globalRadiusEnabled,
  (enabled, prev) => {
    if (enabled === true && prev === false && (!panelState.panelConfig.globalRadiusPx || panelState.panelConfig.globalRadiusPx <= 0))
      panelState.panelConfig.globalRadiusPx = 16
  },
)

watch(
  () => panelState.panelConfig,
  () => {
    if (suppressNextWatch) {
      suppressNextWatch = false
      return
    }
    panelState.schedulePanelConfigSave(650)
  },
  { deep: true },
)

onBeforeUnmount(() => {
  panelState.flushPendingPanelConfigSave()
})
</script>

<template>
  <div class="sp-settings-flow">
    <!-- 1. 全局圆角与透明度 -->
    <section class="sp-section">
      <div class="sp-section-head">
        <h3 class="sp-section-title">
          {{ $t('apps.baseSettings.themeAndRadiusTitle') }}
        </h3>
        <span class="sp-section-desc">{{ $t('apps.baseSettings.themeAndRadiusDesc') }}</span>
      </div>

      <div class="sp-radius-panel !mt-0">
        <div class="sp-setting-row !border-0 !py-0">
          <div class="sp-row-meta">
            <div class="sp-row-label flex items-center gap-2">
              <span>{{ $t('apps.baseSettings.globalRadiusEnabled') }}</span>
              <span class="sp-value-chip font-mono-tabular">{{ effectiveRadiusLabel }}</span>
            </div>
            <div class="sp-row-hint">
              {{ $t('apps.baseSettings.globalRadiusHint') }}
            </div>
          </div>
          <NSwitch v-model:value="panelState.panelConfig.globalRadiusEnabled" />
        </div>

        <div class="sp-radius-controls" :class="{ 'is-disabled': panelState.panelConfig.globalRadiusEnabled === false }">
          <SliderStepperRow
            :label="$t('apps.baseSettings.globalRadiusPx')"
            :value="currentGlobalRadiusPx"
            :min="0"
            :max="30"
            :step="1"
            unit="px"
            :disabled="panelState.panelConfig.globalRadiusEnabled === false"
            @update:value="handleUpdateGlobalRadiusPx"
          />
        </div>
      </div>

      <!-- 统一控件背景色透明度 -->
      <div class="sp-radius-panel">
        <div class="sp-setting-row !border-0 !py-0">
          <div class="sp-row-meta">
            <div class="sp-row-label flex items-center gap-2">
              <span>{{ $t('apps.baseSettings.controlBgOpacity') }}</span>
              <span class="sp-value-chip font-mono-tabular">{{ currentControlTransparency }}%</span>
            </div>
            <div class="sp-row-hint">
              {{ $t('apps.baseSettings.controlBgOpacityHint') }}
            </div>
          </div>

          <div class="sp-opacity-swatches" aria-hidden="true">
            <span class="sp-opacity-swatch-item" :title="$t('apps.baseSettings.swatchLightTitle')">
              <span class="sp-opacity-swatch sp-checkerboard">
                <span class="sp-opacity-swatch-fill" :style="{ backgroundColor: lightControlPreviewBg }" />
              </span>
              <span class="sp-opacity-swatch-tag">{{ $t('apps.baseSettings.swatchLightTag') }}</span>
            </span>
            <span class="sp-opacity-swatch-item" :title="$t('apps.baseSettings.swatchDarkTitle')">
              <span class="sp-opacity-swatch sp-checkerboard">
                <span class="sp-opacity-swatch-fill" :style="{ backgroundColor: darkControlPreviewBg }" />
              </span>
              <span class="sp-opacity-swatch-tag">{{ $t('apps.baseSettings.swatchDarkTag') }}</span>
            </span>
          </div>
        </div>

        <div class="sp-radius-controls sp-opacity-controls">
          <SliderStepperRow
            :label="$t('apps.baseSettings.controlBgOpacityLabel')"
            :value="currentControlTransparency"
            :min="0"
            :max="100"
            :step="1"
            unit="%"
            @update:value="handleUpdateControlTransparency"
          />

          <SliderStepperRow
            :label="$t('apps.baseSettings.controlBgHoverOpacityLabel')"
            :value="currentControlHoverTransparency"
            :min="0"
            :max="100"
            :step="1"
            unit="%"
            @update:value="handleUpdateControlHoverTransparency"
          />
        </div>
      </div>
    </section>

    <!-- 2. 画布与壁纸 -->
    <section class="sp-section">
      <div class="sp-section-head">
        <h3 class="sp-section-title">
          {{ $t('apps.baseSettings.canvasWallpaperTitle') }}
        </h3>
        <span class="sp-section-desc">{{ $t('apps.baseSettings.canvasWallpaperDesc') }}</span>
      </div>

      <div class="sp-setting-row">
        <div class="sp-row-meta">
          <div class="sp-row-label">
            {{ $t('apps.baseSettings.cleanCanvasMode') }}
          </div>
          <div class="sp-row-hint">
            {{ $t('apps.baseSettings.cleanCanvasHint') }}
          </div>
        </div>
        <NSwitch v-model:value="wallpaperEnabled" />
      </div>

      <div v-if="wallpaperEnabled" class="sp-wallpaper-block">
        <!-- 背景类型：静态图片 / 动态视频 / 动态网页 -->
        <div class="sp-setting-row">
          <div class="sp-row-meta">
            <div class="sp-row-label">
              {{ $t('apps.baseSettings.backgroundType') }}
            </div>
            <div class="sp-row-hint">
              {{ $t('apps.baseSettings.backgroundTypeHint') }}
            </div>
          </div>
          <NSelect
            v-model:value="activeBackgroundType"
            size="small"
            style="width: 132px;"
            :options="backgroundTypeOptions"
          />
        </div>

        <template v-if="activeBackgroundType === 0">
        <NUpload
          action="/api/file/uploadImg?fileType=wallpaper"
          :show-file-list="false"
          name="imgfile"
          :headers="{ token: authStore.token as string }"
          :directory-dnd="true"
          @finish="handleUploadBackgroundFinish"
          @error="handleUploadBackgroundError"
        >
          <NUploadDragger class="!p-0 overflow-hidden">
            <div
              class="sp-wallpaper-preview"
              :style="{ backgroundImage: effectiveWallpaperPreviewCss }"
            >
              <span class="sp-wallpaper-overlay-text">{{ $t('apps.baseSettings.uploadOrDragText') }}</span>
            </div>
          </NUploadDragger>
        </NUpload>

        <div class="flex flex-wrap items-center justify-between gap-2 mt-2">
          <div class="flex items-center gap-2">
            <span class="text-xs" style="color: var(--sp-ink-secondary);">{{ $t('apps.baseSettings.customImageAddress') }}</span>
            <NSwitch v-model:value="showWallpaperInput" size="small" />
          </div>
          <NButton size="small" secondary @click="openWallpaperPicker">
            {{ $t('apps.baseSettings.pickUploadedWallpaper', { count: wallpaperCountLabel }) }}
          </NButton>
        </div>

        <div v-if="showWallpaperInput" class="mt-2">
          <NInput
            v-model:value="panelState.panelConfig.backgroundImageSrc"
            type="text"
            size="small"
            clearable
            :status="wallpaperUrlError ? 'error' : undefined"
            :input-props="{ 'aria-invalid': wallpaperUrlError ? 'true' : undefined }"
            @blur="() => { if (wallpaperUrlError) ms.warning(wallpaperUrlError) }"
          />
        </div>
        </template>

        <!-- 动态视频背景：支持上传视频文件或填写视频链接 -->
        <template v-else-if="activeBackgroundType === 1">
          <div class="sp-setting-row mt-2">
            <div class="sp-row-meta">
              <div class="sp-row-label">
                {{ $t('apps.baseSettings.videoBackgroundAddress') }}
              </div>
              <div class="sp-row-hint">
                {{ $t('apps.baseSettings.videoBackgroundHint') }}
              </div>
            </div>
          </div>
          <NUpload
            action="/api/file/uploadVideo"
            :show-file-list="false"
            name="file"
            accept="video/mp4,video/webm,video/ogg,.mp4,.webm,.ogg,.ogv,.m4v"
            :headers="{ token: authStore.token as string }"
            :directory-dnd="true"
            @finish="handleUploadVideoFinish"
            @error="handleUploadVideoError"
          >
            <NUploadDragger class="!p-0">
              <div class="sp-video-upload-box">
                <span>{{ $t('apps.baseSettings.videoBackgroundUpload') }}</span>
              </div>
            </NUploadDragger>
          </NUpload>
          <div class="mt-2 flex flex-wrap items-center justify-between gap-2">
            <span class="text-xs" style="color: var(--sp-ink-secondary);">
              {{ $t('apps.baseSettings.videoBackgroundOrLink') }}
            </span>
            <NButton size="small" secondary @click="openVideoPicker">
              {{ $t('apps.baseSettings.pickUploadedVideo', { count: videoList.length }) }}
            </NButton>
          </div>
          <NInput
            v-model:value="panelState.panelConfig.backgroundVideoSrc"
            class="mt-2"
            type="text"
            size="small"
            clearable
            :placeholder="$t('apps.baseSettings.videoBackgroundPlaceholder')"
          />
        </template>

        <!-- 动态网页背景：安装、切换、开关 -->
        <template v-else>
          <div class="sp-setting-row mt-2">
            <div class="sp-row-meta">
              <div class="sp-row-label">
                {{ $t('apps.baseSettings.webBackgroundTitle') }}
              </div>
              <div class="sp-row-hint">
                {{ $t('apps.baseSettings.webBackgroundHint') }}
              </div>
            </div>
            <NButton size="small" secondary :loading="webBgLoading" @click="loadWebBackgrounds">
              {{ $t('apps.baseSettings.webBackgroundRefresh') }}
            </NButton>
          </div>

          <div v-if="webBgList.length === 0" class="mt-2 text-xs" style="color: var(--sp-ink-secondary);">
            {{ $t('apps.baseSettings.webBackgroundEmpty') }}
          </div>
          <div v-else class="sp-webbg-list mt-2">
            <div v-for="bg in webBgList" :key="bg.id" class="sp-webbg-row">
              <div class="sp-webbg-meta">
                <span class="sp-webbg-name">{{ bg.name }}</span>
                <span class="sp-webbg-date">{{ bg.installedAt }}</span>
                <span v-if="bg.needEntry" class="sp-webbg-entry-hint">
                  {{ $t('apps.baseSettings.webBackgroundNeedEntry') }}
                </span>
                <span v-else-if="bg.entry" class="sp-webbg-entry-hint">
                  {{ bg.entry }}
                </span>
              </div>
              <div class="sp-webbg-actions">
                <NButton
                  v-if="bg.candidates && bg.candidates.length > 1"
                  size="tiny"
                  quaternary
                  @click="openWebBackgroundEntryPicker(bg)"
                >
                  {{ $t('apps.baseSettings.webBackgroundChangeEntry') }}
                </NButton>
                <NButton
                  size="tiny"
                  secondary
                  :type="isWebBackgroundActive(bg) ? 'primary' : 'default'"
                  @click="useWebBackground(bg)"
                >
                  {{ isWebBackgroundActive(bg) ? $t('apps.baseSettings.webBackgroundInUse') : $t('apps.baseSettings.webBackgroundUse') }}
                </NButton>
                <NButton size="tiny" quaternary type="error" @click="deleteWebBackground(bg)">
                  {{ $t('apps.baseSettings.webBackgroundDelete') }}
                </NButton>
              </div>
            </div>
          </div>

          <div class="mt-3">
            <NInputGroup>
              <NInput
                v-model:value="webBgUrl"
                size="small"
                clearable
                :placeholder="$t('apps.baseSettings.webBackgroundInstallPlaceholder')"
              />
              <NButton size="small" :loading="webBgInstalling" @click="installWebBackgroundFromUrl">
                {{ $t('apps.baseSettings.webBackgroundInstallUrl') }}
              </NButton>
            </NInputGroup>
          </div>

          <div class="mt-2">
            <NUpload
              :action="webBackgroundUploadAction"
              :show-file-list="false"
              name="file"
              accept=".zip,.html,.htm"
              :headers="{ token: authStore.token as string }"
              @finish="handleWebBackgroundUploadFinish"
            >
              <NButton size="small" secondary>
                {{ $t('apps.baseSettings.webBackgroundUpload') }}
              </NButton>
            </NUpload>
          </div>

          <div class="sp-setting-row mt-3">
            <div class="sp-row-meta">
              <div class="sp-row-label">
                {{ $t('apps.baseSettings.webBackgroundBuiltin') }}
              </div>
              <div class="sp-row-hint">
                {{ $t('apps.baseSettings.webBackgroundBuiltinHint') }}
              </div>
            </div>
            <NButton
              size="small"
              secondary
              :type="!panelState.panelConfig.backgroundWebSrc ? 'primary' : 'default'"
              @click="useBuiltinWebBackground"
            >
              {{ !panelState.panelConfig.backgroundWebSrc ? $t('apps.baseSettings.webBackgroundInUse') : $t('apps.baseSettings.webBackgroundUseBuiltin') }}
            </NButton>
          </div>

          <div class="sp-setting-row mt-3">
            <div class="sp-row-meta">
              <div class="sp-row-label">
                {{ $t('apps.baseSettings.webBackgroundIgnoreBlur') }}
              </div>
            </div>
            <NSwitch v-model:value="panelState.panelConfig.backgroundWebIgnoreBlur" />
          </div>
          <div class="sp-setting-row">
            <div class="sp-row-meta">
              <div class="sp-row-label">
                {{ $t('apps.baseSettings.webBackgroundIgnoreMask') }}
              </div>
            </div>
            <NSwitch v-model:value="panelState.panelConfig.backgroundWebIgnoreMask" />
          </div>
          <div class="sp-setting-row">
            <div class="sp-row-meta">
              <div class="sp-row-label">
                {{ $t('apps.baseSettings.webBackgroundOnTop') }}
              </div>
              <div class="sp-row-hint">
                {{ $t('apps.baseSettings.webBackgroundOnTopHint') }}
              </div>
            </div>
            <NSwitch v-model:value="panelState.panelConfig.backgroundWebOnTop" />
          </div>
        </template>

        <SliderStepperRow
          class="mt-3"
          :label="$t('apps.baseSettings.vague')"
          :value="currentBackgroundBlur"
          :min="0"
          :max="40"
          :step="1"
          unit="px"
          @update:value="handleUpdateBackgroundBlur"
        />

        <div class="sp-sliders-grid mt-2.5">
          <SliderStepperRow
            :label="$t('apps.baseSettings.maskLight')"
            :value="currentMaskLightPercent"
            :min="0"
            :max="90"
            :step="1"
            unit="%"
            @update:value="(v: number) => handleUpdateMaskPercent('backgroundMaskLight', v)"
          />
          <SliderStepperRow
            :label="$t('apps.baseSettings.maskDark')"
            :value="currentMaskDarkPercent"
            :min="0"
            :max="90"
            :step="1"
            unit="%"
            @update:value="(v: number) => handleUpdateMaskPercent('backgroundMaskDark', v)"
          />
        </div>
      </div>
    </section>

    <!-- 3. 顶栏与搜索组件 -->
    <section class="sp-section">
      <div class="sp-section-head">
        <h3 class="sp-section-title">
          {{ $t('apps.baseSettings.topbarSectionTitle') }}
        </h3>
      </div>

      <div class="sp-two-col">
        <div class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.showTopHeader') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.topHeaderShow" size="small" />
        </div>
        <div class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.showTopClock') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.topClockShow" size="small" />
        </div>
        <div class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.showSearchBox') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.searchBoxShow" size="small" />
        </div>
        <div v-if="panelState.panelConfig.searchBoxShow" class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.searchBarSearchItem') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.searchBoxSearchIcon" size="small" />
        </div>
      </div>

      <div class="mt-3">
        <div class="sp-field-label-row">
          <span class="sp-field-label !mb-0">{{ $t('apps.baseSettings.brandTitleLabel') }}</span>
          <button
            type="button"
            class="sp-inline-reset-link"
            :disabled="!hasCustomLogoText"
            @click="resetLogoText"
          >
            <span>{{ $t('apps.baseSettings.heroStyleReset') }}</span>
            <svg
              viewBox="0 0 16 16"
              fill="none"
              stroke="currentColor"
              stroke-width="1.6"
              stroke-linecap="round"
              stroke-linejoin="round"
              class="sp-inline-reset-arrow"
              aria-hidden="true"
            >
              <path d="M6 3.75 10.25 8 6 12.25" />
            </svg>
          </button>
        </div>
        <NInput
          v-model:value="panelState.panelConfig.logoText"
          type="text"
          show-count
          :maxlength="20"
          placeholder="XH-Panel"
        />
      </div>

      <!-- 顶栏标题、分隔线、时间与日期字号/颜色/加粗独立定义 -->
      <div class="sp-radius-panel sp-hero-style-panel">
        <div class="sp-hero-style-head">
          <div class="sp-row-meta">
            <div class="sp-row-label">
              {{ $t('apps.baseSettings.heroStyleTitle') }}
            </div>
            <div class="sp-row-hint">
              {{ $t('apps.baseSettings.heroStyleHint') }}
            </div>
          </div>
          <NButton
            v-if="hasCustomHeroStyle"
            size="tiny"
            secondary
            @click="resetHeroStyles"
          >
            {{ $t('apps.baseSettings.heroStyleReset') }}
          </NButton>
        </div>

        <div class="sp-hero-style-list">
          <!-- 1. 标题文字 -->
          <div class="sp-hero-style-item" :class="{ 'is-disabled': panelState.panelConfig.topHeaderShow === false }">
            <div class="sp-hero-item-head">
              <span class="sp-hero-item-name">{{ $t('apps.baseSettings.heroTitleItem') }}</span>
              <div class="sp-hero-item-controls">
                <div class="sp-hero-color-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.colorLabel') }}</span>
                  <div class="sp-hero-color-wrap" :class="{ 'is-auto': !panelState.panelConfig.topHeaderTitleColor }">
                    <NColorPicker
                      :value="panelState.panelConfig.topHeaderTitleColor || null"
                      size="small"
                      :modes="['hex', 'rgb']"
                      :show-alpha="true"
                      :actions="['clear']"
                      :swatches="heroColorSwatches"
                      :render-label="renderHeroColorLabel"
                      class="sp-hero-color-picker"
                      @update:value="(v: string | null) => handleHeroColorChange('topHeaderTitleColor', v)"
                    />
                    <span v-if="!panelState.panelConfig.topHeaderTitleColor" class="sp-hero-color-auto-hint" aria-hidden="true">
                      {{ $t('apps.baseSettings.colorAuto') }}
                    </span>
                  </div>
                  <button
                    v-if="panelState.panelConfig.topHeaderTitleColor"
                    type="button"
                    class="sp-hero-color-clear"
                    :title="$t('apps.baseSettings.colorAuto')"
                    :aria-label="$t('apps.baseSettings.colorAuto')"
                    @click="handleHeroColorChange('topHeaderTitleColor', '')"
                  >
                    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" class="w-3 h-3" aria-hidden="true">
                      <path d="m4.5 4.5 7 7m0-7-7 7" stroke-linecap="round" />
                    </svg>
                  </button>
                </div>
                <label class="sp-hero-bold-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.boldLabel') }}</span>
                  <NSwitch v-model:value="heroTitleBold" size="small" />
                </label>
              </div>
            </div>
            <SliderStepperRow
              :label="$t('apps.baseSettings.fontSizeLabel')"
              :aria-label="`${$t('apps.baseSettings.heroTitleItem')} ${$t('apps.baseSettings.fontSizeLabel')}`"
              :value="currentHeroTitleSize"
              :min="HERO_TITLE_SIZE_MIN_PX"
              :max="HERO_TITLE_SIZE_MAX_PX"
              :step="1"
              unit="px"
              @update:value="(v: number) => handleHeroSizeChange('topHeaderTitleSizePx', v, HERO_TITLE_SIZE_MIN_PX, HERO_TITLE_SIZE_MAX_PX)"
            />
          </div>

          <!-- 2. 中间分隔 | -->
          <div
            class="sp-hero-style-item"
            :class="{ 'is-disabled': panelState.panelConfig.topHeaderShow === false || panelState.panelConfig.topClockShow === false }"
          >
            <div class="sp-hero-item-head">
              <div class="sp-hero-item-name-group">
                <span class="sp-hero-item-name">{{ $t('apps.baseSettings.heroSepItem') }}</span>
                <input
                  :value="heroSepInputDraft"
                  type="text"
                  class="sp-hero-sep-input"
                  placeholder="|"
                  autocomplete="off"
                  spellcheck="false"
                  :aria-label="$t('apps.baseSettings.heroSepItem')"
                  @input="handleHeroSepInput"
                  @compositionstart="handleHeroSepCompositionStart"
                  @compositionend="handleHeroSepCompositionEnd"
                  @focus="handleHeroSepFocus"
                  @blur="handleHeroSepBlur"
                >
              </div>
              <div class="sp-hero-item-controls">
                <div class="sp-hero-color-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.colorLabel') }}</span>
                  <div class="sp-hero-color-wrap" :class="{ 'is-auto': !panelState.panelConfig.topHeaderSepColor }">
                    <NColorPicker
                      :value="panelState.panelConfig.topHeaderSepColor || null"
                      size="small"
                      :modes="['hex', 'rgb']"
                      :show-alpha="true"
                      :actions="['clear']"
                      :swatches="heroColorSwatches"
                      :render-label="renderHeroColorLabel"
                      class="sp-hero-color-picker"
                      @update:value="(v: string | null) => handleHeroColorChange('topHeaderSepColor', v)"
                    />
                    <span v-if="!panelState.panelConfig.topHeaderSepColor" class="sp-hero-color-auto-hint" aria-hidden="true">
                      {{ $t('apps.baseSettings.colorAuto') }}
                    </span>
                  </div>
                  <button
                    v-if="panelState.panelConfig.topHeaderSepColor"
                    type="button"
                    class="sp-hero-color-clear"
                    :title="$t('apps.baseSettings.colorAuto')"
                    :aria-label="$t('apps.baseSettings.colorAuto')"
                    @click="handleHeroColorChange('topHeaderSepColor', '')"
                  >
                    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" class="w-3 h-3" aria-hidden="true">
                      <path d="m4.5 4.5 7 7m0-7-7 7" stroke-linecap="round" />
                    </svg>
                  </button>
                </div>
                <label class="sp-hero-bold-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.boldLabel') }}</span>
                  <NSwitch v-model:value="heroSepBold" size="small" />
                </label>
              </div>
            </div>
          </div>

          <!-- 3. 时间 -->
          <div class="sp-hero-style-item" :class="{ 'is-disabled': panelState.panelConfig.topClockShow === false }">
            <div class="sp-hero-item-head">
              <span class="sp-hero-item-name">{{ $t('apps.baseSettings.heroClockTimeItem') }}</span>
              <div class="sp-hero-item-controls">
                <div class="sp-hero-color-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.colorLabel') }}</span>
                  <div class="sp-hero-color-wrap" :class="{ 'is-auto': !panelState.panelConfig.topClockTimeColor }">
                    <NColorPicker
                      :value="panelState.panelConfig.topClockTimeColor || null"
                      size="small"
                      :modes="['hex', 'rgb']"
                      :show-alpha="true"
                      :actions="['clear']"
                      :swatches="heroColorSwatches"
                      :render-label="renderHeroColorLabel"
                      class="sp-hero-color-picker"
                      @update:value="(v: string | null) => handleHeroColorChange('topClockTimeColor', v)"
                    />
                    <span v-if="!panelState.panelConfig.topClockTimeColor" class="sp-hero-color-auto-hint" aria-hidden="true">
                      {{ $t('apps.baseSettings.colorAuto') }}
                    </span>
                  </div>
                  <button
                    v-if="panelState.panelConfig.topClockTimeColor"
                    type="button"
                    class="sp-hero-color-clear"
                    :title="$t('apps.baseSettings.colorAuto')"
                    :aria-label="$t('apps.baseSettings.colorAuto')"
                    @click="handleHeroColorChange('topClockTimeColor', '')"
                  >
                    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" class="w-3 h-3" aria-hidden="true">
                      <path d="m4.5 4.5 7 7m0-7-7 7" stroke-linecap="round" />
                    </svg>
                  </button>
                </div>
                <label class="sp-hero-bold-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.boldLabel') }}</span>
                  <NSwitch v-model:value="heroTimeBold" size="small" />
                </label>
              </div>
            </div>
            <SliderStepperRow
              :label="$t('apps.baseSettings.fontSizeLabel')"
              :aria-label="`${$t('apps.baseSettings.heroClockTimeItem')} ${$t('apps.baseSettings.fontSizeLabel')}`"
              :value="currentHeroTimeSize"
              :min="HERO_TIME_SIZE_MIN_PX"
              :max="HERO_TIME_SIZE_MAX_PX"
              :step="1"
              unit="px"
              @update:value="(v: number) => handleHeroSizeChange('topClockTimeSizePx', v, HERO_TIME_SIZE_MIN_PX, HERO_TIME_SIZE_MAX_PX)"
            />
          </div>

          <!-- 4. 日期 -->
          <div class="sp-hero-style-item" :class="{ 'is-disabled': panelState.panelConfig.topClockShow === false }">
            <div class="sp-hero-item-head">
              <span class="sp-hero-item-name">{{ $t('apps.baseSettings.heroClockDateItem') }}</span>
              <div class="sp-hero-item-controls">
                <div class="sp-hero-color-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.colorLabel') }}</span>
                  <div class="sp-hero-color-wrap" :class="{ 'is-auto': !panelState.panelConfig.topClockDateColor }">
                    <NColorPicker
                      :value="panelState.panelConfig.topClockDateColor || null"
                      size="small"
                      :modes="['hex', 'rgb']"
                      :show-alpha="true"
                      :actions="['clear']"
                      :swatches="heroColorSwatches"
                      :render-label="renderHeroColorLabel"
                      class="sp-hero-color-picker"
                      @update:value="(v: string | null) => handleHeroColorChange('topClockDateColor', v)"
                    />
                    <span v-if="!panelState.panelConfig.topClockDateColor" class="sp-hero-color-auto-hint" aria-hidden="true">
                      {{ $t('apps.baseSettings.colorAuto') }}
                    </span>
                  </div>
                  <button
                    v-if="panelState.panelConfig.topClockDateColor"
                    type="button"
                    class="sp-hero-color-clear"
                    :title="$t('apps.baseSettings.colorAuto')"
                    :aria-label="$t('apps.baseSettings.colorAuto')"
                    @click="handleHeroColorChange('topClockDateColor', '')"
                  >
                    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" class="w-3 h-3" aria-hidden="true">
                      <path d="m4.5 4.5 7 7m0-7-7 7" stroke-linecap="round" />
                    </svg>
                  </button>
                </div>
                <label class="sp-hero-bold-group">
                  <span class="sp-hero-mini-label">{{ $t('apps.baseSettings.boldLabel') }}</span>
                  <NSwitch v-model:value="heroDateBold" size="small" />
                </label>
              </div>
            </div>
            <SliderStepperRow
              :label="$t('apps.baseSettings.fontSizeLabel')"
              :aria-label="`${$t('apps.baseSettings.heroClockDateItem')} ${$t('apps.baseSettings.fontSizeLabel')}`"
              :value="currentHeroDateSize"
              :min="HERO_DATE_SIZE_MIN_PX"
              :max="HERO_DATE_SIZE_MAX_PX"
              :step="1"
              unit="px"
              @update:value="(v: number) => handleHeroSizeChange('topClockDateSizePx', v, HERO_DATE_SIZE_MIN_PX, HERO_DATE_SIZE_MAX_PX)"
            />
          </div>
        </div>
      </div>
    </section>

    <!-- 4. 版面与间距 -->
    <section class="sp-section">
      <div class="sp-section-head">
        <h3 class="sp-section-title">
          {{ $t('apps.baseSettings.contentArea') }}
        </h3>
      </div>

      <div class="sp-two-col">
        <div class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.leftCatalogShow') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.leftCatalogShow" size="small" />
        </div>
        <div class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.rightScrollBarShow') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.rightScrollBarShow" size="small" />
        </div>
        <div class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.itemHoverDescriptionShow') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.itemHoverDescriptionShow" size="small" />
        </div>
        <div class="sp-compact-switch">
          <span>{{ $t('apps.baseSettings.itemRightMenuDescriptionShow') }}</span>
          <NSwitch v-model:value="panelState.panelConfig.itemRightMenuDescriptionShow" size="small" />
        </div>
      </div>

      <div class="mt-3 flex items-center justify-between gap-3">
        <span class="sp-field-label !mb-0">{{ $t('apps.baseSettings.maxWidth') }}</span>
        <NInputGroup style="width: 184px;">
          <NInput
            :value="maxWidthDraft"
            size="small"
            placeholder="1300"
            :status="maxWidthError ? 'error' : undefined"
            :input-props="{ 'inputmode': 'decimal', 'aria-invalid': maxWidthError ? 'true' : undefined }"
            @update:value="handleUpdateMaxWidth"
            @blur="handleMaxWidthBlur"
          />
          <NSelect
            v-model:value="panelState.panelConfig.maxWidthUnit"
            :style="{ width: '74px' }"
            :options="maxWidthUnitOption"
            size="small"
          />
        </NInputGroup>
      </div>

      <div class="sp-sliders-grid mt-3">
        <SliderStepperRow
          v-for="item in spacingSliderItems"
          :key="item.key"
          :label="item.label"
          :value="getSpacingValue(item.key, item.defaultVal)"
          :min="0"
          :max="SPACING_MAX_PX"
          :step="1"
          unit="px"
          @update:value="(v: number) => handleSpacingChange(item.key, v)"
        />
      </div>
    </section>

    <!-- 6. 自定义页脚 -->
    <section class="sp-section">
      <div class="sp-section-head">
        <h3 class="sp-section-title">
          {{ $t('apps.baseSettings.customFooter') }}
        </h3>
        <span class="sp-section-desc">{{ $t('apps.baseSettings.customFooterDesc') }}</span>
      </div>
      <NInput
        v-model:value="panelState.panelConfig.footerHtml"
        type="textarea"
        :rows="2"
        clearable
        :placeholder="$t('apps.baseSettings.customFooterPlaceholder')"
      />
    </section>

    <!-- 底部操作 -->
    <div class="sp-settings-footer">
      <NPopconfirm :positive-button-props="{ type: 'error' }" @positive-click="resetPanelConfig">
        <template #trigger>
          <NButton size="small" secondary type="error">
            {{ $t('common.reset') }}
          </NButton>
        </template>
        {{ $t('apps.baseSettings.resetWarnText') }}
      </NPopconfirm>

      <NButton size="small" type="primary" :loading="saving" @click="uploadCloud(true)">
        <template #icon>
          <SvgIcon icon="lucide:save" />
        </template>
        {{ $t('common.save') }}
      </NButton>
    </div>

    <!-- 已上传壁纸选择弹窗 -->
    <RoundCardModal v-model:show="wallpaperPickerShow" style="max-width: 960px; width: 94vw;" size="small" :title="$t('apps.baseSettings.pickWallpaperModalTitle')">
      <div class="sp-wall-picker-body">
        <div class="sp-wall-picker-toolbar">
          <span class="text-xs" style="color: var(--sp-ink-muted);">{{ $t('apps.baseSettings.pickWallpaperHint') }}</span>
          <NButton size="small" secondary :loading="wallpaperPickerLoading" @click="loadWallpaperList">
            {{ $t('common.refresh') }}
          </NButton>
        </div>

        <div v-if="wallpaperPickerLoading" class="flex justify-center py-8">
          <NSpin size="small" />
        </div>
        <div v-else-if="wallpaperList.length === 0" class="py-8 text-center text-sm" style="color: var(--sp-ink-muted);">
          {{ $t('apps.baseSettings.noUploadedWallpaper') }}
        </div>

        <div v-else class="sp-wall-picker-scroll show-native-scrollbar">
          <NGrid cols="2 500:3 800:4" :x-gap="12" :y-gap="12">
            <NGridItem v-for="it in wallpaperList" :key="it.id ?? it.src">
              <button type="button" class="sp-wall-card" @click="handlePickWallpaper(it.src)">
                <div class="sp-wall-thumb" :style="{ backgroundImage: toSafeCssUrl(it.src) }" />
                <div class="sp-wall-name">
                  {{ it.fileName }}
                </div>
              </button>
            </NGridItem>
          </NGrid>
        </div>
      </div>
    </RoundCardModal>

    <!-- 已上传视频选择弹窗 -->
    <RoundCardModal v-model:show="videoPickerShow" style="max-width: 860px; width: 94vw;" size="small" :title="$t('apps.baseSettings.pickVideoModalTitle')">
      <div class="sp-wall-picker-body">
        <div class="sp-wall-picker-toolbar">
          <span class="text-xs" style="color: var(--sp-ink-muted);">{{ $t('apps.baseSettings.pickVideoHint') }}</span>
          <NButton size="small" secondary :loading="videoPickerLoading" @click="loadVideoList">
            {{ $t('common.refresh') }}
          </NButton>
        </div>
        <div v-if="videoPickerLoading" class="flex justify-center py-8">
          <NSpin size="small" />
        </div>
        <div v-else-if="videoList.length === 0" class="py-8 text-center text-sm" style="color: var(--sp-ink-muted);">
          {{ $t('apps.baseSettings.noUploadedVideo') }}
        </div>
        <div v-else class="sp-wall-picker-scroll show-native-scrollbar">
          <div class="sp-video-pick-list">
            <button v-for="it in videoList" :key="it.id ?? it.src" type="button" class="sp-video-pick-card" @click="handlePickVideo(it.src)">
              <span class="sp-video-pick-icon">▶</span>
              <span class="sp-video-pick-name">{{ it.fileName }}</span>
            </button>
          </div>
        </div>
      </div>
    </RoundCardModal>

    <!-- 多 HTML 背景包：选择 / 更换入口页面 -->
    <RoundCardModal v-model:show="webBgEntryPickerShow" style="max-width: 520px; width: 92vw;" size="small" :title="$t('apps.baseSettings.webBackgroundChooseEntry')">
      <div class="sp-webbg-entry-body">
        <p class="text-xs" style="color: var(--sp-ink-muted); margin-bottom: 12px;">
          {{ $t('apps.baseSettings.webBackgroundChooseEntryHint') }}
        </p>
        <NSelect
          v-model:value="webBgEntryValue"
          size="small"
          :options="webBgEntryOptions"
          :placeholder="$t('apps.baseSettings.webBackgroundEntryLabel')"
        />
        <div class="flex justify-end" style="gap: 8px; margin-top: 16px;">
          <NButton size="small" @click="webBgEntryPickerShow = false">
            {{ $t('common.cancel') }}
          </NButton>
          <NButton size="small" type="primary" :loading="webBgEntrySaving" @click="confirmWebBackgroundEntry">
            {{ $t('common.confirm') }}
          </NButton>
        </div>
      </div>
    </RoundCardModal>
  </div>
</template>

<style scoped>
.sp-settings-flow {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.sp-section {
  padding: 16px 0;
  border-bottom: 1px solid var(--sp-border);
}

.sp-section:first-child {
  padding-top: 0;
}

.sp-section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}

.sp-section-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--sp-ink);
}

.sp-section-desc {
  font-size: 12px;
  line-height: 1.45;
  color: var(--sp-ink-muted);
}

.sp-setting-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 8px 0;
  flex-wrap: wrap;
}

.sp-row-meta {
  flex: 1;
  min-width: 180px;
}

.sp-row-label {
  font-size: 13px;
  font-weight: 500;
  line-height: 1.45;
  color: var(--sp-ink);
}

.sp-row-hint {
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--sp-ink-muted);
}

.sp-value-chip {
  font-size: 11.5px;
  padding: 2px 10px;
  border-radius: var(--sp-ui-radius-pill);
  background-color: var(--sp-accent-tint);
  color: var(--sp-accent);
  font-weight: 600;
}

.sp-radius-panel {
  margin-top: 12px;
  padding: 12px 16px;
  border-radius: var(--sp-ui-radius);
  border: 1px solid var(--sp-border);
  background-color: var(--sp-subtle);
}

.sp-radius-controls {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  transition: opacity var(--sp-dur-fast) var(--sp-ease);
}

.sp-radius-controls.is-disabled {
  opacity: 0.5;
}

.sp-opacity-controls :deep(.sp-slider-label) {
  min-width: 116px;
}

.sp-opacity-swatches {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.sp-opacity-swatch-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 8px 4px 4px;
  border-radius: var(--sp-ui-radius-xs);
  border: 1px solid var(--sp-border);
  background-color: var(--sp-surface);
}

.sp-opacity-swatch {
  position: relative;
  width: 18px;
  height: 18px;
  border-radius: max(0px, calc(var(--sp-ui-radius-xs) - 5px));
  border: 1px solid var(--sp-border-strong);
  overflow: hidden;
  flex-shrink: 0;
}

.sp-opacity-swatch-fill {
  position: absolute;
  inset: 0;
}

.sp-opacity-swatch-tag {
  font-size: 11px;
  color: var(--sp-ink-secondary);
}

.sp-wallpaper-block {
  margin-top: 8px;
}

.sp-wallpaper-preview {
  height: 148px;
  width: 100%;
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.sp-wallpaper-overlay-text {
  padding: 6px 14px;
  border-radius: var(--sp-ui-radius-pill);
  background-color: rgba(11, 12, 14, 0.62);
  color: #FFFFFF;
  font-size: 12.5px;
}

.sp-two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.sp-compact-switch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 12px;
  border-radius: var(--sp-ui-radius-sm);
  border: 1px solid var(--sp-border);
  background-color: var(--sp-subtle);
  font-size: 12.5px;
  line-height: 1.4;
  color: var(--sp-ink);
  transition: border-color var(--sp-dur-fast) var(--sp-ease);
}

.sp-compact-switch:hover {
  border-color: var(--sp-hover-border);
}

.sp-field-label {
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1.4;
  color: var(--sp-ink-secondary);
  margin-bottom: 6px;
}

.sp-field-label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 6px;
}

.sp-inline-reset-link {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px 2px;
  border: none;
  background: transparent;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--sp-ink-secondary);
  cursor: pointer;
  white-space: nowrap;
  transition: color var(--sp-dur-fast) var(--sp-ease), opacity var(--sp-dur-fast) var(--sp-ease);
}

.sp-inline-reset-link:hover:not(:disabled) {
  color: var(--sp-accent);
}

.sp-inline-reset-link:disabled {
  opacity: 0.42;
  cursor: not-allowed;
}

.sp-inline-reset-arrow {
  width: 13px;
  height: 13px;
  flex-shrink: 0;
}

.sp-sliders-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.sp-hero-style-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.sp-hero-style-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.sp-hero-style-list {
  display: flex;
  flex-direction: column;
}

.sp-hero-style-item {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 0;
  border-top: 1px solid var(--sp-border);
  transition: opacity var(--sp-dur-fast) var(--sp-ease);
}

.sp-hero-style-item:last-child {
  padding-bottom: 2px;
}

.sp-hero-style-item.is-disabled {
  opacity: 0.52;
}

.sp-hero-item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px 14px;
  flex-wrap: wrap;
}

.sp-hero-item-name {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--sp-ink);
  white-space: nowrap;
}

.sp-hero-item-name-group {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}

.sp-hero-item-name-group .sp-hero-item-name {
  min-width: 76px;
  flex-shrink: 0;
}

.sp-hero-sep-input {
  width: 44px;
  height: 28px;
  padding: 0 6px;
  border-radius: var(--sp-ui-radius-xs);
  border: 1px solid var(--sp-border);
  background-color: var(--sp-surface);
  color: var(--sp-ink);
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  line-height: 26px;
  text-align: center;
  outline: none;
  box-sizing: border-box;
  transition: border-color var(--sp-dur-fast) var(--sp-ease),
              background-color var(--sp-dur-fast) var(--sp-ease);
}

.sp-hero-sep-input::placeholder {
  color: var(--sp-ink-muted);
  font-weight: 500;
}

.sp-hero-sep-input:hover {
  border-color: var(--sp-hover-border);
}

.sp-hero-sep-input:focus {
  border-color: var(--sp-accent);
}

.sp-hero-item-controls {
  display: inline-flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
}

.sp-hero-color-group,
.sp-hero-bold-group {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.sp-hero-bold-group {
  cursor: pointer;
  user-select: none;
}

.sp-hero-mini-label {
  font-size: 12px;
  color: var(--sp-ink-secondary);
  white-space: nowrap;
}

.sp-hero-color-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: 118px;
  height: 28px;
  flex-shrink: 0;
}

.sp-hero-color-wrap :deep(.n-color-picker) {
  width: 100%;
  height: 28px;
  border-radius: var(--sp-ui-radius-xs) !important;
  border: 1px solid var(--sp-border);
  background-color: var(--sp-surface);
  transition: border-color var(--sp-dur-fast) var(--sp-ease);
}

.sp-hero-color-wrap :deep(.n-color-picker:hover) {
  border-color: var(--sp-hover-border);
}

.sp-hero-color-wrap :deep(.n-color-picker__fill) {
  border-radius: max(0px, calc(var(--sp-ui-radius-xs) - 3px)) !important;
}

.sp-hero-color-wrap :deep(.n-color-picker__value) {
  font-size: 11.5px;
  line-height: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  padding: 0 6px;
}

.sp-hero-color-wrap.is-auto :deep(.n-color-picker-checkboard) {
  opacity: 0;
}

.sp-hero-color-auto-hint {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0 8px;
  font-size: 11.5px;
  line-height: 1;
  white-space: nowrap;
  color: var(--sp-ink-secondary);
  pointer-events: none;
  user-select: none;
}

.sp-hero-color-clear {
  width: 24px;
  height: 24px;
  padding: 0;
  border: 1px solid var(--sp-border);
  border-radius: var(--sp-ui-radius-xs);
  background-color: var(--sp-surface);
  color: var(--sp-ink-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  transition: border-color var(--sp-dur-fast) var(--sp-ease),
              color var(--sp-dur-fast) var(--sp-ease),
              background-color var(--sp-dur-fast) var(--sp-ease);
}

.sp-hero-color-clear:hover {
  border-color: var(--sp-hover-border);
  color: var(--sp-ink);
}

.sp-settings-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-top: 16px;
}

.sp-wall-picker-body {
  display: flex;
  flex-direction: column;
  min-height: 180px;
}

.sp-wall-picker-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  flex-shrink: 0;
}

.sp-wall-picker-scroll {
  max-height: min(calc(100vh - 180px), 680px);
  max-height: min(calc(100dvh - 180px), 680px);
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-gutter: stable;
  margin-right: -6px;
  padding: 2px 6px 2px 0;
  overscroll-behavior: contain;
}

.sp-wall-card {
  width: 100%;
  padding: 0;
  text-align: left;
  border: 1px solid var(--sp-border);
  border-radius: var(--sp-ui-radius-sm);
  overflow: hidden;
  cursor: pointer;
  background-color: var(--sp-surface);
  transition: border-color var(--sp-dur-fast) var(--sp-ease),
              transform var(--sp-dur-fast) var(--sp-ease);
}

.sp-wall-card:hover {
  border-color: var(--sp-accent);
  transform: translateY(-1px);
}

.sp-wall-thumb {
  height: 126px;
  width: 100%;
  background-size: cover;
  background-position: center;
}

.sp-wall-name {
  padding: 6px 8px;
  font-size: 12px;
  color: var(--sp-ink-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 动态网页背景列表 */
.sp-webbg-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sp-webbg-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  border: 1px solid var(--sp-border, rgba(148, 163, 184, 0.28));
  border-radius: var(--sp-ui-radius, 10px);
  background-color: var(--sp-surface, rgba(148, 163, 184, 0.08));
}

.sp-webbg-meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.sp-webbg-name {
  font-size: 13px;
  color: var(--sp-ink, inherit);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sp-webbg-date {
  font-size: 11px;
  color: var(--sp-ink-secondary);
}

.sp-webbg-entry-hint {
  font-size: 11px;
  color: var(--sp-ink-muted);
  max-width: 220px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sp-webbg-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

@media (max-width: 820px) {
  .sp-sliders-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .sp-two-col {
    grid-template-columns: 1fr;
  }
}
.sp-video-upload-box {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 72px;
  padding: 14px;
  border: 1px dashed var(--sp-border, rgba(148, 163, 184, 0.35));
  border-radius: 10px;
  color: var(--sp-ink-secondary);
  font-size: 13px;
}
.sp-video-pick-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 10px;
}
.sp-video-pick-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--sp-border, rgba(148, 163, 184, 0.3));
  border-radius: 10px;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
}
.sp-video-pick-card:hover {
  border-color: var(--sp-accent, #64b5f6);
}
.sp-video-pick-icon {
  flex: none;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: rgba(100, 181, 246, 0.16);
  color: #64b5f6;
  font-size: 12px;
}
.sp-video-pick-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
}
</style>
