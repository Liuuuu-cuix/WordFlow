import http from './http'

export interface User {
  id: number
  username: string
  email?: string
}

export interface AuthResult {
  token: string
  expires_at: string
  user: User
}

export interface DocumentItem {
  id: number
  user_id: number
  filename: string
  file_type: string
  file_size: number
  status: string
  error_message: string
  created_at: string
}

export interface DocumentStatus {
  status: string
  error_message: string
  attempts: number
}

export interface CandidateWord {
  context_id: number
  word_id: number
  word: string
  meaning: string
  level: string
  form: string
  sentence: string
  context_meaning: string
  importance: string
  explanation: string
  in_notebook: boolean
}

export interface NotebookEntry {
  id: number
  word_id: number
  word: string
  meaning: string
  level: string
  status: string
  memory_level: number
  interval_days: number
  next_review_at: string
}

export interface ReviewEntry extends NotebookEntry {}

export interface ReviewResult {
  user_word_id: number
  status: string
  memory_level: number
  interval_days: number
  next_review_at: string
  mastered: boolean
}

export interface Overview {
  today_learned: number
  today_reviewed: number
  total_learned: number
  total_reviewed: number
  accuracy: number
  streak_days: number
  due_count: number
}

export interface DailyCount {
  date: string
  learned: number
  reviewed: number
}

export interface RAGAnswer {
  full_text?: boolean
  answer: string
  sources: { chunk_id: number; content: string; score: number }[]
}

export type StudyPreset = 'yesterday' | 'recent' | 'due' | 'notebook'
export interface StudyItem {
  word: string
  meaning: string
  source?: { document_id: number; filename: string; form: string; sentence: string; context_meaning: string }
  tip?: string
}

export interface StudyQuestion extends StudyItem {
  kind: 'cloze' | 'spelling'
  question: string
  answer: string
}

export type StudyResult = {
  local: boolean
  scope: string
  message: string
  steps: { tool: string; count: number; detail: string }[]
} & (
  | { status: 'quiz'; items: StudyQuestion[] }
  | { status: 'words' | 'empty' | 'unsupported'; items: StudyItem[] }
)

export interface ExplainResult {
  context_meaning: string
  part_of_speech: string
  explanation: string
  usage: string
}

export interface ExamplesResult {
  examples: { en: string; zh: string }[]
  usage: string
}

export interface CompareResult {
  group: string[]
  differences: { word: string; meaning: string; usage: string; collocations: string; example: string }[]
}

export interface MnemonicResult {
  word: string
  roots: string
  tips: string
  caveat: string
}

export const api = {
  register: (username: string, password: string) =>
    http.post<unknown, AuthResult>('/auth/register', { username, password }),
  login: (username: string, password: string) =>
    http.post<unknown, AuthResult>('/auth/login', { username, password }),
  me: () => http.get<unknown, User>('/auth/me'),

  documents: (options?: { signal: AbortSignal; silent: boolean }) =>
    http.get<unknown, DocumentItem[]>('/documents', options),
  uploadDocument: (data: FormData) => http.post<unknown, DocumentItem>('/documents', data),
  documentStatus: (id: number) => http.get<unknown, DocumentStatus>(`/documents/${id}/status`),
  retryDocument: (id: number) => http.post<unknown, DocumentStatus>(`/documents/${id}/retry`),
  deleteDocument: (id: number) => http.delete<unknown, { deleted: boolean }>(`/documents/${id}`),
  documentWords: (id: number) => http.get<unknown, CandidateWord[]>(`/documents/${id}/words`),

  searchWords: (query: string, level: string) =>
    http.get<unknown, { id: number; word: string; meaning: string; level: string }[]>(
      '/words',
      { params: { query, level } },
    ),
  learnWord: (id: number, silent = false) =>
    http.post<unknown, { created: boolean }>(`/words/${id}/learn`, undefined, { silent }),
  unlearnWord: (id: number) => http.delete<unknown, { deleted: boolean }>(`/words/${id}/learn`),
  notebook: (status: string) => http.get<unknown, NotebookEntry[]>('/user/words', { params: { status } }),

  reviewsToday: () => http.get<unknown, ReviewEntry[]>('/reviews/today'),
  submitReview: (user_word_id: number, feedback: string, request_id: string) =>
    http.post<unknown, ReviewResult>('/reviews/submit', { user_word_id, feedback, request_id }),

  overview: () => http.get<unknown, Overview>('/statistics/overview', { silent: true }),
  daily: (days = 14) => http.get<unknown, DailyCount[]>('/statistics/daily', { params: { days }, silent: true }),

  explain: (id: number, sentence?: string) =>
    http.post<unknown, ExplainResult>(`/ai/words/${id}/explain`, { sentence }),
  examples: (id: number) => http.post<unknown, ExamplesResult>(`/ai/words/${id}/examples`),
  compare: (id: number) => http.post<unknown, CompareResult>(`/ai/words/${id}/compare`),
  mnemonic: (id: number) => http.post<unknown, MnemonicResult>(`/ai/words/${id}/mnemonic`),
  chat: (document_id: number, question: string, signal: AbortSignal) =>
    http.post<unknown, RAGAnswer>('/ai/chat', { document_id, question }, { signal, silent: true }),
  study: (task: { goal: string } | { preset: StudyPreset }, signal: AbortSignal) =>
    http.post<unknown, StudyResult>('/ai/agent', {
      ...task, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    }, { signal, timeout: 50000, silent: true }),
}
