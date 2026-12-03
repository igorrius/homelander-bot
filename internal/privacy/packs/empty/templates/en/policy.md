# Personal data policy

> A blank to complete with what your country's law requires.

## Who processes the data

The controller of personal data is **{{.Controller.Name}}**{{if .Controller.Address}}, {{.Controller.Address}}{{end}}. Requests about your data: {{.Controller.Contact}}.

## What data and why
{{range .Purposes}}
### {{.Title}}

- **Data:** {{join ", " .Data}}.
- **Basis:** {{if eq .Rule.Basis "consent"}}your consent{{else}}{{.Rule.Basis}}{{end}}{{if .Optional}} (optional){{end}}.
{{end}}
## Your rights

[Describe people's rights under your country's law and where they can complain.]

You can withdraw consent in the cabinet (“My data and consents”) or in the bot with /privacy.
