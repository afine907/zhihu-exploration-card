/** 与后端契约一一对应的类型（技术方案第 4 章）。枚举以字符串字面量收窄。 */

export type Grade =
  | 'verified' | 'consensus' | 'contested'
  | 'speculative' | 'legend' | 'fiction'

export type DrawState = 'not_ready' | 'fresh' | 'partial' | 'exhausted'

export interface GradeMeta {
  label: string
  color: string
}
/** 设计系统硬约束：颜色不得单独表意，必须 icon + 文本 + 色三件套。 */
export const GRADE_META: Record<Grade, GradeMeta> = {
  verified: { label: '实证', color: '#3478DB' },
  consensus: { label: '共识', color: '#2DA76F' },
  contested: { label: '争议', color: '#8657D2' },
  speculative: { label: '推测', color: '#FFD04F' },
  legend: { label: '传说', color: '#F87937' },
  fiction: { label: '虚构', color: '#F15A70' },
}

export interface DrawnCard {

  editorial?: Editorial
  cardNo: number
  cardNoLabel: string
  drawSeq: number
  drawnAt: string
  grade: Grade
  gradeLabel: string
  discipline: string
  subTopic?: string
  title: string
  summary: string
  readingMinutes: number
  verifier: string
  verifiedAt: string
  sourceCount: number
  isCollected: boolean
  isWithdrawn: boolean
  progressMaxPct: number
  completed: boolean
}

export interface JustDrawn {
  cardNo: number
  cardNoLabel: string
  drawSeq: number
  title: string
}

export interface TodayView {
  bizDate: string
  drawState: DrawState
  poolSize: number
  dailyLimit?: number
  availableCount?: number
  /** 仅游客非零：当日免费体验额度。抽满后前端切「登录后继续抽」引导形态。 */
  guestDrawLimit?: number
  drawnCount: number
  remaining: number
  drawnCards: DrawnCard[]
  justDrawn: JustDrawn | null
  cardBack: { cardNoLabel: string; brandMark: string }
  nextResetAt: string
  nextReadyAt?: string
  reason?: string
  idempotentReplay?: boolean
}

export interface Block {
  id: number
  seq: number
  type: 'lead' | 'paragraph' | 'mechanism_card' | 'conclusion' | 'inline_poll' | 'quote' | 'source_ref' | 'editorial' | 'illustration' | 'story_stage'
  grade?: Grade
  gradeLabel?: string
  payload: Record<string, unknown>
  userVote?: 'low' | 'optimal' | 'high'
  distribution?: { total: number; low?: number; optimal?: number; high?: number } | null
}

export interface PollOption {
  key: 'low' | 'optimal' | 'high'
  label: string
}

export interface CardDetail {
  editorial?: Editorial
  cardNo: number
  cardNoLabel: string
  grade: Grade
  gradeLabel: string
  gradeRationale?: string
  discipline: string
  subTopic?: string
  title: string
  summary: string
  verifier: string
  verifiedAt: string
  readingMinutes: number
  readingBoundary: string
  isCollected: boolean
  isWithdrawn: boolean
  blocks: Block[]
  sources: { summary: string; count: number; items: { seq: number; citation: string; url?: string; peerReviewed: boolean }[] }
  readingProgress: { maxPct: number; completed: boolean }
}

export interface Me {
  userId: number
  isGuest: boolean
  nickname: string
  avatarUrl: string
  subtitle: string
  /** 是否已绑定知乎账号（右上角头像据此决定展示真实头像还是首字母） */
  zhihuLinked?: boolean
  zhihuProfile?: ZhihuProfile
  capabilities: {
    canDraw: boolean
    canCollect: boolean
    canSyncTrajectory: boolean
    canManageTags: boolean
  }
}

export interface LibraryItem {
  cardNo: number
  cardNoLabel: string
  bizDate: string
  grade: Grade
  gradeLabel: string
  discipline: string
  title: string
  summary: string
  readingMinutes: number
  isDrawn: boolean
  isCollected: boolean
}

export interface LibraryResult {
  items: LibraryItem[]
  nextCursor: number | null
  hasMore: boolean
  gradeFacets: Partial<Record<Grade, number>>
}

export interface TrajectoryResult {
  stats: {
    cardsRead: number
    disciplines: number
    streakDays: number
    totalDrawn: number
    preferredGrades: { grade: Grade; gradeLabel: string; ratio: number }[]
  }
  timeline: {
    isCollected: boolean
    cover?: string
    cardNo: number
    cardNoLabel: string
    bizDate: string
    title: string
    grade: Grade
    gradeLabel: string
    maxPct: number
  }[]
  nextCursor: number | null
  /** 是否还有下一页；后端按 limit+1 探测，前端只据此显示「加载更多」 */
  hasMore: boolean
  guestNotice?: string
}

export interface TranslatedStage {
  title: string
  text: string
}

export interface Editorial {
  hook?: string
  shortTitle: string
  eyebrow: string
  cover: string
  coverAlt: string
  issue: string
  imageNote: string
  english?: {
    title: string
    shortTitle: string
    hook: string
    summary: string
    stages: TranslatedStage[]
  }
}

export interface CardComment {
  id: number
  author: string
  avatarUrl?: string
  body: string
  createdAt: string
  isMine: boolean
}

export interface CommentsView {
  items: CardComment[]
  total: number
  nextCursor: number | null
}

export interface VoteResult {
  userVote: 'low' | 'optimal' | 'high'
  isCorrect: boolean
  repeated?: boolean
  distribution: { total: number; low?: number; optimal?: number; high?: number } | null
}

// ---------- 知乎 OAuth 与用户数据 ----------

export interface ZhihuProfile {
  uid: string // 可能超过 JS 安全整数范围，后端以字符串下发
  hashId: string
  fullname: string
  avatarUrl: string
  headline: string
  description: string
  updatedAt: string
}

export interface ZhihuPaging {
  isEnd: boolean
  /** 上游分页游标，原样回传，不要自己 +limit */
  nextOffset?: string
  totals: number
}

export interface ZhihuFollowee {
  fullname: string
  urlToken: string
  url: string
  avatarUrl: string
  headline: string
  gender: number
  followerCount: number
}

export type ZhihuContentType = 'all' | 'answer' | 'article' | 'zvideo' | 'pin' | 'question'

export interface ZhihuContent {
  contentType: Exclude<ZhihuContentType, 'all'>
  url: string
  createdAt: number
  likeCount: number
  commentCount: number
  favoriteCount: number
  title: string
  summary: string
}

export interface ZhihuList<T> {
  items: T[]
  paging: ZhihuPaging
  profile: ZhihuProfile
}

export interface ZhihuProfileView {
  linked: boolean
  profile?: ZhihuProfile
  userDataReady: boolean
  tokenExpiresAt?: string
}
