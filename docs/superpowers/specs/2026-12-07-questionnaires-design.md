# Questionnaires — design

Epic #283. This step: #284 (core). Status: core done; the builder (#285), the cabinet and bot form (#286), results and
export (#288), announcements (#289) and MCP tools (#290) follow.

## Why

Polls answer one question with fixed options. Communities also need custom forms that premises or residents fill
in: a damage survey after an emergency, meter readings, a needs survey, a parking census.

## Decisions

- A built-in module `questionnaires` (on by default), separate from polls.
- Only registered residents answer, in the cabinet or from the bot (owner, 2026-12-07). No public link (#287 closed).
- Audience:
  - `premise`: one response per premise. Scope as in polls: houses or entrances (either; none = all), residency
    statuses (none = all; powers of attorney count), premise types (default: the voting types). Any eligible
    resident of the premise fills it in or edits it; the response records who saved it last.
  - `person`: one response per eligible resident, same scope.
  - `labels`: one response per active person who carries one of the chosen labels. The response is about the
    person's first premise, if any.
- The form is one JSON document stored with the questionnaire: pages (Back/Next) with questions.
- Question types: `info`, `short_text`, `long_text`, `single`, `multiple`, `dropdown`, `yes_no`, `number`, `date`,
  `phone`, `email`, `scale`, `files`, `premise`, `consent`. Choice questions may add an "Other: …" option.
  `premise` takes no answer: it shows the premise from the housing stock (number, entrance, floor), so a form never
  asks for them.
- Conditions: a page or a question is shown when an earlier question's answer `equals`, `not_equals`, is `any_of`,
  is `answered` or `not_answered`. Conditions only look at earlier, shown questions, so there are no cycles. Hidden
  questions are never required and their answers are dropped on save.
- A draft may be incomplete; publishing asks for a complete form. Once open, only texts may change (titles, help,
  option texts), plus the end, the editing and results switches and the announcement labels.
- Responses are saved as drafts and submitted. A submitted response changes only while `allowEdit` is on.
  Answers are re-checked on the server (types, limits, required, conditions); phones are normalised.
- An optional end closes the questionnaire automatically (checked once a minute).
- Files (photos, PDF) will be stored like the other modules' files: in `DOCUMENTS_DIR`, served only after an access
  check, each one backed up encrypted to S3 and the backup chat.

## API (admins)

`/api/v1/admin/questionnaires` — list (tabs drafts / open / finished), create; `/{id}` — get, patch, delete (drafts);
`/{id}/validate|publish|close|cancel|duplicate`. Every questionnaire carries `stats`: audience, submitted, drafts.
