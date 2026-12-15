// Перетаскивание карточек на pointer events: одинаково работает в WebView2
// и в обычном браузере (HTML5 drag & drop в WebView бывает капризным).
//
// makeDraggable(cardEl, id) — карточку можно тянуть;
// колонка-приёмник помечается атрибутом data-drop="<ключ>";
// setDropHandler(fn) — fn(id, ключ) вызывается при отпускании над колонкой.

const THRESHOLD = 6; // px — меньше считаем обычным кликом
const EDGE = 70; // px от края доски, где включается автопрокрутка

let drag = null;
let onDrop = () => {};
let suppressClick = false;

export const setDropHandler = (fn) => { onDrop = fn; };

export function makeDraggable(el, id) {
  el.addEventListener('pointerdown', (e) => {
    if (e.button !== 0 || e.target.closest('button, input, select, textarea')) return;
    drag = { id, el, x0: e.clientX, y0: e.clientY, active: false, ghost: null, over: null, pointerId: e.pointerId };
  });
}

function begin(e) {
  const rect = drag.el.getBoundingClientRect();
  drag.dx = drag.x0 - rect.left;
  drag.dy = drag.y0 - rect.top;
  drag.ghost = drag.el.cloneNode(true);
  drag.ghost.classList.add('drag-ghost');
  drag.ghost.style.width = `${rect.width}px`;
  document.body.append(drag.ghost);
  drag.el.classList.add('dragging');
  document.body.classList.add('is-dragging');
  drag.active = true;
  try { drag.el.setPointerCapture(e.pointerId); } catch { /* не критично */ }
}

function setOver(target) {
  if (target === drag.over) return;
  drag.over?.classList.remove('drag-over');
  drag.over = target;
  target?.classList.add('drag-over');
}

function autoscroll(e) {
  const board = drag.el.closest('.board');
  if (!board) return;
  const r = board.getBoundingClientRect();
  if (e.clientX < r.left + EDGE) board.scrollLeft -= 18;
  else if (e.clientX > r.right - EDGE) board.scrollLeft += 18;
}

function finish(commit) {
  const d = drag;
  drag = null;
  if (!d?.active) return;
  d.ghost.remove();
  d.el.classList.remove('dragging');
  document.body.classList.remove('is-dragging');
  d.over?.classList.remove('drag-over');
  suppressClick = true; // клик после перетаскивания не должен открывать карточку
  setTimeout(() => { suppressClick = false; }, 0);
  const key = d.over?.dataset.drop;
  if (commit && key) onDrop(d.id, key);
}

document.addEventListener('pointermove', (e) => {
  if (!drag) return;
  if (!drag.active) {
    if (Math.hypot(e.clientX - drag.x0, e.clientY - drag.y0) < THRESHOLD) return;
    begin(e);
  }
  e.preventDefault();
  drag.ghost.style.transform = `translate(${e.clientX - drag.dx}px, ${e.clientY - drag.dy}px) rotate(2deg)`;
  setOver(document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-drop]') ?? null);
  autoscroll(e);
});

document.addEventListener('pointerup', () => finish(true));
document.addEventListener('pointercancel', () => finish(false));
document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && drag?.active) { e.stopPropagation(); finish(false); } }, true);
document.addEventListener('click', (e) => {
  if (suppressClick) { e.stopPropagation(); e.preventDefault(); suppressClick = false; }
}, true);

export const isDragging = () => !!drag?.active;
