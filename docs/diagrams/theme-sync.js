// Follow the docs site's dark/light theme while embedded in an iframe.
// build-all.py appends this to every diagram page. The archify.html shortcode
// posts {type: 'archify-theme', theme: 'light' | 'dark'} to the frame on load
// and whenever the site theme changes. Standalone (not framed) it does nothing,
// so the page keeps Archify's own toggle and stored preference.
(function () {
  if (window.parent === window) return;
  var KEY = 'archify-theme';
  window.addEventListener('message', function (event) {
    var data = event.data;
    if (event.source !== window.parent || event.origin !== window.location.origin) return;
    if (!data || data.type !== 'archify-theme') return;
    if (data.theme !== 'light' && data.theme !== 'dark') return;
    var html = document.documentElement;
    var button = document.getElementById('btn-theme');
    if (!button || html.getAttribute('data-theme') === data.theme) return;
    // Archify's own toggle keeps the label and aria-pressed state consistent.
    // It persists the choice, so restore the reader's stored preference: the
    // site theme must not leak into the standalone page.
    var stored = null;
    try { stored = localStorage.getItem(KEY); } catch (_) {}
    button.click();
    try {
      if (stored === null) localStorage.removeItem(KEY);
      else localStorage.setItem(KEY, stored);
    } catch (_) {}
  });
})();
