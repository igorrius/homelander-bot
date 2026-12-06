I consent to the controller of personal data ({{.Controller.Name}}) processing my personal data for the purpose “{{.Purpose.Title}}”{{if .Purpose.Description}}: {{.Purpose.Description}}{{else}}.{{end}}

**What data:** {{join ", " .Purpose.Data}}.

The data is needed only to check ownership or representation. You may cover your tax number and passport number on the scans: they are not needed for the check.

I can withdraw this consent at any time in the cabinet (“My data and consents”) or in the bot with /privacy. How the data is processed and what my rights are is in the [personal data policy]({{.PolicyURL}}).
