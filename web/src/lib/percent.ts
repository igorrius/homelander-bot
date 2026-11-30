/** n of total in whole percent; 0 of nothing. */
export const percent = (n: number, total: number) => (total ? Math.round((n * 100) / total) : 0)
