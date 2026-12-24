package main

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

type demoMeetingText struct {
	title, organisation, place, intro, surveyor string
	chair, clerk, course                        string
	questions                                   [][2]string
}

var demoMeetingTexts = map[string]demoMeetingText{
	"uk": {
		title: "Загальні збори, грудень 2026", organisation: "ОСББ «Сонячний двір»", place: "Хол першого під'їзду",
		intro:    "Збори скликало правління. Письмове опитування проводиться серед співвласників, які не голосували на зборах.",
		surveyor: "Коваленко Ірина Петрівна, голова правління", chair: "Коваленко Ірина Петрівна", clerk: "Мельник Олег Іванович",
		course: "Збори відкрила голова правління. Вона розповіла, з чого складається кошторис і чому внесок на утримання зростає.\n\nСпіввласники запитали:\n\n- чи можна замінити двері без ремонтного фонду. Відповідь: ні, грошей на утримання для цього замало;\n- коли почнуть роботи. Відповідь: навесні, коли правління обере підрядника.\n\nПитання про шлагбаум зняли з голосування: спершу правління погодить проєкт із містом.",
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
		surveyor: "Iryna Kovalenko, chair of the board", chair: "Iryna Kovalenko", clerk: "Oleh Melnyk",
		course: "The chair of the board opened the meeting. She explained what the budget is made of and why the maintenance fee grows.\n\nThe co-owners asked:\n\n- whether the doors can be replaced without the repair fund. Answer: no, the maintenance money is not enough;\n- when the works start. Answer: in spring, once the board has chosen a contractor.\n\nThe question about the barrier was withdrawn: the board will agree the project with the city first.",
		questions: [][2]string{
			{"Electing the chair of the meeting", "Elect the chair of the board as the chair of the meeting."},
			{"Approving the budget for 2027", "Approve the budget for 2027. Fees from **1 January 2027**:\n\n- building maintenance: **UAH 12.50** per m² a month;\n- repair fund: **UAH 3.00** per m² a month.\n\nFees are paid by the 20th of the next month."},
			{"Replacing the entrance doors", "Replace the entrance doors of both entrances from the repair fund. The work may cost up to **UAH 180,000**. The board picks the contractor from at least three offers."},
			{"Installing a barrier", "Install a barrier at the entrance to the yard."},
			{"Bicycle parking", "Set up bicycle parking for 20 bikes by entrance 2."},
		},
	},
}

// demoVoterNames are invented owners of the flats whose ownership nobody confirmed yet: their paper sheets are entered
// by hand.
var demoVoterNames = map[string][]string{
	"uk": {"Савчук Олег", "Мельник Галина", "Кравець Юрій", "Литвин Оксана", "Гнатюк Роман", "Поліщук Віра", "Ткачук Андрій",
		"Марченко Лідія", "Романюк Степан", "Шевчук Наталія", "Бойчук Тарас", "Клименко Ольга"},
	"en": {"Oleh Savchuk", "Halyna Melnyk", "Yurii Kravets", "Oksana Lytvyn", "Roman Hnatiuk", "Vira Polishchuk", "Andrii Tkachuk",
		"Lidiia Marchenko", "Stepan Romaniuk", "Nataliia Shevchuk", "Taras Boichuk", "Olha Klymenko"},
}

var demoVoteDocuments = map[string]string{"uk": "Витяг із реєстру прав № 100", "en": "Register extract No. 100"}

// meetings turns the General meetings module on with two meetings of the same agenda: a draft, and a voting that runs
// with votes in it. The first question was decided at the meeting itself, the fourth is withdrawn from the vote.
func (s *seeder) meetings(cookie string, residents int64) {
	if s.err != nil {
		return
	}
	t := demoMeetingTexts[s.t.lang]
	// The sheets are signed in the cabinet through the Signatures module.
	for _, code := range []string{"signatures", "meetings"} {
		s.call("PUT", "/api/v1/admin/modules/"+code, cookie, map[string]any{"enabled": true}, nil)
	}
	s.meeting(cookie, t, false)
	if m := s.meeting(cookie, t, true); s.err == nil {
		s.call("POST", fmt.Sprintf("/api/v1/admin/meetings/%d/start", m.ID), cookie, map[string]any{"rev": m.Rev}, nil)
		s.meetingVotes(cookie, m)
		s.meetingSends(cookie, m, residents)
		s.call("PUT", fmt.Sprintf("/api/v1/admin/meetings/%d/protocol", m.ID), cookie, map[string]any{"number": "3", "date": demoDay(0),
			"chair": t.chair, "secretary": t.clerk, "course": t.course}, nil)
	}
}

