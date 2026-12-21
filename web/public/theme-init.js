// Loaded synchronously in <head> before first paint to prevent light/dark flash.
// External script file keeps strict CSP (`script-src 'self'`) with zero inline script hashes.
(function () {
  try {
    var theme = localStorage.getItem('singgate_theme');
    if (theme === 'dark' || theme === 'liquid') {
      document.documentElement.dataset.theme = theme;
    }
    var lang = localStorage.getItem('singgate_lang');
    if (lang === 'en') {
      document.documentElement.lang = 'en';
    }
  } catch (e) {}
})();
