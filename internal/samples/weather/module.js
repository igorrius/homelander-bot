// Weather: every three hours it fetches the forecast for the building from
// Open-Meteo (free, no key, any place in the world), keeps it in
// weather.forecast and warns the chat the day before frost, strong wind, heavy
// rain or heat; every day at the chosen time it posts the day's forecast.

const UNITS = {
  metric: { query: "", temp: "°C", wind: "km/h", rain: "mm", frost: 0, heat: 32, gusts: 60, heavy: 20 },
  imperial: { query: "&temperature_unit=fahrenheit&wind_speed_unit=mph&precipitation_unit=inch",
    temp: "°F", wind: "mph", rain: "in", frost: 32, heat: 90, gusts: 37, heavy: 0.8 },
};

const TEXT = {
  en: {
    today: "Today", tomorrow: "Tomorrow", gusts: "gusts up to", rain: "precipitation",
    warn: "⚠️ Tomorrow, {date}:",
    frost: "frost down to {v}: keep the entrance doors closed and mind the ice on the steps.",
    wind: "wind gusts up to {v}: close the windows in the stairwells and take things off the balconies.",
    heavy: "heavy precipitation, {v}: check the roof drains and the basement.",
    heat: "heat up to {v}: keep the stairwells shaded and check on elderly neighbours.",
    sky: { 0: "clear", 1: "mostly clear", 2: "partly cloudy", 3: "overcast", 45: "fog", 51: "drizzle", 61: "rain",
      66: "freezing rain", 71: "snow", 77: "snow grains", 80: "showers", 85: "snow showers", 95: "thunderstorm" },
  },
  uk: {
    today: "Сьогодні", tomorrow: "Завтра", gusts: "пориви до", rain: "опади",
    warn: "⚠️ Завтра, {date}:",
    frost: "мороз до {v}: зачиняйте двері під'їзду й обережно на сходах, можлива ожеледь.",
    wind: "пориви вітру до {v}: зачиніть вікна на сходах і приберіть речі з балконів.",
    heavy: "сильні опади, {v}: перевірте водостоки на даху й підвал.",
    heat: "спека до {v}: затініть сходові клітки й провідайте літніх сусідів.",
    sky: { 0: "ясно", 1: "переважно ясно", 2: "мінлива хмарність", 3: "хмарно", 45: "туман", 51: "мряка", 61: "дощ",
      66: "крижаний дощ", 71: "сніг", 77: "снігова крупа", 80: "зливи", 85: "снігопад", 95: "гроза" },
  },
};

// The WMO weather code's group: 63 is "rain", 96 is "thunderstorm".
function sky(t, code) {
  const known = Object.keys(t.sky).map(Number).filter((c) => c <= code);
  return t.sky[Math.max(...known, 0)];
}

function num(v) {
  const r = Math.round(v * 10) / 10;
  return (r < 0 ? "−" : "") + String(Math.abs(r));
}

function fetchForecast(s, u) {
  const url = "https://api.open-meteo.com/v1/forecast?latitude=" + s.latitude + "&longitude=" + s.longitude +
    "&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_sum,wind_gusts_10m_max" +
    "&timezone=auto&forecast_days=2" + u.query;
  const r = homelander.http.fetch({ url, timeout: 8 });
  if (r.status !== 200 || !r.json || !r.json.daily) throw new Error("Open-Meteo answered " + r.status);
  const d = r.json.daily;
  return d.time.map((date, i) => ({
    date,
    code: d.weather_code[i],
    max: d.temperature_2m_max[i],
    min: d.temperature_2m_min[i],
    rain: d.precipitation_sum[i],
    gusts: d.wind_gusts_10m_max[i],
  }));
}

// What to warn about on a day, by the units' thresholds.
function warnings(day, u) {
  const w = [];
  if (day.min <= u.frost) w.push({ kind: "frost", value: num(day.min) + " " + u.temp });
  if (day.gusts >= u.gusts) w.push({ kind: "wind", value: num(day.gusts) + " " + u.wind });
  if (day.rain >= u.heavy) w.push({ kind: "heavy", value: num(day.rain) + " " + u.rain });
  if (day.max >= u.heat) w.push({ kind: "heat", value: num(day.max) + " " + u.temp });
  return w;
}

function describe(t, u, name, day) {
  let s = name + ": " + sky(t, day.code) + ", " + num(day.min) + "…" + num(day.max) + " " + u.temp +
    ", " + t.gusts + " " + num(day.gusts) + " " + u.wind;
  if (day.rain > 0) s += ", " + t.rain + " " + num(day.rain) + " " + u.rain;
  return s + ".";
}

export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.to || s.latitude === null || s.latitude === undefined || s.longitude === null || s.longitude === undefined) {
    homelander.log("warn", "choose where to post and the building's latitude and longitude in the settings");
    return;
  }
  const u = UNITS[s.units] || UNITS.metric;
  const t = TEXT[s.lang] || TEXT.en;
  const days = fetchForecast(s, u);
  homelander.data.set("weather.forecast", { days, units: s.units || "metric", checked_at: homelander.now() },
    { type: "json", description: "Today's and tomorrow's forecast for the building (module weather)" });
  homelander.metric("checks_total", 1);

  // Warn once a day about what tomorrow brings; a new kind of warning is posted too.
  const tomorrow = days[1];
  const w = tomorrow ? warnings(tomorrow, u) : [];
  const kinds = w.map((x) => x.kind).join(",");
  const told = homelander.kv.get("warned:" + (tomorrow ? tomorrow.date : ""));
  if (w.length > 0 && told !== kinds) {
    homelander.kv.set("warned:" + tomorrow.date, kinds, 3 * 24 * 3600);
    homelander.bus.publish("weather.warning", { date: tomorrow.date, warnings: w, units: s.units || "metric" });
    homelander.metric("warnings_total", w.length);
    const lines = w.map((x) => "• " + t[x.kind].replace("{v}", x.value));
    homelander.msg.send(s.to, t.warn.replace("{date}", tomorrow.date) + "\n" + lines.join("\n"));
  }
  if (e.type === "schedule:$daily_at" || e.type === "settings.changed") {
    const out = [describe(t, u, "🌤 " + t.today, days[0])];
    if (tomorrow) out.push(describe(t, u, t.tomorrow, tomorrow));
    homelander.msg.send(s.to, out.join("\n"));
  }
}
