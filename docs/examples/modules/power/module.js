// Power outage schedule: an example module built through MCP (#5).
// Every 30 minutes it fetches Yasno's planned outages, keeps the group's
// schedule in power.schedule, and posts when it changes; every day at the
// chosen time it posts today's schedule.

const DAYS = { today: "Сьогодні", tomorrow: "Завтра" };

function hhmm(minutes) {
  const m = Math.max(0, Math.min(1440, minutes));
  return String(Math.floor(m / 60)).padStart(2, "0") + ":" + String(m % 60).padStart(2, "0");
}

// One day of a group: its status and the hours without power, merged.
function day(raw) {
  if (!raw) return { status: "unknown", off: [] };
  const off = [];
  for (const s of raw.slots || []) {
    if (s.type !== "Definite") continue;
    const last = off[off.length - 1];
    if (last && last[1] === s.start) last[1] = s.end;
    else off.push([s.start, s.end]);
  }
  return { status: raw.status || "unknown", date: raw.date || null, off };
}

function describe(name, d) {
  if (d.status === "WaitingForSchedule") return `${name}: графіка ще немає.`;
  if (d.status !== "ScheduleApplies" || d.off.length === 0) return `${name}: відключень не заплановано.`;
  return `${name} без світла: ` + d.off.map(([a, b]) => `${hhmm(a)}–${hhmm(b)}`).join(", ") + ".";
}

function fetchSchedule(s) {
  const url = `https://app.yasno.ua/api/blackout-service/public/shutdowns/regions/${s.region}/dsos/${s.dso}/planned-outages`;
  const r = homelander.http.fetch({ url, timeout: 8 });
  if (r.status !== 200 || !r.json) throw new Error(`Yasno answered ${r.status}`);
  const g = r.json[s.group];
  if (!g) throw new Error(`Yasno has no group ${s.group}`);
  return { group: s.group, today: day(g.today), tomorrow: day(g.tomorrow) };
}

function text(sch) {
  return `⚡ Черга ${sch.group}\n${describe(DAYS.today, sch.today)}\n${describe(DAYS.tomorrow, sch.tomorrow)}`;
}

export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.to || !s.group) {
    homelander.log("warn", "choose where to post and the group in the settings");
    return;
  }
  const sch = fetchSchedule(s);
  const key = JSON.stringify([sch.group, sch.today, sch.tomorrow]);
  const before = homelander.kv.get("last");
  homelander.data.set("power.schedule", { ...sch, checked_at: homelander.now() },
    { type: "json", description: "Planned outages of the chosen group (module power)" });
  homelander.kv.set("last", key);
  homelander.metric("checks_total", 1);

  const daily = e.type === "schedule:$daily_at";
  const changed = before !== null && before !== key;
  if (changed) {
    homelander.bus.publish("power.schedule_changed", { group: sch.group, today: sch.today, tomorrow: sch.tomorrow });
    homelander.metric("changes_total", 1);
  }
  if (daily || changed || e.type === "settings.changed") {
    homelander.msg.send(s.to, (changed && !daily ? "Графік змінився.\n" : "") + text(sch));
  }
}
