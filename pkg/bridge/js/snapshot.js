// Lists the visible interactive elements of the page for Foxbridge.getSnapshot.
// Leaves nothing behind in the page (no globals, no attributes) so pages
// cannot detect it. Evaluated as an expression: must stay a single IIFE.
(() => {
  const sel = 'a[href],button,input,select,textarea,summary,[role=button],[role=link],[role=checkbox],[role=radio],[role=tab],[role=menuitem],[role=option],[role=combobox],[role=textbox],[role=switch],[onclick],[contenteditable=""],[contenteditable=true],[tabindex]:not([tabindex="-1"])';
  const path = el => {
    const parts = [];
    for (let e = el; e && e !== document.documentElement; e = e.parentElement) {
      let i = 1;
      for (let s = e.previousElementSibling; s; s = s.previousElementSibling) if (s.localName === e.localName) i++;
      parts.unshift(CSS.escape(e.localName) + ':nth-of-type(' + i + ')');
    }
    return 'html>' + parts.join('>');
  };
  const elements = [];
  for (const el of document.querySelectorAll(sel)) {
    if (elements.length >= 500) break;
    const r = el.getBoundingClientRect();
    if (r.width < 1 || r.height < 1 || el.disabled) continue;
    const cs = getComputedStyle(el);
    if (cs.visibility === 'hidden' || cs.display === 'none') continue;
    const value = el.type === 'password' ? '' : el.value;
    const name = String(el.getAttribute('aria-label') || el.innerText || el.placeholder || value || el.title || el.alt || el.name || '')
      .trim().replace(/\s+/g, ' ').slice(0, 100);
    elements.push({tag: el.localName, role: el.getAttribute('role') || '', type: el.getAttribute('type') || '', name,
      x: Math.round(r.x), y: Math.round(r.y), width: Math.round(r.width), height: Math.round(r.height), path: path(el)});
  }
  return {url: location.href, title: document.title, viewport: {width: innerWidth, height: innerHeight},
    scrollX: Math.round(scrollX), scrollY: Math.round(scrollY), elements};
})()
