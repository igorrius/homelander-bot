# Політика щодо персональних даних

> Заготовка: доповніть її вимогами законодавства вашої країни.

## Хто відповідає за дані

{{if eq .Controller.Kind "person"}}Володілець персональних даних — **{{.Controller.Name}}**, фізична особа (або кілька осіб спільно), яка адмініструє цей сайт{{with .Community}} «{{.}}»{{end}} і визначає, які дані й навіщо обробляються{{if .Controller.Address}}; адреса: {{.Controller.Address}}{{end}}.{{else}}Володілець персональних даних — **{{.Controller.Name}}**{{if .Controller.Code}}, код {{.Controller.Code}}{{end}}{{if .Controller.Address}}, {{.Controller.Address}}{{end}}.{{end}}
{{if .Controller.Responsible}}Відповідальна особа: {{.Controller.Responsible}}. {{end}}Запити щодо ваших даних: {{.Controller.Contact}}.
{{with .Controller.Processors}}
## Хто обробляє дані за дорученням володільця
{{range .}}
- **{{.Name}}**{{if .Purpose}}: {{.Purpose}}{{end}}{{if .Country}} ({{.Country}}){{end}}{{end}}
{{end}}
## Які дані і навіщо
{{range .Purposes}}
### {{.Title}}

- **Дані:** {{join ", " .Data}}.
- **Підстава:** {{if eq .Rule.Basis "consent"}}ваша згода{{else}}{{.Rule.Basis}}{{end}}{{if .Optional}} (необов'язково){{end}}.
{{end}}
## Ваші права

[Опишіть права людини за законом вашої країни і куди можна поскаржитися.]

Згоду можна відкликати в кабінеті («Мої дані та згоди») або в боті командою /privacy.
