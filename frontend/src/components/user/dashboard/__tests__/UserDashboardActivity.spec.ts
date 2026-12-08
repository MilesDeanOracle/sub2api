import {afterEach,beforeEach,describe,expect,it,vi} from 'vitest'
import {enableAutoUnmount,flushPromises,mount} from '@vue/test-utils'
import {createI18n} from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import Checkin from '../UserDashboardActivity.vue'
import {authAPI} from '@/api/auth'
import type { UserAvailableGroupEntry } from '@/api/channels'
const mocks=vi.hoisted(()=>({status:vi.fn(),checkin:vi.fn(),wallet:vi.fn(),withdraw:vi.fn(),getAvailable:vi.fn()}))
vi.mock('@/api/activity',()=>({getActivityStatus:mocks.status,checkin:mocks.checkin,getActivityWallet:mocks.wallet,withdrawActivityWallet:mocks.withdraw}))
vi.mock('vue-router',()=>({useRouter:()=>({push:vi.fn()})}))
vi.mock('@/stores/auth',()=>({useAuthStore:()=>({refreshUser:vi.fn()})}))
vi.mock('@/api/auth',()=>({authAPI:{getPublicSettings:vi.fn()}}))
vi.mock('@/api/channels',()=>({userChannelsAPI:{getAvailable:mocks.getAvailable}}))
enableAutoUnmount(afterEach)
beforeEach(()=>vi.resetAllMocks())
afterEach(()=>vi.useRealTimers())
const status=()=>({server_day:'2026-11-30',checkin_visible:true,checkin_enabled:true,checkin_eligible:true,checked_today:false,eligible:true,checkin_min_spend:0,next_reward_cents:5,daily_reward:0.25,milestone_reward:1,streak:1,next_milestone:7,month_cap:15,month_reward:1,checked_days:[],wallet_balance:0})
const options=(props={headless:true})=>({props,global:{plugins:[createI18n({legacy:false,locale:'zh',messages:{zh}})],stubs:{BaseDialog:{props:['show'],template:'<div v-if="show"><slot /></div>'}}}})
describe('checkin availability and calendar',()=>{
 it('reports check-in availability to the sidebar entry without rendering the dashboard section',async()=>{
  mocks.status.mockResolvedValue(status());const wrapper=mount(Checkin,options());await flushPromises()
  expect(wrapper.find('section').exists()).toBe(false)
  expect(wrapper.emitted('visibleChange')?.at(-1)).toEqual([true])
  window.dispatchEvent(new CustomEvent('activity-checkin-requested'));await flushPromises()
  expect(wrapper.find('.checkin-action').exists()).toBe(true)
 })
 it('opens existing check-in details from the shared reward action panel',async()=>{
  mocks.status.mockResolvedValue(status());const wrapper=mount(Checkin,options());await flushPromises()
  window.dispatchEvent(new CustomEvent('activity-checkin-requested'));await flushPromises()
  expect(wrapper.find('.checkin-action').exists()).toBe(true)
  expect(mocks.checkin).not.toHaveBeenCalled()
 })
 it('shows the full wallet transfer amount and explains the actual restriction',async()=>{
  mocks.status.mockResolvedValue({...status(),wallet_balance_cents:269,wallet_balance:2.69,withdraw_blocked:true,withdraw_block_reason:'recovery_debt'})
  const wrapper=mount(Checkin,options());await flushPromises()
  window.dispatchEvent(new CustomEvent('activity-checkin-requested'));await flushPromises()
  expect(wrapper.get('[data-testid=checkin-withdraw]').text()).toContain('$2.69')
  expect(wrapper.get('[data-testid=checkin-withdraw]').attributes('disabled')).toBeDefined()
  expect(wrapper.text()).toContain('有待扣回奖励')
  expect(wrapper.text()).toContain('不支持提取现金')
 })
 it('displays the actual constrained payout and the refund review reason',async()=>{
  mocks.status.mockResolvedValue(status());const wrapper=mount(Checkin,options());await flushPromises()
  window.dispatchEvent(new CustomEvent('activity-checkin-requested'));await flushPromises()
  expect(wrapper.text()).toContain('本次预计到账 $0.05')
  mocks.status.mockResolvedValue({...status(),checkin_eligible:false,checkin_block_reason:'refund_review'})
  window.dispatchEvent(new Event('focus'));await flushPromises()
  expect(wrapper.get('.checkin-action').text()).toContain('复核')
  expect(wrapper.get('.checkin-action').attributes('disabled')).toBeDefined()
 })
 it('refreshes a checked calendar into the next Beijing day and month',async()=>{
  vi.useFakeTimers({toFake:['Date','setInterval','clearInterval']});vi.setSystemTime(new Date('2026-11-30T15:59:50Z'))
  mocks.status.mockImplementation(async()=>Date.now()<Date.parse('2026-11-30T16:00:00Z')?{...status(),checked_today:true,checked_days:['2026-11-30']}:{...status(),server_day:'2026-12-01',checked_days:[],month_reward:0})
  const wrapper=mount(Checkin,options());await flushPromises()
  window.dispatchEvent(new CustomEvent('activity-checkin-requested'));await flushPromises()
  expect(wrapper.get('.is-today .checkin-day-number').text()).toBe('30')
  expect(wrapper.get('.checkin-action').attributes('disabled')).toBeDefined()
  await vi.advanceTimersByTimeAsync(30000);await flushPromises()
  expect(wrapper.get('.is-today .checkin-day-number').text()).toBe('1')
  expect(wrapper.get('.checkin-action').attributes('disabled')).toBeUndefined()
 })
})

