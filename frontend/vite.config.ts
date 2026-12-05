import { defineConfig, loadEnv, Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import checker from 'vite-plugin-checker'
import { resolve } from 'path'

function escapeHtml(value: string): string {
  return value.replace(/[&<>"']/g, (character) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  })[character] || character)
}

function isSafeImageUrl(value: string): boolean {
  const trimmed = value.trim()
  if ((trimmed.startsWith('/') && !trimmed.startsWith('//')) || /^data:image\//i.test(trimmed)) {
    return true
  }
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

function injectBranding(html: string, config: { site_name?: string; site_logo?: string }): string {
  let brandedHtml = html
  const siteName = config.site_name?.trim()
  if (siteName) {
    brandedHtml = brandedHtml.replace(
      /<title>[^<]*<\/title>/i,
      `<title>${escapeHtml(siteName)} - AI API Gateway</title>`,
    )
  }

  const siteLogo = config.site_logo?.trim()
  if (siteLogo && isSafeImageUrl(siteLogo)) {
    brandedHtml = brandedHtml.replace(
      /<link\s+rel=["']icon["'][^>]*>/i,
      `<link rel="icon" href="${escapeHtml(siteLogo)}" />`,
    )
  }
  return brandedHtml
}

/**
 * Vite 插件：开发模式下注入公开配置到 index.html
 * 与生产模式的后端注入行为保持一致，消除闪烁
 */
function injectPublicSettings(backendUrl: string): Plugin {
  return {
    name: 'inject-public-settings',
    apply: 'serve',
    transformIndexHtml: {
      order: 'pre',
      async handler(html) {
        try {
          const response = await fetch(`${backendUrl}/api/v1/settings/public`, {
            signal: AbortSignal.timeout(2000)
          })
          if (response.ok) {
            const data = await response.json()
            if (data.code === 0 && data.data) {
              const script = `<script>window.__APP_CONFIG__=${JSON.stringify(data.data)};</script>`
              return injectBranding(html, data.data).replace('</head>', `${script}\n</head>`)
            }
          }
        } catch (e) {
          console.warn('[vite] 无法获取公开配置，将回退到 API 调用:', (e as Error).message)
        }
        return html
      }
    }
  }
}

export default defineConfig(({ mode }) => {
  // 加载环境变量
  const env = loadEnv(mode, process.cwd(), '')
  const backendUrl = env.VITE_DEV_PROXY_TARGET || 'http://localhost:8080'
  const devPort = Number(env.VITE_DEV_PORT || 3000)

  return {
    plugins: [
      vue(),
      checker({
        vueTsc: true
      }),
      injectPublicSettings(backendUrl)
    ],
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
      // 使用 vue-i18n 运行时版本，避免 CSP unsafe-eval 问题；
      // v10 起 JIT 编译恒开启，消息编译为 AST 对象而非 JS 代码，无需 unsafe-eval
      'vue-i18n': 'vue-i18n/dist/vue-i18n.runtime.esm-bundler.js'
    }
  },
  build: {
    outDir: '../backend/internal/web/dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        /**
         * 手动分包配置
         * 分离第三方库并按功能合并应用代码，避免循环依赖
         */
        manualChunks(id: string) {
          if (id.includes('node_modules')) {
            // Stripe 仅在支付流程中按需加载，避免进入首页公共依赖。
            // （stripe-js 无其他依赖，独立成块不会产生跨 chunk 循环）
            if (id.includes('/@stripe/stripe-js/')) {
              return 'vendor-stripe'
            }

            // echarts/zrender（图表）与 xlsx（Excel 导出）只被懒加载路由引用，
            // 必须交给 Rollup 自然分块：若并入 vendor 会被强制塞进每个页面
            // 的首屏依赖（合计约 1.4MB）。它们不反向依赖应用代码，
            // 独立成块不会造成跨 chunk 循环引用。
            if (/[\\/]node_modules[\\/](echarts|zrender|xlsx)[\\/]/.test(id)) {
              return undefined
            }

            // element-plus 只被资源池、渠道监控两个懒加载页面使用，
            // 由页面 setup 中的 ensureElementPlus() 延迟注册。这里同样交给
            // Rollup 自然分块，避免进入首屏 vendor。
            if (/[\\/]node_modules[\\/](element-plus|@element-plus)[\\/]/.test(id)) {
              return undefined
            }

            // 只被懒加载页面引用的库：不并入首屏 vendor，交给 Rollup 跟随
            // 引用它们的路由 chunk 自然分块。首屏静态依赖图只包含
            // vue / vue-router / pinia / vue-i18n / axios / marked / dompurify，
            // 这里的库都不会在首页执行。新增同类库时在此补充。
            if (/[\\/]node_modules[\\/](chart\.js|vue-chartjs|@kurkle|qrcode|dijkstrajs|file-saver|@airwallex|vue-draggable-plus|sortablejs|@tanstack|driver\.js|@vueuse|class-variance-authority|clsx|tailwind-merge|dayjs|lodash-es|async-validator|@ctrl|normalize-wheel-es|memoize-one|escape-html|@floating-ui|@popperjs)[\\/]/.test(id)) {
              return undefined
            }

            // 其余第三方库全部并入单一 vendor 块。
            // 按包名细分会造成跨 chunk 循环引用（如 vue 生态 ↔ 工具库），
            // 运行时报 "Cannot access 'xx' before initialization" 白屏；
            // 单一 vendor 块内 Rollup 会自动处理模块初始化顺序。
            return 'vendor'
          }
          return undefined
        }
      }
    }
  },
    server: {
      host: '0.0.0.0',
      port: devPort,
      proxy: {
        '/api': {
          target: backendUrl,
          changeOrigin: true
        },
        '/v1': {
          target: backendUrl,
          changeOrigin: true
        },
        '/setup': {
          target: backendUrl,
          changeOrigin: true
        }
      }
    }
  }
})
