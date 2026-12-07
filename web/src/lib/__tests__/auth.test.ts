import { describe, it, expect } from 'vitest'
import { authorizePath } from '../auth'

/**
 * 登录回位：returnTo 只允许站内相对路径，其余一律退化为默认入口（后端落 /today）。
 * 真实跳转由 window.location.assign 完成，这里只钉住 URL 构造。
 */
describe('authorizePath', () => {
  it('站内路径会被编码进 returnTo', () => {
    expect(authorizePath('/today')).toBe('/api/v1/auth/zhihu/authorize?returnTo=%2Ftoday')
    expect(authorizePath('/today/reading/101?x=1')).toBe(
      '/api/v1/auth/zhihu/authorize?returnTo=%2Ftoday%2Freading%2F101%3Fx%3D1',
    )
  })

  it('站外地址 / 协议相对地址 / 空串都不拼 returnTo', () => {
    for (const bad of ['', 'https://evil.com/x', '//evil.com/x', 'javascript:alert(1)']) {
      expect(authorizePath(bad)).toBe('/api/v1/auth/zhihu/authorize')
    }
  })
})
