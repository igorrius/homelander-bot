(function () {
  // Injected by Homelander into every site page: a link to another page of the
  // site asks the shell to switch the frame to it, so the window keeps the
  // shell (no reload of the whole app) and the current page stays on screen
  // until the next one is ready. In a draft preview it also keeps the visitor
  // in the draft instead of leaving for the live site.
  //
  // The frame itself may show only our own pages, so a link that would load
  // anything else into it (a phone number, an e-mail address, another site)
  // without a target would end on a browser error page. Such a link is sent
  // where it can work: an app link (tel:, mailto:, sms:, geo:, …) to the whole
  // window, which hands it to the phone's app and stays where it is, and a link
  // to another site to a new tab.
  // The app's own pages (the cabinet, the panel, signing in) are asked for the
  // same way where the shell takes them (it names the frame so): loading the
  // whole app again for them would break the phone's back button.
  var pages = __PAGES__;
  // The installed app on a phone has one window: there a link to a file or a page of our own address that asks
  // for a new tab opens in that window, so the phone's back button returns to this page.
  var names = window.name.split(' ');
  var oneWindow = names.indexOf('homelander:one-window') >= 0;
  var app = names.indexOf('homelander:app') >= 0 ? /^\/(my|admin|login|register|p|projects)(\/|$)/ : null;
  var blocked = /^(javascript|data|blob|file|filesystem|about|vbscript):$/;
  function targetOf(a) {
    var t = a.getAttribute('target');
    if (t === null) {
      var base = document.querySelector('base[target]');
      t = base ? base.getAttribute('target') : '';
    }
    return (t || '').toLowerCase();
  }
  function retarget(a, target) {
    var had = a.hasAttribute('target');
    var old = a.getAttribute('target');
    a.setAttribute('target', target);
    if (target === '_blank' && !/\bnoopener\b/i.test(a.getAttribute('rel') || '')) {
      var rel = a.getAttribute('rel');
      a.setAttribute('rel', (rel ? rel + ' ' : '') + 'noopener');
      setTimeout(function () { if (rel === null) a.removeAttribute('rel'); else a.setAttribute('rel', rel); }, 0);
    }
    // Put the page's own target back once the browser has followed the link.
    setTimeout(function () { if (had) a.setAttribute('target', old); else a.removeAttribute('target'); }, 0);
  }
  document.addEventListener('click', function (e) {
    if (e.defaultPrevented || e.button !== 0) return;
    // The first of the path, not the target: a link may be inside <homelander-account>.
    var from = e.composedPath ? e.composedPath()[0] : e.target;
    var a = from && from.closest ? from.closest('a[href]') : null;
    if (!a) return;
    var url;
    try { url = new URL(a.getAttribute('href'), location.href); } catch (_) { return; }
    var target = targetOf(a);
    var inFrame = target === '' || target === '_self';
    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      // A modifier key changes nothing for an app link, so it is handled the same.
      if (inFrame && !blocked.test(url.protocol) && !a.hasAttribute('download')) retarget(a, '_top');
      return;
    }
    if (url.origin !== location.origin) {
      if (inFrame) retarget(a, '_blank');
      return;
    }
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var path = url.pathname.length > 1 ? url.pathname.replace(/\/+$/, '') : url.pathname;
    if (pages.indexOf(path) < 0) {
      if (a.hasAttribute('download')) return;
      if (target === '_blank') {
        if (oneWindow) retarget(a, '_top');
        return;
      }
      if (!app || !app.test(path)) return;
      path += url.search + url.hash;
    }
    e.preventDefault();
    parent.postMessage({ type: 'homelander:navigate', path: path }, '*');
  }, true);
})();
