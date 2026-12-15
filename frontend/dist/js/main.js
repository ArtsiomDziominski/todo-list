// Точка входа: собирает Bento-сетку из модулей-видов и перерисовывает её
// при каждом изменении состояния.

import { ready, errorText } from './api.js';
import { state, setRenderer, reload, render, setUI } from './state.js';
import { h, dialogOpen } from './dom.js';
import { todayISO } from './dates.js';
import { createTask } from './flows.js';
import { renderNav } from './views/nav.js';
import { renderStats } from './views/stats.js';
import { renderBoard } from './views/board.js';
import { renderList } from './views/list.js';
import { renderManage } from './views/manage.js';
import { renderSettings } from './views/settings.js';
import { startUpdateChecks } from './updates.js';
import { startLinks } from './links.js';
import { renderTaskPanel } from './views/task.js';

const root = document.getElementById('app');

// перерисовка пересоздаёт DOM — сохраняем прокрутку помеченных контейнеров
function saveScroll() {
  return [...root.querySelectorAll('[data-scroll]')].map((el) => [el.dataset.scroll, el.scrollTop, el.scrollLeft]);
}
function restoreScroll(saved) {
  for (const [key, top, left] of saved) {
    const el = root.querySelector(`[data-scroll="${CSS.escape(key)}"]`);
    if (el) { el.scrollTop = top; el.scrollLeft = left; }
  }
}

function mainView() {
  switch (state.ui.view) {
    case 'list': return renderList();
    case 'manage': return renderManage();
    case 'settings': return renderSettings();
    default: return renderBoard();
  }
}

function applyTheme() {
  const t = state.ui.theme;
  if (t && t !== 'system') document.documentElement.dataset.theme = t;
  else delete document.documentElement.dataset.theme;
}

// поле с data-keep переживает перерисовку: возвращаем фокус и курсор
function saveFocus() {
  const el = document.activeElement;
  return el?.dataset?.keep ? { key: el.dataset.keep, start: el.selectionStart, end: el.selectionEnd } : null;
}
function restoreFocus(f) {
  const el = f && root.querySelector(`[data-keep="${f.key}"]`);
  if (!el) return;
  el.focus();
  try { el.setSelectionRange(f.start, f.end); } catch { /* не текстовое поле */ }
}

function renderApp() {
  applyTheme();
  const focus = saveFocus();
  const scroll = saveScroll();
  const manage = state.ui.view === 'manage' || state.ui.view === 'settings';
  const panel = manage ? null : renderTaskPanel();
  root.className = `bento view-${state.ui.view}${panel ? ' with-panel' : ''}`;
  root.replaceChildren(...[
    renderNav(),
    manage ? null : renderStats(),
    h('main', { class: 'tile main-tile' }, mainView()),
    panel,
  ].filter(Boolean));
  restoreScroll(scroll);
  restoreFocus(focus);
}

document.addEventListener('keydown', (e) => {
  if (dialogOpen()) return;
  if (e.key === 'Escape' && state.ui.openTaskId) setUI({ openTaskId: null });
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') {
    e.preventDefault();
    const s = document.getElementById('search');
    s?.focus();
    s?.select();
  }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'n') {
    e.preventDefault();
    createTask();
  }
});

// после полуночи «сегодня/завтра/просрочено» должны пересчитаться
let day = todayISO();
setInterval(() => {
  if (todayISO() !== day) { day = todayISO(); render(); }
}, 60_000);

applyTheme(); // до загрузки данных, чтобы не мигала светлая тема

(async () => {
  try {
    await ready();
    setRenderer(renderApp);
    await reload();
    startLinks(); // ссылки todo-list:// и правки из чата
    startUpdateChecks(); // не ждём: сеть может быть медленной
  } catch (e) {
    root.replaceChildren(h('div', { class: 'tile boot error' }, errorText(e)));
  }
})();
