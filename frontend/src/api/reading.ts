import http from './http'

export type Action = 'word' | 'senses' | 'sentences' | 'syntax' | 'similar' | 'compare' | 'expressions' | 'practice' | 'weak' | 'agent'
export interface ReadingRequest {
  action: Action
  scope: 'all' | 'selected'
  document_ids?: number[]
  document_id?: number
  sentence_id?: number
  occurrence_id?: number
  word?: string
  exact?: boolean
  complex?: boolean
  offset?: number
  question?: string
}
export interface Source {
  id: number
  document_id: number
  filename: string
  number: number
  text: string
  words: number
  tags?: string[]
  parts?: { label: string; text: string }[]
  title?: string
  note?: string
  occurrence_id?: number
  form?: string
  lemma?: string
  before?: string
  after?: string
  sense?: string
  clue?: string
}
export interface ReadingQuestion {
  source: Source
  kind: 'cloze' | 'sense'
  question: string
  options?: string[]
}
export interface ReadingResult {
  action: Action
  word?: string
  total: number
  analyzed: number
  offset: number
  more: boolean
  frequencies?: {document_id: number; filename: string; count: number; words: number}[]
  senses?: {sense: string; count: number}[]
  sources: Source[]
  steps: string[]
  message?: string
  quiz?: ReadingQuestion[]
}

export function queryReading(input: ReadingRequest, signal: AbortSignal) {
  return http.post<unknown, ReadingResult>('/reading/query', {
    ...input, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  }, { signal, timeout: 95000, silent: true })
}

export function submitReading(q: ReadingQuestion, value: string, requestId: string) {
  return http.post<unknown, { correct: boolean }>('/reading/submit', {
    occurrence_id: q.source.occurrence_id, kind: q.kind, value, request_id: requestId,
  })
}
