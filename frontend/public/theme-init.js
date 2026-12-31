/*
 * Theme and language bootstrap. This file is loaded as an external classic
 * script before the app modules so the first paint already has the right
 * theme and document language. It only reads local preferences; no session or
 * credential data is stored here.
 */
(function () {
  try {
    var root = document.documentElement;
    var storedTheme = localStorage.getItem('dunlin.theme');
    var mode =
      storedTheme === 'light' || storedTheme === 'dark' || storedTheme === 'system'
        ? storedTheme
        : 'system';
    var resolved =
      mode === 'system'
        ? window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches
          ? 'light'
          : 'dark'
        : mode;
    root.setAttribute('data-theme', resolved);

    var storedLang = localStorage.getItem('dunlin.lang');
    var lang =
      storedLang === 'zh' || storedLang === 'en'
        ? storedLang
        : (navigator.language || 'en').toLowerCase().indexOf('zh') === 0
          ? 'zh'
          : 'en';
    root.setAttribute('lang', lang);
  } catch (error) {
    /* Preferences are best-effort; the server-rendered defaults still work. */
  }
})();
