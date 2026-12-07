import { api } from '../api/client'
import type { CardDetail, DrawnCard } from '../api/types'

const PREVIEW_TTL_MS = 30_000
let prepared: { cardNo: number; at: number; detail?: CardDetail } | undefined
let sequence = 0
let started: { key: number; cardNo: number; at: number; preview?: CardDetail; request: Promise<CardDetail> } | undefined

export interface ReadingNavigation {
  card?: DrawnCard
  readKey?: number
}

export function loadReadingPage() {
  return import('../pages/ReadingPage').then(module => ({ default: module.ReadingPage }))
}

// A GET may prepare an unlocked card, but only the explicit tap records it as read.
export function prepareReading(cardNo: number) {
  void loadReadingPage().catch(() => {})
  const entry = { cardNo, at: Date.now(), detail: undefined as CardDetail | undefined }
  if (prepared?.cardNo === cardNo && entry.at - prepared.at < PREVIEW_TTL_MS) return
  prepared = entry
  void api.card(cardNo).then(detail => { entry.detail = detail }).catch(() => {
    if (prepared === entry) prepared = undefined
  })
}

// Start the read request at the tap, in parallel with routing and any cold JS chunk.
export function startReading(cardNo: number) {
  const at = Date.now()
  const preview = prepared?.cardNo === cardNo && at - prepared.at < PREVIEW_TTL_MS ? prepared.detail : undefined
  const request = api.openReading(cardNo)
  void request.catch(() => {}) // The reader handles errors when it attaches to this promise.
  started = { cardNo, at, key: ++sequence, preview, request }
  return started.key
}

export function startedReading(key: number | undefined, cardNo: number) {
  return started?.key === key && started?.cardNo === cardNo && Date.now() - started.at < PREVIEW_TTL_MS
    ? started
    : undefined
}
