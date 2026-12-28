export function on_event(e) {
  if (e.type !== "action:open") return;
  // The core has already checked the permission. A guest opens only on the spot: by the code at the barrier.
  const { point } = homelander.settings.get();
  if (e.data.guest && point && (!e.data.point || e.data.point.id !== point)) {
    return { ok: false, text: "Scan the QR code at the barrier." };
  }
  const r = homelander.http.fetch({ url: "https://controller.example.org/open", method: "POST", body: { request: e.data.request }, timeout: 8 });
  return r.status === 200 ? "The barrier is opening." : { ok: false, text: "The barrier does not answer." };
}
