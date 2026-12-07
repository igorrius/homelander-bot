(function () {
  // Injected by Homelander into every site page. It asks our header for the
  // viewer's data and hands it to the page as a homelander:data message (and
  // in window.homelanderData). The header answers only a ready that carries
  // the nonce of this frame load ('hl' in the URL), and only through the
  // MessageChannel made here: the channel belongs to this document, so once
  // the frame navigates elsewhere nothing more reaches the new document.
  //
  // It also fills in every <homelander-account> element: log in and register
  // for a guest, the cabinet (and the admin panel) when signed in, and the
  // language switch. The header sends what it needs as homelander:account;
  // it never names the viewer, so the page cannot learn who is looking.
  var nonce = new URLSearchParams(location.search).get('hl');
  var port = null;
  var account = null;

  var css =
    ':host{display:inline-flex;align-items:center;gap:var(--homelander-account-gap,8px);' +
    'font:inherit;font-family:var(--homelander-account-font,inherit);font-size:var(--homelander-account-font-size,14px);' +
    'color:var(--homelander-account-text,inherit)}' +
    ':host([hidden]){display:none}' +
    'a,select{font:inherit;color:inherit;border-radius:var(--homelander-account-radius,999px);white-space:nowrap}' +
    'a{display:inline-block;text-decoration:none;padding:6px 14px;line-height:1.3;' +
    'border:1px solid var(--homelander-account-border,currentColor)}' +
    'a.primary{background:var(--homelander-account-accent,#1c7ed6);color:var(--homelander-account-accent-text,#fff);' +
    'border-color:var(--homelander-account-accent,#1c7ed6)}' +
    'a:hover{opacity:.85}a:focus-visible,select:focus-visible{outline:2px solid var(--homelander-account-accent,#1c7ed6);outline-offset:2px}' +
    'select{background:transparent;padding:5px 8px;border:1px solid var(--homelander-account-border,currentColor);cursor:pointer}' +
    'option{color:#000}';

  function link(text, href, primary, part) {
    var a = document.createElement('a');
    a.href = href;
    a.target = '_top';
    a.textContent = text;
    a.setAttribute('part', part);
    if (primary) a.className = 'primary';
    return a;
  }

  function draw(el) {
    var root = el.shadowRoot || el.attachShadow({ mode: 'open' });
    var style = document.createElement('style');
    style.textContent = css;
    var nodes = [style];
    var acc = account;
    if (acc) {
      var l = acc.labels || {};
      if (acc.signedIn) {
        nodes.push(link(l.cabinet, '/my', true, 'cabinet'));
        if (acc.admin) nodes.push(link(l.admin, '/admin', false, 'admin'));
      } else {
        nodes.push(link(l.register, '/register', false, 'register'));
        nodes.push(link(l.login, '/login', true, 'login'));
      }
      var langs = acc.languages || [];
      if (langs.length > 1) {
        var sel = document.createElement('select');
        sel.setAttribute('part', 'language');
        sel.setAttribute('aria-label', l.language || 'Language');
        for (var i = 0; i < langs.length; i++) {
          var o = document.createElement('option');
          o.value = langs[i].code;
          o.textContent = langs[i].name;
          o.selected = langs[i].code === acc.lang;
          sel.appendChild(o);
        }
        sel.addEventListener('change', function (e) {
          if (port) port.postMessage({ type: 'homelander:set-lang', lang: e.target.value });
        });
        nodes.push(sel);
      }
    }
    root.replaceChildren.apply(root, nodes);
    el.toggleAttribute('data-ready', Boolean(acc));
  }

  function drawAll() {
    var list = document.querySelectorAll('homelander-account');
    for (var i = 0; i < list.length; i++) draw(list[i]);
  }

  if (window.customElements && !customElements.get('homelander-account')) {
    customElements.define(
      'homelander-account',
      class extends HTMLElement {
        connectedCallback() {
          draw(this);
        }
      },
    );
  }

  if (!nonce || parent === window || typeof MessageChannel !== 'function') return;
  function ready() {
    var ch = new MessageChannel();
    port = ch.port1;
    ch.port1.onmessage = function (e) {
      var d = e.data;
      if (!d) return;
      if (d.type === 'homelander:account') {
        account = d;
        drawAll();
        return;
      }
      if (d.type !== 'homelander:data') return;
      window.homelanderData = d;
      window.dispatchEvent(new MessageEvent('message', { data: d, source: parent }));
    };
    parent.postMessage({ type: 'homelander:ready', nonce: nonce }, '*', [ch.port2]);
  }
  // After this document's load event and a task more: the header drops its
  // port on every load of the frame and accepts only a ready that comes
  // after it, so the ready must never overtake the frame's load event.
  function later() { setTimeout(ready, 0); }
  if (document.readyState === 'complete') later();
  else window.addEventListener('load', later);
})();
