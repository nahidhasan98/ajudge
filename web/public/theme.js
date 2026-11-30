// Runs before the first paint so the saved theme shows without a flash.
try {
  if (localStorage.getItem('aj-theme') === 'light') document.documentElement.className = 'aj-light'
} catch (e) {}
