/* The landing page: light or dark theme (remembered), and screenshots that follow it. */
(function () {
  'use strict';
  var root = document.documentElement;
  function shots() {
    var theme = root.getAttribute('data-theme') === 'dark' ? 'dark' : 'light';
    document.querySelectorAll('img[data-shot]').forEach(function (img) {
      var src = img.getAttribute('src').replace(/-(light|dark)\.webp$/, '-' + theme + '.webp');
      if (img.getAttribute('src') !== src) img.setAttribute('src', src);
    });
  }
  function apply(theme) {
    root.setAttribute('data-theme', theme);
    try { localStorage.setItem('hl-landing-theme', theme); } catch (e) {}
    shots();
  }
  shots();
  var btn = document.getElementById('theme-toggle');
  if (btn) btn.addEventListener('click', function () {
    apply(root.getAttribute('data-theme') === 'dark' ? 'light' : 'dark');
  });
  try {
    matchMedia('(prefers-color-scheme: dark)').addEventListener('change', function (e) {
      if (!localStorage.getItem('hl-landing-theme')) { root.setAttribute('data-theme', e.matches ? 'dark' : 'light'); shots(); }
    });
  } catch (e) {}
})();
