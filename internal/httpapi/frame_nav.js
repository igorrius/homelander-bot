(function () {
  // Injected by Homelander into every site page: a link to another page of the
  // site asks the shell to switch the frame to it, so the window keeps the
  // shell (no reload of the whole app) and the current page stays on screen
  // until the next one is ready. In a draft preview it also keeps the visitor
  // in the draft instead of leaving for the live site.
  var pages = __PAGES__;
  document.addEventListener('click', function (e) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
    if (!a) return;
    var url;
    try { url = new URL(a.getAttribute('href'), location.href); } catch (_) { return; }
    if (url.origin !== location.origin) return;
    var path = url.pathname.length > 1 ? url.pathname.replace(/\/+$/, '') : url.pathname;
    if (pages.indexOf(path) < 0) return;
    e.preventDefault();
    parent.postMessage({ type: 'homelander:navigate', path: path }, '*');
  }, true);
})();