// 首页示例命令：从「可用渠道」接口（一个分组一条）取用户此刻真正能用的文本模型。
describe('sample command models',()=>{
 const entry=(id:number,names:Array<[string,string]>):UserAvailableGroupEntry=>({group:{id,name:`g-${id}`,platform:'composite',subscription_type:'standard',rate_multiplier:1,peak_rate_enabled:false,peak_start:'',peak_end:'',peak_rate_multiplier:1,is_exclusive:false},channel:null,supported_models:names.map(([name,platform])=>({name,platform,pricing:null}))})
 async function mountWithChannels(entries:UserAvailableGroupEntry[]){
  mocks.status.mockResolvedValue({...status(),eligible:false})
  vi.mocked(authAPI.getPublicSettings).mockResolvedValue({api_base_url:'https://api.example.com'} as never)
  mocks.getAvailable.mockResolvedValue(entries)
  const wrapper=mount(Checkin,options({headless:false}));await flushPromises()
  return wrapper
 }
 it('offers the OpenAI text models once across groups and builds a chat completions command',async()=>{
  const wrapper=await mountWithChannels([
   entry(1,[['gpt-image-1','openai'],['gpt-a','openai']]),
   entry(2,[['gpt-a','openai'],['claude-a','anthropic']])
  ])
  expect(wrapper.findAll('option').map(option=>option.text())).toEqual(['gpt-a'])
  expect(wrapper.get('code').text()).toContain('https://api.example.com/v1/chat/completions')
  expect(wrapper.get('code').text()).toContain('"model":"gpt-a"')
 })
 it('falls back to the Anthropic messages endpoint when only Claude models are available',async()=>{
  const wrapper=await mountWithChannels([entry(2,[['claude-a','anthropic']])])
  expect(wrapper.findAll('option').map(option=>option.text())).toEqual(['claude-a'])
  expect(wrapper.get('code').text()).toContain('https://api.example.com/v1/messages')
  expect(wrapper.get('code').text()).toContain('"model":"claude-a"')
 })
 it('keeps the placeholder when no group offers a text model',async()=>{
  const wrapper=await mountWithChannels([entry(1,[['gpt-image-1','openai']])])
  expect(wrapper.find('option').exists()).toBe(false)
 })
})
