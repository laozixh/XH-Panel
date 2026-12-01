import { ss } from '@/utils/storage'
import { PanelPanelConfigStyleEnum, PanelStateNetworkModeEnum } from '@/enums'
import defaultBackground from '@/assets/defaultBackground.webp'
const LOCAL_NAME = 'panelStorage'
export const DEFAULT_LOGO_TEXT = 'XH-Panel'

// Default footer is empty (no branding) unless user sets it.
const defaultFooterHtml = ''

export function defaultStatePanelConfig(): Panel.panelConfig {
  return {
    backgroundImageSrc: defaultBackground,
    // 背景类型：0 静态图片（默认），1 动态视频，2 动态网页（iframe）
    backgroundType: 0,
    backgroundVideoSrc: '',
    backgroundWebSrc: '',
    backgroundBlur: 0,
    backgroundMaskNumber: 0,
    // 动态网页背景专用：允许与背景网页互动（指针事件下沉到 iframe）
    backgroundWebInteract: false,
    // 动态网页背景专用：忽略全局的模糊 / 遮罩，还原网页原本的样子
    backgroundWebIgnoreBlur: false,
    backgroundWebIgnoreMask: false,
    iconStyle: PanelPanelConfigStyleEnum.icon,
    iconTextColor: '#ffffff',
    iconTextInfoHideDescription: false,
    iconTextIconHideTitle: false,
    logoText: DEFAULT_LOGO_TEXT,
    logoImageSrc: '',
    topHeaderShow: false,
    clockShowSecond: false,
    searchBoxShow: false,
    searchBoxSearchIcon: false,
    marginBottom: 10,
    marginTop: 10,
    maxWidth: 1200,
    maxWidthUnit: 'px',
    marginX: 5,
    paddingTop: 0,
    paddingBottom: 0,
    footerHtml: defaultFooterHtml,
    netModeChangeButtonShow: true,
    // 摸鱼模式：打开后隐藏图标、搜索框、分组标签、时钟等全部内容，把页面交给背景网页
    slackMode: false,
    floatingToolsPosition: 'right-top',
    leftCatalogShow: true,
    rightScrollBarShow: true,

    // Spacing (px)
    searchToBelowGapPx: 30, // 搜索框到下面（网站/网页切换条）的距离
    tabsToFirstGroupGapPx: 40, // 网站/网页切换条到第一个分组的距离
    groupToGroupGapPx: 40, // 分组与分组之间距离
    webpageListGapPx: 10, // 网页列表条目间距

  }
}

export function normalizePanelConfig(config?: Panel.panelConfig): Panel.panelConfig {
  const panelConfig = { ...defaultStatePanelConfig(), ...config }
  if (!panelConfig.logoText)
    panelConfig.logoText = DEFAULT_LOGO_TEXT
  return panelConfig
}

export function defaultState(): Panel.State {
  return {
    rightSiderCollapsed: false,
    leftSiderCollapsed: false,
    networkMode: PanelStateNetworkModeEnum.auto,
    panelConfig: { ...defaultStatePanelConfig() },
  }
}

export function getLocalState(): Panel.State {
  const localState = ss.get(LOCAL_NAME)
  return { ...defaultState(), ...localState }
}

export function setLocalState(state: Panel.State) {
  ss.set(LOCAL_NAME, state)
}

export function removeLocalState() {
  ss.remove(LOCAL_NAME)
}
