# Personal data policy

## Who is responsible for the data

{{if eq .Controller.Kind "person"}}The controller of personal data is **{{.Controller.Name}}**, a natural person (or several people jointly) who runs this site{{with .Community}} “{{.}}”{{end}} and decides what data is processed and why{{if .Controller.Address}}; address: {{.Controller.Address}}{{end}}.{{else}}The controller of personal data is **{{.Controller.Name}}**{{if .Controller.Code}}, code {{.Controller.Code}}{{end}}{{if .Controller.Address}}, {{.Controller.Address}}{{end}}.{{end}}
{{if .Controller.Responsible}}Responsible person: {{.Controller.Responsible}}. {{end}}Requests about your data: {{.Controller.Contact}}.
{{with .Controller.Processors}}
## Who processes the data on the controller's behalf
{{range .}}
- **{{.Name}}**{{if .Purpose}}: {{.Purpose}}{{end}}{{if .Country}} ({{.Country}}){{end}}{{end}}
{{end}}
## What data, why and on what basis
{{range .Purposes}}
### {{.Title}}

{{if .Description}}{{.Description}}

{{end}}- **Data:** {{join ", " .Data}}.
- **Basis:** {{if eq .Rule.Basis "consent"}}your consent{{else if eq .Rule.Basis "contract"}}a contract with you{{else if eq .Rule.Basis "legal_obligation"}}a legal obligation{{else if eq .Rule.Basis "legitimate_interest"}}the controller's legitimate interest (order in chats, security){{else}}—{{end}}{{if .Optional}} (optional){{end}}.
{{if .Rule.Retention}}- **Kept after withdrawal or the end of processing for:** {{.Rule.Retention}} (ISO 8601).
{{end}}{{end}}
## Who receives the data

- Telegram, the channel the bot works through; Telegram processes your messages with the bot as a separate controller.
- Backup storage and admins' AI assistants, when the admins connected them. Transfers outside Ukraine go to EEA states and parties to Council of Europe Convention 108 without further conditions, to other states only with your consent.
- Other members of the community see your data only where you agreed to it.

## Your rights

Under Article 8 of the Law of Ukraine “On Personal Data Protection” you may learn which of your data is processed, why and where; access it; ask to correct or erase it; withdraw consent; object to processing; and complain{{with .Authority}} to the supervisory authority ([{{.Title}}]({{.URL}})){{end}} or to a court.

You can withdraw consent in the cabinet (“My data and consents”) or in the bot with /privacy.
{{if .Law}}
## Law
{{range .Law}}
- [{{.Title}}]({{.URL}}){{end}}
{{end}}
