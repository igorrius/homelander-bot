import type { Project } from '../api/projects'

/** No ticks in a project's team. */
export const none = { money: false, work: false, manage: false }

/** A published project as the cabinet gets it: a resident's view, with two stages and a collection. */
export function project(over: Partial<Project> = {}): Project {
  return {
    id: 5, title: 'Battery for the lights', summary: 'Lights during power cuts', description: 'Line one\nLine two', coverUrl: null,
    status: 'execution', published: true, publishedAt: '2026-12-01T10:00:00Z', scope: 'houses', houseIds: [1], entranceIds: [], scopeText: 'House A',
    premiseTypes: ['apartment'], plannedStart: '2026-11-01', plannedEnd: '2027-01-31', actualEnd: '',
    payWays: [{ kind: 'account', recipient: 'Demo HOA', iban: 'UA213223130000026007233566001', purpose: 'Battery' }, { kind: 'cash', text: 'Emma, flat 17' }],
    showContributors: false, showExpenses: false, showOnSite: true, showBalance: false, balanceAllowed: false, sitePage: '',
    polls: [{ id: 7, question: 'Do we do it?', state: 'open' }],
    stages: [
      { id: 21, title: 'Battery and inverter', status: 'done', target: 1200000, collectionOpen: false, suggest: 'none', collected: 0, otherSources: [], contributed: 0 },
      { id: 22, title: 'Wiring', status: 'execution', target: 1300000, collectionOpen: true, suggest: 'none', collected: 0, otherSources: [], contributed: 0 },
    ],
    collection: null, collectionOn: true, expensesOn: false, estimateOn: false, showEstimate: false, counted: 40, spent: null,
    progress: { kind: 'stages', done: 1, total: 2, percent: 50 }, progressPercent: null,
    totals: { target: 2500000, collected: 0, otherSources: 0, others: [], contributed: 0 },
    team: [{ name: 'Iryna Lead', money: true, work: true, manage: true }],
    currency: 'UAH',
    can: { money: false, seeMoney: false, contribute: false, manage: false, edit: false, stageStatus: false, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false },
    myPerms: none, requests: { count: 0 }, openCollection: null, mine: [], mySubmissions: [], report: null, readyToFinish: false, labelIds: [], feedOn: false, createdAt: '2026-11-27T10:00:00Z', updatedAt: '2026-11-27T10:00:00Z',
    ...over,
  }
}
