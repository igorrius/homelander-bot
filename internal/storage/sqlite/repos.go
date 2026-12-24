package sqlite

import "github.com/igorrius/homelander-bot/internal/domain"

// NewRepos returns every repository backed by db.
func NewRepos(db DB) domain.Repos {
	return domain.Repos{
		Tx: db, Users: Users{DB: db}, Roles: Roles{DB: db}, Channels: Channels{DB: db}, Houses: Houses{DB: db},
		Statuses: Statuses{DB: db}, Residencies: Residencies{DB: db}, Premises: Premises{DB: db}, Entrances: Entrances{DB: db}, Codes: Codes{DB: db},
		Sessions: Sessions{DB: db}, Site: Site{DB: db}, Audit: Audit{DB: db},
		Chats: Chats{DB: db}, Topics: Topics{DB: db}, Labels: Labels{DB: db},
		Outbox: Outbox{DB: db}, RegTokens: RegTokens{DB: db}, Notifications: Notifications{DB: db},
		Data: Data{DB: db}, Pages: Pages{DB: db}, MCP: MCP{DB: db}, LoginLinks: LoginLinks{DB: db},
		Modules: Modules{DB: db}, Feed: Feed{DB: db}, Backups: Backups{DB: db},
		Penalties:          Penalties{DB: db},
		PenaltyAppeals:     PenaltyAppeals{DB: db},
		SimplePages:        SimplePages{DB: db},
		Pins:               Pins{DB: db},
		Polls:              Polls{DB: db},
		Questionnaires:     Questionnaires{DB: db},
		QuestionnaireFiles: QuestionnaireFiles{DB: db},
		Files:              Files{DB: db},
		Property:           Property{DB: db},
		Projects:           Projects{DB: db},
		Contributions:      Contributions{DB: db},
		Expenses:           Expenses{DB: db},
		Estimates:          Estimates{DB: db},
		Privacy:            Privacy{DB: db},
		ReportCards:        ReportCards{DB: db},
		Proposals:          Proposals{DB: db},
		InstalledModules:   InstalledModules{DB: db},
		ServiceAccounts:    ServiceAccounts{DB: db},
		LanguagePacks:      LanguagePacks{DB: db},
		Vehicles:           Vehicles{DB: db},
		Requests:           Requests{DB: db},
		Signatures:         Signatures{DB: db},
		VehicleCalls:       VehicleCalls{DB: db},
		Life:               CommunityLife{DB: db},
		ResidentList:       ResidentList{DB: db},
		Fields:             Fields{DB: db},
		JoinRequests:       JoinRequests{DB: db},
		Invitations:        Invitations{DB: db},
		Menus:              Menus{DB: db},
		PageKeys:           PageKeys{DB: db},
		PersonNotes:        PersonNotes{DB: db},
		Merger:             Users{DB: db},
		OwnerTaxIDs:        OwnerTaxIDs{DB: db},
	}
}
