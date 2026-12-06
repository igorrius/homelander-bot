I consent to the controller of personal data ({{.Controller.Name}}) processing my personal data for the purpose “{{.Purpose.Title}}”{{if .Purpose.Description}}: {{.Purpose.Description}}{{else}}.{{end}}

**What data:** {{join ", " .Purpose.Data}}.

Other members of the community will see this data. Without this consent it is not shown.

I can withdraw this consent at any time in the cabinet (“My data and consents”) or in the bot with /privacy. How the data is processed and what my rights are is in the [personal data policy]({{.PolicyURL}}).
