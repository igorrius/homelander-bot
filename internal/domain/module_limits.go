package domain

import (
	"fmt"
	"time"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Manifest caps that are not named elsewhere.
const (
	moduleMaxPublishes = 50
	moduleMaxWebhooks  = 20
	moduleMaxEvents    = 50
	moduleMaxHosts     = 20
)

// Webhook guards: a body of at most ModuleHookMaxBody; per service account
// ModuleHookPerMinute calls a minute.
const (
	ModuleHookMaxBody   = 64 << 10
	ModuleHookPerMinute = 60
)

// ModuleNearLimit is the share of a limit at which the core warns a module's
// author before the limit refuses a write: in the module's log (installed) and
// in module_test (a draft), where data grows with the community.
const (
	moduleWarnShare     = 0.8
	moduleTestWarnShare = 0.5
)

// ModuleLimit is one limit a module lives with, for the module guide and the
// docs: what it applies to and how much, as the code enforces it.
type ModuleLimit struct {
	Area  string
	Limit string
}

// ModuleLimits lists every limit the core enforces on a module, built from the
// same constants the checks use, so the guide a model reads cannot drift from
// what the core refuses.
func ModuleLimits() []ModuleLimit {
	return []ModuleLimit{
		{"One run", fmt.Sprintf("%s of the module's own code (host calls such as http.fetch do not count), %s of memory, %s of stack; a run over time is stopped and the module reloaded",
			dur(modrt.DefaultTimeout), size(modrt.DefaultMemory), size(modrt.DefaultStack))},
		{"Source", size(moduleMaxSource)},
		{"One host call", fmt.Sprintf("arguments ≤ %s; an event or a result ≤ %s", size(modrt.MaxCallSize), size(modrt.MaxCallSize))},
		{"Failures", fmt.Sprintf("an event is retried %d times (after %s); after %d failed runs in a row the module is paused", moduleRetries, durs(moduleBackoff), moduleMaxFailures)},
		{"Event chains", fmt.Sprintf("an event passes from module to module at most %d times", ModuleMaxHops)},
		{"modules.call", fmt.Sprintf("≤ %d calls per event, ≤ %s each and ≤ %s together (nested calls included); ≤ %d methods and ≤ %d calls in the manifest; a module already in the chain of calls cannot be called again",
			moduleCallsPerRun, dur(moduleCallTimeout), dur(moduleCallsTime), moduleMaxMethods, moduleMaxCalls)},
		{"kv (private state)", fmt.Sprintf("≤ %s a value (its JSON), ≤ %d keys, TTL ≤ %s. A value that holds one entry per premise, person or row grows with the community: keep one key per item or per bucket, not one key for everything",
			size(moduleKVMaxValue), moduleKVMaxKeys, dur(moduleKVMaxTTL*time.Second))},
		{"kv.list", fmt.Sprintf("≤ %d keys a call (default %d); page with after", moduleKVListMax, moduleKVListDefault)},
		{"Data space value", fmt.Sprintf("a json value ≤ %s, a text ≤ %d characters", size(maxDataJSON), maxDataText)},
		{"Data space table", fmt.Sprintf("≤ %d rows in all, ≤ %d columns, a text cell ≤ %d characters; table.upsert ≤ %d rows at once, table.rows limit 1–%d (default %d)",
			maxDataRows, maxDataColumns, maxDataText, maxDataRows, maxDataRows, moduleRowsDefault)},
		{"Webhooks (incoming)", fmt.Sprintf("≤ %d per module; a body ≤ %s; a service account makes ≤ %d calls a minute", moduleMaxWebhooks, size(ModuleHookMaxBody), ModuleHookPerMinute)},
		{"http.fetch", fmt.Sprintf("≤ %d per event, ≤ %s each, an answer ≤ %s, a body sent ≤ %s, ≤ %d redirects; ≤ %d hosts in the manifest",
			moduleFetchPerRun, dur(moduleFetchTimeout), size(moduleFetchMaxBody), size(moduleFetchMaxSend), moduleFetchRedirect, moduleMaxHosts)},
		{"http.send (outgoing webhooks)", fmt.Sprintf("≤ %d per event, ≤ %d waiting per module, %d attempts (retries after %s)",
			moduleSendPerRun, moduleSendMaxQueue, len(moduleSendBackoff)+1, durs(moduleSendBackoff))},
		{"Local network", fmt.Sprintf("≤ %d addresses an admin allows", moduleLocalMax)},
		{"msg.send", fmt.Sprintf("text ≤ %d characters; ≤ %d per event, ≤ %d an hour; buttons ≤ %d rows of ≤ %d, a label ≤ %d characters",
			moduleMsgMaxText, moduleMsgPerRun, moduleMsgPerHour, moduleMsgMaxRows, moduleMsgMaxPerRow, moduleMsgButtonText)},
		{"msg.send_premise", fmt.Sprintf("≤ %d per event, ≤ %d an hour; in shadow mode the first %d of a run go to the admins", moduleMsgPremisePerRun, moduleMsgPremisePerHour, moduleShadowPerRun)},
		{"Requests", fmt.Sprintf("requests.create ≤ %d a day; requests.comment and requests.transition ≤ %d per event; ≤ %d categories in the manifest; requests.get returns the last %d public comments",
			moduleRequestsPerDay, moduleRequestNotes, moduleMaxRequestCats, moduleRequestsComments)},
		{"stock.premises", fmt.Sprintf("limit 1–%d (default %d); page with offset", moduleStockMax, moduleStockDefault)},
		{"people.with_permission", fmt.Sprintf("≤ %d people", peopleMax)},
		{"Files", fmt.Sprintf("photos (JPEG, PNG, WebP) and PDFs ≤ %s each; a files field takes ≤ %d; a module keeps ≤ %d files and ≤ %s; one person has ≤ %d uploads waiting; an upload no form took is deleted after %s; a message takes ≤ %d files, one file and a text ≤ %d characters go as one message (the text is its caption), otherwise the files go first and the text with the buttons after them; files.list ≤ %d at once",
			size(MaxDocumentSize), formMaxFiles, moduleFilesMax, size(moduleFilesBytes), filePendingPerPerson, dur(fileOrphanAge), moduleMsgMaxFiles, moduleCaptionMax, moduleFilesPage)},
		{"Member tags", fmt.Sprintf("≤ %d characters", MemberTagMaxLen)},
		{"Metrics", fmt.Sprintf("≤ %d names, ≤ %d label sets a name, ≤ %d labels", moduleMetricNames, moduleMetricSeries, moduleMetricLabels)},
		{"Log", fmt.Sprintf("≤ %d lines a run, ≤ %d characters a line, attributes ≤ %s; the last %d lines or %s are kept", moduleLogLines, moduleLogMessage, size(moduleLogAttrSize), moduleLogKeep, dur(moduleLogMaxAge))},
		{"Manifest", fmt.Sprintf("≤ %d events, ≤ %d published topics, ≤ %d webhooks, ≤ %d hosts, ≤ %d permissions; module_draft_save names any other field it refuses",
			moduleMaxEvents, moduleMaxPublishes, moduleMaxWebhooks, moduleMaxHosts, moduleMaxPermissions)},
		{"Actions", fmt.Sprintf("≤ %d; an answer ≤ %d characters, state ≤ %s, cooldown ≤ %s", moduleMaxActions, moduleActionMaxText, size(moduleActionMaxState), dur(moduleActionMaxCool*time.Second))},
		{"Message actions", fmt.Sprintf("≤ %d; one forward takes ≤ %d messages sent together and ≤ %d files, photos and PDFs ≤ %s each; a person hands over ≤ %d a minute (actions included)",
			moduleMaxMessageActions, messageMaxParts, moduleMsgMaxFiles, size(MaxDocumentSize), actionPerPersonMinute)},
		{"Pages", fmt.Sprintf("≤ %d pages, ≤ %d forms of ≤ %d fields; an answer ≤ %d blocks at the top, ≤ %d in all, nesting ≤ %d, ≤ %s, a table ≤ %d rows, ≤ %d buttons (≤ %d a row), an arg ≤ %d characters, a text ≤ %d characters; in the bot ≤ %d characters and ≤ %d buttons",
			moduleMaxPages, moduleMaxForms, moduleMaxFormField, pageMaxBlocks, pageMaxNodes, pageMaxDepth, size(pageMaxBytes), pageMaxRows, pageMaxButtons, pageMaxRowButtons, pageMaxArg, pageMaxText, botPageMaxText, botPageMaxKeys)},
		{"Page use", fmt.Sprintf("one person opens ≤ %d pages and makes ≤ %d calls or forms a minute", pageOpensPerMinute, pageCallsPerMinute)},
		{"Menu number", fmt.Sprintf("pages.badge takes a whole number 0–%d (0 or null removes it)", pageBadgeMax)},
		{"module_test", fmt.Sprintf("≤ %d events, ≤ %s of fake time, ≤ %d recorded writes", moduleTestEvents, dur(moduleTestMaxAfter), moduleTestActions)},
	}
}

// size writes bytes as KiB or MiB.
func size(n int) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return fmt.Sprintf("%d MiB", n>>20)
	case n >= 1<<10 && n%(1<<10) == 0:
		return fmt.Sprintf("%d KiB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// dur writes a duration in its largest whole unit.
func dur(d time.Duration) string {
	switch {
	case d >= 365*24*time.Hour && d%(365*24*time.Hour) == 0:
		return countOf(int(d/(365*24*time.Hour)), "year")
	case d >= 24*time.Hour && d%(24*time.Hour) == 0:
		return countOf(int(d/(24*time.Hour)), "day")
	case d >= time.Hour && d%time.Hour == 0:
		return countOf(int(d/time.Hour), "hour")
	case d >= time.Minute && d%time.Minute == 0:
		return countOf(int(d/time.Minute), "minute")
	}
	return countOf(int(d/time.Second), "second")
}

func durs(ds []time.Duration) string {
	out := ""
	for i, d := range ds {
		if i > 0 {
			out += ", "
		}
		out += dur(d)
	}
	return out
}

func countOf(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
