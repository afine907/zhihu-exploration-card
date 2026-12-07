/** HTTP 客户端：统一解包 { code, message, data, traceId }，把业务码翻成可判断的错误。 */
import type {
  ZhihuContent,
  ZhihuContentType,
  ZhihuFollowee,
  ZhihuList,
  ZhihuProfileView,
  CardDetail, CardComment, CommentsView, LibraryResult, Me, TodayView, TrajectoryResult, VoteResult,
} from './types'


export class ApiError extends Error {
  code: number
  status: number
  traceId?: string
  constructor(code: number, message: string, status: number, traceId?: string) {
    super(message)
    this.code = code
    this.status = status
    this.traceId = traceId
  }
}

const BASE = '/api/v1'

interface Envelope<T> {
  code: number
  message: string
  data: T
  traceId?: string
}

export function uuid(): string {
  const c = globalThis.crypto
  if (c && typeof c.randomUUID === 'function') return c.randomUUID()
  // jsdom / 旧浏览器 / 非 HTTPS（非安全上下文无 randomUUID）兜底
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (ch) => {
    const r = (Math.random() * 16) | 0
    const v = ch === 'x' ? r : (r & 0x3) | 0x8
    return v.toString(16)
  })
}

export const newIdempotencyKey = uuid

async function request<T>(
  path: string,
  init: RequestInit & { idemKey?: string } = {},
): Promise<T> {
  const { idemKey, ...rest } = init
  const headers = new Headers(rest.headers)
  headers.set('Content-Type', 'application/json')
  headers.set('X-Client', 'web')
  if (idemKey) headers.set('Idempotency-Key', idemKey)

  const res = await fetch(BASE + path, {
    ...rest,
    headers,
    credentials: 'include',
    // 调用方传入可中止的 signal（如切筛选/切页时 abort 上一次请求）
    signal: rest.signal,
  })

  let body: Envelope<T> | null = null
  try {
    body = (await res.json()) as Envelope<T>
  } catch {
    body = null
  }

  if (!res.ok || !body || body.code !== 0) {
    throw new ApiError(
      body?.code ?? -1,
      body?.message ?? `请求失败（${res.status}）`,
      res.status,
      body?.traceId,
    )
  }
  return body.data
}

export const api = {
  guestLogin: (deviceId: string) =>
    request<Me>('/auth/guest', { method: 'POST', body: JSON.stringify({ deviceId }) }),

  me: () => request<Me>('/me'),

  // 会话探测：始终 200，用 authed 表达是否登录（BUG-4）
  session: () => request<{ authed: boolean; me?: Me }>('/auth/session'),

  logout: () =>
    request<{ loggedOut: boolean }>('/auth/logout', { method: 'POST', idemKey: newIdempotencyKey() }),

  // 知乎 OAuth 走浏览器跳转：授权页 → 后端回调 → 302 回到登录前的站点路径（默认 /today）
  zhihuAuthorize: () =>
    request<{ authorizeUrl: string }>('/auth/zhihu/authorize'),

  meProfile: () => request<ZhihuProfileView>('/me/profile'),

  zhihuFollowees: (offset = 0, limit = 20) =>
    request<ZhihuList<ZhihuFollowee>>(`/zhihu/followees?offset=${offset}&limit=${limit}`),

  zhihuContents: (offset = 0, limit = 20, contentType: ZhihuContentType = 'all') =>
    request<ZhihuList<ZhihuContent>>(
      `/zhihu/contents?offset=${offset}&limit=${limit}&contentType=${contentType}`,
    ),

  zhihuCallback: (code: string, state: string) =>
    request<Me>('/auth/zhihu/callback', {
      method: 'POST',
      body: JSON.stringify({ code, state }),
      idemKey: newIdempotencyKey(),
    }),

  today: (signal?: AbortSignal) => request<TodayView>('/today', { signal }),

  draw: (idemKey: string) =>
    request<TodayView>('/today/draw', { method: 'POST', body: JSON.stringify({ client: 'h5' }), idemKey }),

  card: (cardNo: number, signal?: AbortSignal) => request<CardDetail>(`/cards/${cardNo}`, { signal }),
  openReading: (cardNo: number, signal?: AbortSignal) => request<CardDetail>(`/cards/${cardNo}/read`, { method: 'POST', body: '{}', idemKey: newIdempotencyKey(), signal }),

  comments: (cardNo: number, cursor?: number | null, signal?: AbortSignal) =>
    request<CommentsView>(`/cards/${cardNo}/comments${cursor ? `?cursor=${cursor}` : ''}`, { signal }),
  postComment: (cardNo: number, body: string, idemKey: string) => request<CardComment>(`/cards/${cardNo}/comments`, {
    method: 'POST', body: JSON.stringify({ body }), idemKey,
  }),

  library: (params: { grades?: string[]; cursor?: number | null; limit?: number } = {}, signal?: AbortSignal) => {
    const q = new URLSearchParams()
    for (const g of params.grades ?? []) q.append('grade', g)
    if (params.cursor) q.set('cursor', String(params.cursor))
    q.set('limit', String(params.limit ?? 20))
    return request<LibraryResult>(`/cards?${q.toString()}`, { signal })
  },

  vote: (cardNo: number, blockId: number, optionKey: string) =>
    request<VoteResult>(`/cards/${cardNo}/poll`, {
      method: 'POST',
      body: JSON.stringify({ blockId, optionKey }),
      idemKey: newIdempotencyKey(),
    }),

  collect: (cardNo: number) =>
    request<{ isCollected: boolean }>(`/cards/${cardNo}/collect`, {
      method: 'POST',
      body: '{}',
      idemKey: newIdempotencyKey(),
    }),

  progress: (cardNo: number, maxPct: number, dwellMs: number) =>
    request<{ saved: boolean }>(`/cards/${cardNo}/progress`, {
      method: 'PUT',
      body: JSON.stringify({ maxPct, dwellMs }),
      idemKey: newIdempotencyKey(),
    }),

  trajectory: (cursor?: number | null, limit = 20, signal?: AbortSignal) => {
    const q = new URLSearchParams()
    q.set('limit', String(limit))
    if (cursor !== undefined && cursor !== null) q.set('cursor', String(cursor))
    return request<TrajectoryResult>(`/trajectory?${q.toString()}`, { signal })
  },
}
