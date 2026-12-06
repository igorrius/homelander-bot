I consent to the controller of personal data ({{.Controller.Name}}) processing my personal data for the purpose “{{.Purpose.Title}}”{{if .Purpose.Description}}: {{.Purpose.Description}}{{else}}.{{end}}

**What data:** {{join ", " .Purpose.Data}}.

This consent is needed to be a member of the community in the system: without it the application cannot be accepted, and withdrawing it turns the account off.

I can withdraw this consent at any time in the cabinet (“My data and consents”) or in the bot with /privacy. How the data is processed and what my rights are is in the [personal data policy]({{.PolicyURL}}).
