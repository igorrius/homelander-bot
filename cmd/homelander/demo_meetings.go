package main

import "fmt"

type demoMeetingText struct {
	title, organisation, place, intro, surveyor string
	questions                                   [][2]string
}

var demoMeetingTexts = map[string]demoMeetingText{
	"uk": {
		title: "Загальні збори, грудень 2026", organisation: "ОСББ «Сонячний двір»", place: "Хол першого під'їзду",
		intro:    "Збори скликало правління. Письмове опитування проводиться серед співвласників, які не голосували на зборах.",
		surveyor: "Коваленко Ірина Петрівна, голова правління",
		questions: [][2]string{
			{"Про обрання голови зборів", "Обрати головою зборів голову правління."},
			{"Про затвердження кошторису на 2027 рік", "Затвердити кошторис на 2027 рік. Внески з **01 січня 2027 року**:\n\n- на утримання будинку: **12,50 грн** за 1 м² на місяць;\n- до ремонтного фонду: **3,00 грн** за 1 м² на місяць.\n\nВнески сплачуються до 20 числа місяця, наступного за звітним."},
			{"Про заміну вхідних дверей у під'їздах", "Замінити вхідні двері в обох під'їздах коштом ремонтного фонду. Гранична вартість робіт: **180 000 грн**. Підрядника обирає правління щонайменше з трьох пропозицій."},
			{"Про встановлення шлагбаума", "Встановити шлагбаум на в'їзді у двір."},
			{"Про облаштування велопарковки", "Облаштувати велопарковку на 20 місць біля другого під'їзду."},
		},
	},
	"en": {
		title: "General meeting, December 2026", organisation: "Sunny Yard Homeowners Association", place: "The hall of entrance 1",
		intro:    "The board called the meeting. The written survey is for co-owners who did not vote at the meeting.",
		surveyor: "Iryna Kovalenko, chair of the board",
		questions: [][2]string{
			{"Electing the chair of the meeting", "Elect the chair of the board as the chair of the meeting."},
			{"Approving the budget for 2027", "Approve the budget for 2027. Fees from **1 January 2027**:\n\n- building maintenance: **UAH 12.50** per m² a month;\n- repair fund: **UAH 3.00** per m² a month.\n\nFees are paid by the 20th of the next month."},
			{"Replacing the entrance doors", "Replace the entrance doors of both entrances from the repair fund. The work may cost up to **UAH 180,000**. The board picks the contractor from at least three offers."},
			{"Installing a barrier", "Install a barrier at the entrance to the yard."},
			{"Bicycle parking", "Set up bicycle parking for 20 bikes by entrance 2."},
		},
	},
}

// meetings turns the General meetings module on with a draft: the first question was decided at the meeting itself, the
// fourth is withdrawn from the vote.
func (s *seeder) meetings(cookie string) {
	if s.err != nil {
		return
	}
	t := demoMeetingTexts[s.t.lang]
	s.call("PUT", "/api/v1/admin/modules/meetings", cookie, map[string]any{"enabled": true}, nil)
	var m struct {
		ID       int64          `json:"id"`
		Rev      int            `json:"rev"`
		Settings map[string]any `json:"settings"`
	}
	s.call("POST", "/api/v1/admin/meetings", cookie, map[string]any{"title": t.title, "from": 0}, &m)
	var qs []map[string]any
	for i, q := range t.questions {
		counting := "area"
		if i == 0 {
			counting = "owner"
		}
		qs = append(qs, map[string]any{"id": 0, "title": q[0], "resolution": q[1], "counting": counting, "majority": 50,
			"onSheet": i != 0, "withdrawn": i == 3, "fileIds": []int64{}})
	}
	s.call("PUT", fmt.Sprintf("/api/v1/admin/meetings/%d", m.ID), cookie, map[string]any{"rev": m.Rev, "title": t.title,
		"organisation": t.organisation, "heldOn": "2026-12-12", "heldAt": "18:00", "place": t.place, "surveyFrom": "2026-12-13",
		"surveyTo": "2027-01-20", "intro": t.intro, "surveyor": t.surveyor, "settings": m.Settings, "questions": qs}, nil)
}