// meetingSends has the general report go to the residents' chat every morning and the first section's every evening.
func (s *seeder) meetingSends(cookie string, m demoMeeting, residents int64) {
	at := fmt.Sprintf("/api/v1/admin/meetings/%d", m.ID)
	var secs struct {
		Items []struct {
			Key string `json:"key"`
		} `json:"items"`
	}
	s.call("GET", at+"/sections", cookie, nil, &secs)
	rules := []map[string]any{{"report": "all", "at": "10:00", "onClose": true, "active": true, "labelIds": []int64{residents}}}
	if s.err == nil && len(secs.Items) > 0 {
		rules = append(rules, map[string]any{"report": "section", "at": "20:00", "active": true,
			"sections": []map[string]any{{"section": secs.Items[0].Key, "labelIds": []int64{residents}}}})
	}
	s.call("PUT", at+"/sends", cookie, map[string]any{"items": rules}, nil)
}

// demoDay is a day counted from today: the demo's voting always runs.
func demoDay(n int) string { return time.Now().AddDate(0, 0, n).Format(time.DateOnly) }

type demoMeeting struct {
	ID        int64          `json:"id"`
	Rev       int            `json:"rev"`
	Settings  map[string]any `json:"settings"`
	Questions []struct {
		ID int64 `json:"id"`
	} `json:"questions"`
}

// meeting saves the demo's agenda; a running one votes with the flats of the first house and of the one
// with four entrances, whose areas are known.
func (s *seeder) meeting(cookie string, t demoMeetingText, running bool) demoMeeting {
	var m demoMeeting
	s.call("POST", "/api/v1/admin/meetings", cookie, map[string]any{"title": t.title, "from": 0}, &m)
	if s.err != nil {
		return m
	}
	if running {
		m.Settings["types"], m.Settings["houseIds"] = []string{"apartment"}, []int64{1, 5}
	}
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
		"organisation": t.organisation, "heldOn": demoDay(-12), "heldAt": "18:00", "place": t.place, "surveyFrom": demoDay(-11),
		"surveyTo": demoDay(27), "intro": t.intro, "surveyor": t.surveyor, "settings": m.Settings, "questions": qs}, &m)
	return m
}

// meetingVotes enters votes for most flats: some at the meeting, the rest on sheets, one of them invalid.
func (s *seeder) meetingVotes(cookie string, m demoMeeting) {
	at := fmt.Sprintf("/api/v1/admin/meetings/%d", m.ID)
	names := demoVoterNames[s.t.lang]
	for n := 1; n <= 42 && s.err == nil; n++ {
		var found struct {
			Items []struct {
				PremiseID int64  `json:"premiseId"`
				House     string `json:"house"`
				Number    string `json:"number"`
				Voters    []struct {
					OwnershipID int64 `json:"ownershipId"`
				} `json:"voters"`
			} `json:"items"`
		}
		s.call("GET", at+"/find-voters?q="+url.QueryEscape(strconv.Itoa(n)), cookie, nil, &found)
		first := ""
		for _, p := range found.Items {
			if first == "" {
				first = p.House
			}
			skip := n%3 == 0 || n == 17 // the demo resident of flat 17 has not voted yet
			if p.House != first {
				skip = n%7 > 6-n/10 // the further the entrance, the fewer votes
			}
			if p.Number != strconv.Itoa(n) || skip {
				continue
			}
			share := map[string]any{"premiseId": p.PremiseID, "ownerName": names[n%len(names)], "share": "1"}
			body := map[string]any{"way": "sheet", "signedOn": demoDay(-11 + n%8), "document": demoVoteDocuments[s.t.lang] + strconv.Itoa(n)}
			if len(p.Voters) > 0 {
				share, body["document"] = map[string]any{"ownershipId": p.Voters[0].OwnershipID}, ""
			}
			body["shares"] = []any{share}
			answer := func(q int) map[string]any {
				a := "for"
				if (n+q)%(q+3) == 0 {
					a = "against"
				}
				return map[string]any{"questionId": m.Questions[q].ID, "answer": a}
			}
			as := []any{answer(1), answer(2), answer(4)}
			if n%7 == 1 && p.House == first {
				body["way"], as = "meeting", append(as, answer(0))
			}
			if n == 20 && p.House == first {
				body["invalid"], as = "words", nil
			}
			body["answers"] = as
			s.call("POST", at+"/ballots", cookie, body, nil)
		}
	}
}
