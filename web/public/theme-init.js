(function () {
  try {
    if (localStorage.getItem('singgate_theme') === 'dark') {
      document.documentElement.dataset.theme = 'dark';
    } else {
      localStorage.setItem('singgate_theme', 'default');
    }
    if (localStorage.getItem('singgate_lang') === 'en') {
      document.documentElement.lang = 'en';
    }
  } catch (_) {}
})();
