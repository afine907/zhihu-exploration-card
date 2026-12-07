/**
 * 知乎登录跳转的唯一入口。
 *
 * 登录是整页跳转（后端 302 到知乎授权页），前端内存状态必然丢失，
 * 因此把「当前所在页面」放进 returnTo 交给后端用短时效 Cookie 暂存，
 * 回调时 302 回原处——用户登录完看到的还是刚才那张卡。
 *
 * 独立成模块，测试里可以 vi.mock 掉而不必真的跳页。
 */

/** 当前页面在站内的相对路径（含查询与 hash），作为登录后的回位目标。 */
export function currentReturnTo(): string {
  if (typeof window === 'undefined') return ''
  const { pathname, search, hash } = window.location
  return `${pathname}${search}${hash}`
}

/**
 * 拼出授权入口路径。独立成纯函数，测试里不必真的改 window.location。
 * returnTo 只接受站内相对路径；不合法时退化为不带 returnTo（后端落到默认 /today）。
 */
export function authorizePath(raw: string): string {
  const safe = raw.startsWith('/') && !raw.startsWith('//') ? raw : ''
  return safe
    ? `/api/v1/auth/zhihu/authorize?returnTo=${encodeURIComponent(safe)}`
    : '/api/v1/auth/zhihu/authorize'
}

/**
 * 跳转到知乎授权页。
 * returnTo 只接受站内相对路径；传空则由后端回退到默认落地页（/today）。
 */
export function zhihuLogin(returnTo: string = currentReturnTo()): void {
  window.location.assign(authorizePath(returnTo))
}
