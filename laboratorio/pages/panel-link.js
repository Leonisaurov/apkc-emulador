// Separate direct URLs still provide links. The enclosing workspace already has them.
if (window.parent !== window && new URLSearchParams(location.search).get('panel') === '1') {
  for (const link of document.querySelectorAll('[data-pages-nav]')) link.hidden = true;
  document.documentElement.classList.add('pages-panel');
}
