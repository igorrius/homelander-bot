// Host API v1: the module's view of the core. Every function calls the one
// host entry point with its arguments as a JSON array and gets back
// {"ok": result} or {"error": {"code", "message"}}, thrown as a HomelanderError.
(function (call) {
  "use strict";

  class HomelanderError extends Error {
    constructor(code, message) {
      super(message || code);
      this.name = "HomelanderError";
      this.code = code;
    }
  }

  function host(name, args) {
    const r = JSON.parse(call(name, JSON.stringify(args)));
    if (r.error) throw new HomelanderError(r.error.code, r.error.message);
    return r.ok === undefined ? null : r.ok;
  }

  const opt = (v) => (v === undefined ? null : v);

  function text(args) {
    return args
      .map((a) => {
        if (typeof a === "string") return a;
        if (a instanceof Error) return a.stack ? a.message + "\n" + a.stack : a.message;
        try {
          return JSON.stringify(a);
        } catch (e) {
          return String(a);
        }
      })
      .join(" ");
  }

  const log = (level, message, attrs) => {
    host("log", [String(level), String(message), opt(attrs)]);
  };

  const homelander = {
    version: "homelander/v1",
    data: {
      get: (key) => host("data.get", [key]),
      set: (key, value, options) => host("data.set", [key, opt(value), opt(options)]),
    },
    table: {
      rows: (key, filter, limit) => host("table.rows", [key, opt(filter), opt(limit)]),
      upsert: (key, rows, options) => host("table.upsert", [key, opt(rows), opt(options)]),
      delete: (key, ids) => host("table.delete", [key, opt(ids)]),
    },
    kv: {
      get: (key) => host("kv.get", [key]),
      set: (key, value, ttlSeconds) => host("kv.set", [key, opt(value), opt(ttlSeconds)]),
      list: (options) => host("kv.list", [opt(options)]),
    },
    settings: {
      get: () => host("settings.get", []),
    },
    bus: {
      publish: (topic, payload) => host("bus.publish", [topic, opt(payload)]),
    },
    modules: {
      call: (method, input) => host("modules.call", [method, opt(input)]),
    },
    msg: {
      send: (destination, text, options) => host("msg.send", [destination, text, opt(options)]),
      delete: (ref) => host("msg.delete", [ref]),
      edit: (ref, text, options) => host("msg.edit", [ref, text, opt(options)]),
      pin: (ref) => host("msg.pin", [ref]),
      unpin: (ref) => host("msg.unpin", [ref]),
      delete_group: (chat, message) => host("msg.delete_group", [chat, message]),
      tag_members: (chat, message, templates, opts) => host("msg.tag_members", [chat, message, templates, opts ?? null]),
      tag_user: (chat, user, templates, opts) => host("msg.tag_user", [chat, user, templates, opts ?? null]),
      send_premise: (premise, text, options) => host("msg.send_premise", [premise, text, opt(options)]),
      reply: (text, options) => host("msg.reply", [text, opt(options)]),
      dm: (user, text, options) => host("msg.dm", [user, text, opt(options)]),
    },
    chat: {
      approve: (chat, user) => host("chat.approve", [chat, user]),
      decline: (chat, user) => host("chat.decline", [chat, user]),
      invite: (chat, user) => host("chat.invite", [chat, user]),
      remove: (chat, user) => host("chat.remove", [chat, user]),
    },
    vehicles: {
      normalize: (plate) => host("vehicles.normalize", [plate]),
      lookup: (plate) => host("vehicles.lookup", [plate]),
      call: (plate, reason, note) => host("vehicles.call", [plate, reason, opt(note)]),
    },
    requests: {
      create: (request) => host("requests.create", [request]),
      comment: (id, text, options) => host("requests.comment", [id, text, opt(options)]),
      transition: (id, edge, options) => host("requests.transition", [id, edge, opt(options)]),
      get: (id) => host("requests.get", [id]),
    },
    stock: {
      houses: () => host("stock.houses", []),
      premise: (id, locale) => host("stock.premise", [id, opt(locale)]),
      premises: (filter, limit) => host("stock.premises", [opt(filter), opt(limit)]),
    },
    property: {
      ownerships: (premise) => host("property.ownerships", [premise]),
    },
    pages: {
      badge: (page, count) => host("pages.badge", [page, count === undefined ? null : count]),
    },
    people: {
      with_permission: (key) => host("people.with_permission", [key]),
      get: (id) => host("people.get", [id]),
    },
    fields: {
      list: () => host("fields.list", []),
      get: (entity, id) => host("fields.get", [entity, id]),
      set: (entity, id, values) => host("fields.set", [entity, id, values]),
      find: (code, value) => host("fields.find", [code, value]),
    },
    files: {
      get: (id) => host("files.get", [id]),
      list: (opts) => host("files.list", [opt(opts)]),
      delete: (id) => host("files.delete", [id]),
    },
    http: {
      fetch: (request) => host("http.fetch", [typeof request === "string" ? { url: request } : request]),
      send: (request) => host("http.send", [request]),
    },
    log,
    metric: (name, value, labels) => {
      host("metric", [name, value, opt(labels)]);
    },
    now: () => host("now", []),
    random: () => host("random", []),
    HomelanderError,
  };
  for (const v of Object.values(homelander)) {
    if (v && typeof v === "object") Object.freeze(v);
  }
  Object.defineProperty(globalThis, "homelander", { value: Object.freeze(homelander), enumerable: true });

  const consoleAt = (level) => (...args) => log(level, text(args));
  Object.defineProperty(globalThis, "console", {
    value: Object.freeze({
      log: consoleAt("info"),
      info: consoleAt("info"),
      debug: consoleAt("debug"),
      warn: consoleAt("warn"),
      error: consoleAt("error"),
    }),
    enumerable: true,
  });
})(globalThis.__homelander_v1);
delete globalThis.__homelander_v1;
