// Scrolls the element at a CSS path into view and returns its centre, or null.
// The call argument is a placeholder that agent.go replaces with the JSON-encoded path.
((path) => {
  const el = document.querySelector(path);
  if (!el) return null;
  el.scrollIntoView({block: 'center', inline: 'center', behavior: 'instant'});
  const r = el.getBoundingClientRect();
  return {x: r.x + r.width / 2, y: r.y + r.height / 2};
})(__PATH__)
