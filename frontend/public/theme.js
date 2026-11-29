// Applies the saved dark theme before the first paint. A file, not an inline
// script, so the Content-Security-Policy can forbid inline scripts.
try {
  if (localStorage.getItem('theme') === 'dark') document.documentElement.classList.add('dark')
} catch (e) {}
