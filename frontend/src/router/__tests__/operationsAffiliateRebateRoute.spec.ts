import { describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({ startNavigation: vi.fn(), endNavigation: vi.fn(), isLoading: { value: false } }),
  useNavigationLoading: () => ({ startNavigation: vi.fn(), endNavigation: vi.fn(), isLoading: { value: false } }),
}))

vi.mock('@/composables/useRoutePrefetch', () => ({
  useRoutePrefetch: () => ({ triggerPrefetch: vi.fn(), cancelPendingPrefetch: vi.fn(), resetPrefetchState: vi.fn() }),
}))

describe('Operations affiliate rebate route and menu', () => {
  it('registers the admin-only operations route', async () => {
    const { default: router } = await import('@/router')
    const resolved = router.resolve('/operations/affiliate-rebate')
    expect(resolved.name).toBe('OperationsAffiliateRebate')
    expect(resolved.meta.requiresAuth).toBe(true)
    expect(resolved.meta.requiresAdmin).toBe(true)
    expect(resolved.meta.titleKey).toBe('operationsConsole.affiliateRebate')
  })

  it('adds the navigation entry to the operations layout', () => {
    const source = readFileSync(resolve(process.cwd(), 'src/views/operations/OperationsLayout.vue'), 'utf8')
    expect(source).toContain("path: '/operations/affiliate-rebate'")
    expect(source).toContain("key: 'affiliateRebate'")
  })
})
