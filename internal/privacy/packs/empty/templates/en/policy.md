# Personal data policy

> A blank to complete with what your country's law requires.

## Who is responsible for the data

{{if eq .Controller.Kind "person"}}The controller of personal data is **{{.Controller.Name}}**, a natural person (or several people jointly) who runs this site{{with .Community}} “{{.}}”{{end}} and decides what data is processed and why{{if .Controller.Address}}; address: {{.Controller.Address}}{{end}}.{{else}}The controller of personal data is **{{.Controller.Name}}**{{if .Controller.Code}}, code {{.Controller.Code}}{{end}}{{if .Controller.Address}}, {{.Controller.Address}}{{end}}.{{end}}
{{if .Controller.Responsible}}Responsible person: {{.Controller.Responsible}}. {{end}}Requests about your data: {{.Controller.Contact}}.
{{with .Controller.Processors}}
## Who processes the data on the controller's behalf
{{range .}}
- **{{.Name}}**{{if .Purpose}}: {{.Purpose}}{{end}}{{if .Country}} ({{.Country}}){{end}}{{end}}
{{end}}
## What data and why
{{range .Purposes}}
### {{.Title}}

- **Data:** {{join ", " .Data}}.
- **Basis:** {{if eq .Rule.Basis "consent"}}your consent{{else}}{{.Rule.Basis}}{{end}}{{if .Optional}} (optional){{end}}.
{{end}}
## Your rights

[Describe people's rights under your country's law and where they can complain.]

You can withdraw consent in the cabinet (“My data and consents”) or in the bot with /privacy.
