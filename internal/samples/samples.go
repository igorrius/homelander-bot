// Package samples holds sample modules for tests and the demo. They are not
// installed in any community: an admin's own agent builds the modules a
// community needs (docs/guide/build-a-module.md).
package samples

import _ "embed"

// The weather module: the day's forecast from Open-Meteo for any place in the
// world, and warnings the day before frost, strong wind, heavy rain or heat.
var (
	//go:embed weather/manifest.json
	WeatherManifest []byte
	//go:embed weather/module.js
	WeatherSource string
	// WeatherForecast is an answer of Open-Meteo for the module's request: frost
	// and strong wind tomorrow.
	//go:embed weather/forecast.json
	WeatherForecast []byte
)

// The barrier module: one action that residents and their guests may use, from the bot, the cabinet or a QR code at the
// barrier. The recipe in docs/guide/module-playbook.md shows it.
var (
	//go:embed gate/manifest.json
	GateManifest []byte
	//go:embed gate/module.js
	GateSource string
)
