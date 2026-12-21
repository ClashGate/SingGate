// Loaded synchronously in <head> before first paint to prevent light/dark flash.
// External script file keeps strict CSP (`script-src 'self'`) with zero inline script hashes.
(function () {
  try {
    var theme = localStorage.getItem('singboxgate_theme');
    if (theme === 'dark') {
      document.documentElement.dataset.theme = 'dark';
    }
    var lang = localStorage.getItem('singboxgate_lang');
    if (lang === 'en') {
      document.documentElement.lang = 'en';
    }
  } catch (e) {}
})();
