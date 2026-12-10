import type { QAnswer, QAnswers, QCondition, QOption, QPage, QQuestion, QSchema, QType } from '../api/questionnaires'

/** Types that take no answer. */
export const unanswered = (t: QType) => t === 'info' || t === 'premise'
/** Types whose answer is one or more options. */
export const withOptions = (t: QType) => t === 'single' || t === 'multiple' || t === 'dropdown'

/** The next free id with a prefix: p1, p2… */
export function nextId(prefix: string, taken: string[]): string {
  for (let n = 1; ; n++) {
    const id = `${prefix}${n}`
    if (!taken.includes(id)) return id
  }
}

export const allQuestions = (s: QSchema): QQuestion[] => s.pages.flatMap((p) => p.questions)
/** Phone questions answered with the person's own phone: a new response starts with them, as the premise question
 * starts with the premise; the person can change them. */
export function phoneAnswers(s: QSchema | undefined, phone: string | undefined): QAnswers {
  if (!s || !phone) return {}
  return Object.fromEntries(allQuestions(s).filter((x) => x.type === 'phone').map((x) => [x.id, { text: phone }]))
}
export const optionIds = (os: QOption[] | undefined) => (os ?? []).map((o) => o.id)

/** The answer's values as a condition compares them (the server does the same). */
function values(q: QQuestion, a: QAnswer | undefined): string[] {
  if (!a) return []
  if (withOptions(q.type) || q.type === 'yes_no') return a.choices ?? []
  if (q.type === 'number' || q.type === 'scale') return a.number === undefined || a.number === null ? [] : [String(a.number)]
  if (q.type === 'consent') return a.checked ? ['true'] : []
  const t = (a.text ?? '').trim()
  return t ? [t] : []
}

function same(q: QQuestion, a: string, b: string) {
  if (q.type === 'number' || q.type === 'scale') return Number(a) === Number(b)
  if (q.type === 'short_text' || q.type === 'long_text' || q.type === 'email') return a.trim().toLowerCase() === b.trim().toLowerCase()
  return a === b
}

function met(c: QCondition, q: QQuestion, a: QAnswer | undefined): boolean {
  const vs = values(q, a)
  const want = c.values ?? []
  switch (c.op) {
    case 'answered': return vs.length > 0
    case 'not_answered': return vs.length === 0
    case 'equals': return vs.length === 1 && same(q, vs[0], want[0] ?? '')
    case 'not_equals': return vs.length > 0 && (vs.length !== 1 || !same(q, vs[0], want[0] ?? ''))
    case 'any_of': return vs.some((x) => want.some((y) => same(q, x, y)))
  }
  return false
}

/** The ids of the questions shown for these answers, and the pages that have any shown. */
export function visible(s: QSchema, answers: QAnswers): { questions: Set<string>; pages: Set<string> } {
  const shown = new Set<string>()
  const pages = new Set<string>()
  const all = new Map<string, QQuestion>()
  const cond = (c?: QCondition) => {
    if (!c) return true
    const q = all.get(c.question)
    return !!q && met(c, q, shown.has(c.question) ? answers[c.question] : undefined)
  }
  for (const p of s.pages) {
    const on = cond(p.show)
    if (on) pages.add(p.id)
    for (const q of p.questions) {
      if (on && cond(q.show)) shown.add(q.id)
      all.set(q.id, q)
    }
  }
  return { questions: shown, pages }
}

/** Whether an answer is empty. */
export function emptyAnswer(q: QQuestion, a: QAnswer | undefined): boolean {
  if (!a) return true
  if (q.type === 'consent') return !a.checked
  return values(q, a).length === 0 && (a.files ?? []).length === 0
}

/** The questions of a page that are shown, required and still empty. */
export function missingOnPage(p: QPage, shown: Set<string>, answers: QAnswers): string[] {
  return p.questions.filter((q) => q.required && shown.has(q.id) && emptyAnswer(q, answers[q.id])).map((q) => q.id)
}

/** The questions before this one that a condition may look at. */
export function earlierQuestions(s: QSchema, pageIndex: number, questionIndex: number): QQuestion[] {
  const out: QQuestion[] = []
  s.pages.forEach((p, pi) => p.questions.forEach((q, qi) => {
    if ((pi < pageIndex || (pi === pageIndex && qi < questionIndex)) && !unanswered(q.type) && q.type !== 'files') out.push(q)
  }))
  return out
}

/** A new question of a type with sensible defaults. */
export function newQuestion(type: QType, taken: string[]): QQuestion {
  const q: QQuestion = { id: nextId('q', taken), type, title: '' }
  if (withOptions(type)) q.options = [{ id: 'o1', text: '' }, { id: 'o2', text: '' }]
  if (type === 'scale') {
    q.min = 1
    q.max = 5
  }
  if (type === 'files') q.max = 5
  return q
}

/** Drops a condition that names a question no longer before it (after a move or a delete). */
export function pruneConditions(s: QSchema): QSchema {
  const before = new Set<string>()
  const ok = (c?: QCondition) => (c && before.has(c.question) ? c : undefined)
  return {
    pages: s.pages.map((p) => {
      const page: QPage = { ...p, show: ok(p.show) }
      page.questions = p.questions.map((q) => {
        const x: QQuestion = { ...q, show: ok(q.show) }
        before.add(q.id)
        return x
      })
      return page
    }),
  }
}
