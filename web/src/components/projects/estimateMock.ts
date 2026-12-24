// PROTOTYPE (#460): made-up lines for the demo's project 4, texts in place. No API yet.
export interface EstimateLine { id: number; stageId: number; what: string; qty: number; unit: string; price: number; fact: number }
export const mockLines: EstimateLine[] = [
  { id: 1, stageId: 5, what: 'Акумулятор LiFePO4 100 А·год', qty: 1, unit: 'шт', price: 890000, fact: 900000 },
  { id: 2, stageId: 5, what: 'Інвертор 3 кВт', qty: 1, unit: 'шт', price: 280000, fact: 280000 },
  { id: 3, stageId: 5, what: 'Доставка', qty: 1, unit: 'послуга', price: 30000, fact: 0 },
  { id: 4, stageId: 6, what: 'Кабель і автомати', qty: 120, unit: 'м', price: 3500, fact: 45000 },
  { id: 5, stageId: 6, what: 'Світильники з датчиком руху', qty: 24, unit: 'шт', price: 15000, fact: 0 },
  { id: 6, stageId: 6, what: 'Роботи електрика', qty: 1, unit: 'послуга', price: 520000, fact: 0 },
]
