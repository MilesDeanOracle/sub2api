import { describe, expect, it } from 'vitest'
import { createApp, h } from 'vue'

import { installElementPlus } from '../element-plus'

describe('Element Plus lazy installer', () => {
  it('registers the components used by the lazy pages', () => {
    const app = createApp({ render: () => h('div') })

    installElementPlus(app)

    expect(app.component('ElButton')).toBeTruthy()
    expect(app.component('ElDrawer')).toBeTruthy()
    expect(app.component('ElTable')).toBeTruthy()
    expect(app.component('ElConfigProvider')).toBeTruthy()
  })

  it('is idempotent for the same app', () => {
    const app = createApp({ render: () => h('div') })

    installElementPlus(app)
    expect(() => installElementPlus(app)).not.toThrow()
  })
})
