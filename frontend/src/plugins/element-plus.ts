// Element Plus 延迟加载入口。
//
// 只有真正使用 Element Plus 的懒加载页面才在 setup 中调用
// ensureElementPlus()，让组件 JS/CSS 跟随该路由 chunk 下载，而不是进入
// 首屏 vendor。新增 Element Plus 组件时，需要同时在这里注册并补充样式导入。
import { getCurrentInstance, type App } from 'vue'
import {
  ElAlert,
  ElButton,
  ElCheckbox,
  ElCheckboxGroup,
  ElConfigProvider,
  ElDatePicker,
  ElDialog,
  ElDrawer,
  ElDropdown,
  ElDropdownItem,
  ElDropdownMenu,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElIcon,
  ElInput,
  ElOption,
  ElPagination,
  ElRadio,
  ElRadioGroup,
  ElSelect,
  ElSwitch,
  ElTable,
  ElTableColumn,
  ElTag,
  ElTooltip,
  ElLoading,
} from 'element-plus'

// 按需样式：与上方注册的组件一一对应（kebab-case）。
// ElMessage/ElMessageBox 为程序化调用，没有模板组件可解析，样式必须显式导入。
import 'element-plus/es/components/alert/style/css'
import 'element-plus/es/components/button/style/css'
import 'element-plus/es/components/checkbox/style/css'
import 'element-plus/es/components/checkbox-group/style/css'
import 'element-plus/es/components/config-provider/style/css'
import 'element-plus/es/components/date-picker/style/css'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/drawer/style/css'
import 'element-plus/es/components/dropdown/style/css'
import 'element-plus/es/components/dropdown-item/style/css'
import 'element-plus/es/components/dropdown-menu/style/css'
import 'element-plus/es/components/empty/style/css'
import 'element-plus/es/components/form/style/css'
import 'element-plus/es/components/form-item/style/css'
import 'element-plus/es/components/icon/style/css'
import 'element-plus/es/components/input/style/css'
import 'element-plus/es/components/option/style/css'
import 'element-plus/es/components/pagination/style/css'
import 'element-plus/es/components/radio/style/css'
import 'element-plus/es/components/radio-group/style/css'
import 'element-plus/es/components/select/style/css'
import 'element-plus/es/components/switch/style/css'
import 'element-plus/es/components/table/style/css'
import 'element-plus/es/components/table-column/style/css'
import 'element-plus/es/components/tag/style/css'
import 'element-plus/es/components/tooltip/style/css'
import 'element-plus/es/components/loading/style/css'
import 'element-plus/es/components/message/style/css'
import 'element-plus/es/components/message-box/style/css'
// 暗色模式变量挂在 html.dark 上，与项目 initThemeClass 的写法一致
import 'element-plus/theme-chalk/dark/css-vars.css'

const components = [
  ElAlert,
  ElButton,
  ElCheckbox,
  ElCheckboxGroup,
  ElConfigProvider,
  ElDatePicker,
  ElDialog,
  ElDrawer,
  ElDropdown,
  ElDropdownItem,
  ElDropdownMenu,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElIcon,
  ElInput,
  ElOption,
  ElPagination,
  ElRadio,
  ElRadioGroup,
  ElSelect,
  ElSwitch,
  ElTable,
  ElTableColumn,
  ElTag,
  ElTooltip,
]

const installedApps = new WeakSet<App>()

export function installElementPlus(app: App) {
  if (installedApps.has(app)) return
  installedApps.add(app)

  for (const component of components) {
    app.use(component)
  }
  app.use(ElLoading) // 注册 v-loading 指令
}

/**
 * 在 Element Plus 页面的 setup 中调用。
 * 同步完成全局注册，保证当前页面及其子组件首次渲染时组件已可用。
 */
export function ensureElementPlus() {
  const app = getCurrentInstance()?.appContext.app
  if (app) installElementPlus(app)
}
