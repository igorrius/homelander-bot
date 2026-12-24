import type { MeetingQuestion } from '../../../api/meetings'

/** A question in the editor: key stays with it while it moves and before it has an id. */
export type EditedQuestion = MeetingQuestion & { key: string }

let keys = 0
export const withKey = (q: MeetingQuestion): EditedQuestion => ({ ...q, key: q.id ? `q${q.id}` : `new${++keys}` })

export const emptyQuestion = (): EditedQuestion =>
  withKey({ id: 0, title: '', resolution: '', counting: 'area', majority: 50, onSheet: true, withdrawn: false, files: [] })
