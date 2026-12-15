// Ссылки todo-list://task/<id> и todo-list://project/<id>: копирование для
// чата и открытие (клик по ссылке в чате → окно трекера на нужной задаче).
// Плюс подхват правок, сделанных из чата через MCP.

import { api, errorText } from './api.js';
import { toast, dialogOpen } from './dom.js';
import { state, setUI, reload } from './state.js';
import { getProject, getTask } from './model.js';

const SCHEME = 'todo-list://';

export const taskLink = (t) => `${SCHEME}task/${t.id}`;
export const projectLink = (p) => `${SCHEME}project/${p.id}`;

async function copy(text, what) {
  try {
    await api.CopyText(text);
    toast(`Ссылка на ${what} скопирована — вставьте её в чат`, 'success');
  } catch (e) {
    toast(errorText(e), 'error');
  }
}

export const copyTaskLink = (t) => copy(`«${t.title}» — ${taskLink(t)}`, 'задачу');
export const copyProjectLink = (p) => copy(`Проект «${p.name}» — ${projectLink(p)}`, 'проект');

const awayFromBoard = () => (['manage', 'settings'].includes(state.ui.view) ? { view: 'board' } : {});

let lastLink = { link: '', at: 0 };

export async function openLink(link) {
  // одно и то же событие может прийти дважды (запуск + передача из второго окна)
  if (link === lastLink.link && Date.now() - lastLink.at < 1000) return;
  lastLink = { link, at: Date.now() };
  const m = /^todo-list:\/\/(task|project)\/([0-9a-z]+)/i.exec(String(link).trim());
  if (!m) return toast(`Непонятная ссылка: ${link}`, 'error');
  await reload(); // ссылка могла прийти из чата сразу после правки
  const [, kind, id] = m;
  if (kind === 'task') {
    const t = getTask(id);
    if (!t) return toast('Задача по ссылке не найдена — возможно, её удалили', 'error');
    setUI({ ...awayFromBoard(), openTaskId: t.id, search: '' });
  } else {
    const p = getProject(id);
    if (!p) return toast('Проект по ссылке не найден — возможно, его удалили', 'error');
    setUI({ ...awayFromBoard(), projectId: p.id, openTaskId: null, search: '' });
    toast(`Проект «${p.name}»`);
  }
}

// ---------- правки из чата ----------

// Пока вы печатаете в поле или открыт диалог, перерисовка стёрла бы ввод —
// откладываем перечитывание до момента, когда это безопасно.
let pending = false;

const busy = () => {
  if (dialogOpen()) return true;
  const el = document.activeElement;
  return !!el && el.matches('textarea, input:not([type=checkbox]):not([type=search]):not([type=radio]), select');
};

async function reloadWhenIdle() {
  if (busy()) {
    pending = true;
    return;
  }
  pending = false;
  try { await reload(); } catch { /* следующее событие попробует снова */ }
}

setInterval(() => { if (pending) reloadWhenIdle(); }, 700);

export async function startLinks() {
  const rt = window.runtime;
  if (rt?.EventsOn) {
    rt.EventsOn('data-changed', reloadWhenIdle);
    rt.EventsOn('open-link', openLink);
  }
  const first = await api.TakeLink().catch(() => '');
  if (first) openLink(first);
}
