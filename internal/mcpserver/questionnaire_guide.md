# How to build a Homelander questionnaire (an advanced poll)

A questionnaire is the **advanced** kind of poll in the Polls module: a form that residents fill in, in
their cabinet or through the bot: a damage survey after an emergency, a list of who needs a parking
space, an inventory of meters. The **simple** kind asks one question and counts votes (residents vote
with one tap in the bot); a questionnaire has pages of questions of many kinds and keeps every answer.
The Polls module must be on.

Residents and admins never see the word "questionnaire": the site, the cabinet and the bot call both
kinds a **poll**, and the admin panel calls this one an **advanced poll**. Say "poll" (or "advanced
poll" to an admin) when you talk to people; the tool names keep `questionnaire_`.

You write **drafts** only. An admin publishes, closes or cancels a questionnaire: you can ask for it
with `questionnaire_publish`, `questionnaire_close` and `questionnaire_cancel`, which make proposals the
admin applies in the panel. Give the admin the `admin_url` you get back.

## 1. The process

1. Agree with the admin what to ask, who answers (section 3) and until when.
2. Build the form (section 2) and save it with `questionnaire_save_draft`. Without `id` it creates a
   draft; with `id` it replaces the fields you give (always send the whole `schema`).
3. Run `questionnaire_validate` until it says `ok: true`: it runs every check publishing runs.
4. Give the admin the `admin_url` to preview it (the **Preview** tab shows the form as residents see
   it), then propose publishing with `questionnaire_publish` if they want you to.
5. Read the answers with `report_list` / `report_data` / `report_file`, kind `questionnaire` (section 5).

From a photo or a scan of a paper form, or a link to another form tool, rebuild the questions one to
one: keep the wording, turn "tick one" into `single`, "tick all that apply" into `multiple`, a
yes/no box into `yes_no`, and so on. Ask the admin when a question is unreadable.

## 2. The form

`schema` is `{"pages": [...]}`. Residents move through the pages with **Back** and **Next**.

```json
{"pages": [
  {"id": "about", "title": "About the premises", "questions": [
    {"id": "premise", "type": "premise"},
    {"id": "phone", "type": "phone", "title": "Contact phone", "required": true},
    {"id": "windows", "type": "yes_no", "title": "Are the windows damaged?", "required": true}
  ]},
  {"id": "windows_page", "title": "Windows",
   "show": {"question": "windows", "op": "equals", "values": ["yes"]},
   "questions": [
    {"id": "count", "type": "number", "title": "How many windows?", "min": 1, "max": 20, "unit": "pcs"},
    {"id": "photos", "type": "files", "title": "Photos", "max": 5}
  ]},
  {"id": "end", "questions": [
    {"id": "rooms", "type": "multiple", "title": "Which rooms?", "other": true,
     "options": [{"id": "kitchen", "text": "Kitchen"}, {"id": "bedroom", "text": "Bedroom"}]},
    {"id": "comment", "type": "long_text", "title": "Comment"}
  ]}
]}
```

- **ids** of pages, questions and options: `a-z`, `0-9`, `_`, at most 40 characters, unique (option
  ids within their question). Keep them stable: answers are stored by id, so on an open
  questionnaire ids, types and options cannot change.
- **Page**: `id`, optional `title` and `description`, optional `show` (a condition), `questions`.
- **Question**: `id`, `type`, `title`, optional `help` (a hint under it), `required`, `show`.
- Limits: 50 pages, 200 questions in all, 50 options per question, titles 300 characters,
  descriptions and help 4000.

### Question types

| type | what it asks | extra fields |
|---|---|---|
| `info` | a text block, no answer (use `title` and/or `help`) | |
| `short_text` | one line (up to 500 characters) | |
| `long_text` | a paragraph (up to 5000) | |
| `single` | one option (radio buttons) | `options`, `other` |
| `multiple` | several options (checkboxes) | `options`, `other`, `min`/`max` = fewest/most choices |
| `dropdown` | one option from a list | `options`, `other` |
| `yes_no` | yes or no | |
| `number` | a number | `min`, `max`, `unit` |
| `date` | a date | |
| `phone` | a phone number, checked and normalised | |
| `email` | an e-mail address | |
| `scale` | a whole number, default 1..5 (at most 1..10) | `min` (0 or 1), `max`, `minLabel`, `maxLabel` |
| `files` | photos or PDF files | `max` = most files, 1..10, default 5 |
| `premise` | shows the premises the answer is about (number, entrance, floor) from the housing stock; no answer | |
| `consent` | a box to tick ("I agree…"); with `required` it must be ticked | |

`other: true` adds an "Other: …" option with a text; its id in conditions is `other`.

### Conditions

`show` shows a page or a question only when an **earlier** question's answer matches:
`{"question": "<id>", "op": "<op>", "values": [...]}`.

| op | values | shown when |
|---|---|---|
| `equals` | one value | the answer is it: an option id, `yes`/`no`, a number, a text |
| `not_equals` | one value | answered with something else |
| `any_of` | one or more | one of them (several choices: contains one) |
| `answered` | none | anything was answered |
| `not_answered` | none | left empty |

A hidden question is not asked, not required and not counted in the results. A `files` question cannot
be a condition.

## 3. Who fills it in

| audience | one response is | scope |
|---|---|---|
| `premise` (default) | one per premises; any resident of it may answer for it, the last save wins | `house_ids` or `entrance_ids`, `status_ids`, `premise_types` |
| `person` | one per resident | `house_ids` or `entrance_ids`, `status_ids` |
| `labels` | one per person carrying one of `target_label_ids` (label_list) | `target_label_ids` (required to publish) |

Empty scope lists mean everyone: all houses, all residency statuses (status_list), and for premises the
voting types (apartments and non-residential). Only registered, active residents answer: there is no
public link.

Other settings:

- `label_ids`: where the announcement goes when it is published (labels from label_list: their chats,
  topics and people). Everyone who has to answer also gets a personal invitation from the bot.
- `announce_only` (default false): only the announcement to `label_ids` goes out: no personal
  invitations and no automatic reminder. Needs `label_ids` to publish.
- `ends_at`: RFC 3339 time it closes by itself (at most a year ahead; required in the future to
  publish when set). Empty: it runs until an admin closes it. A reminder goes out a day before the
  end to those who have not answered.
- `allow_edit` (default true): answers can be changed after sending, until it closes.
- `results_visible`: residents see the summary (counts and averages, never texts or contacts) once it
  is closed.

## 4. Texts and languages

Write the title, questions and options in the community's language (`languages` in site_get); a form
has one language. Keep questions short and concrete; put explanations in `help`. Ask for a phone only
when someone will call back, and say why in `help`.

## 5. Results

`questionnaire_get` gives counts (audience, submitted, drafts). For the answers use the reports:
`report_data` with `kind: "questionnaire"` and the questionnaire's `id`:

- `open` level: who answered of the audience, by entrance; the answers to choice and yes/no questions
  only once it is closed with `results_visible` on. This level may be shown to residents.
- `closed` level (admins): the answers to choice and yes/no questions, and for a `premise` audience
  the grid of premises and a row per premises (answered / draft / not, when).

No report has text answers, phones, e-mails, photos or names. When the admin needs those, they
download them on the questionnaire's **Answers** tab (CSV, XLSX, photos as ZIP); do not ask for them.
