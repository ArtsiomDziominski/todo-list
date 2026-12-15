// Доска: дорожка = проект + метка. Колонки дорожки — стадии метки
// (или статусы, если у метки нет стадий). Карточки переносятся мышью.

import { h, toast } from '../dom.js';
import { state, setUI, run } from '../state.js';
import { api } from '../api.js';
import { byDeadline, getTask, isDueSoon, isOverdue, hasStages, progressOf, scopedTasks, taskProgress } from '../model.js';
import { deadlineBadge, emptyState, labelChip, progressBar, projectName } from '../components.js';
import { completeTask, createTask, moveToStage, reopenTask, resetTask } from '../flows.js';
import { makeDraggable, setDropHandler } from '../drag.js';
import { copyProjectLink } from '../links.js';

// ---------- раскладка по колонкам ----------

function stageColumns(label, tasks) {
  const cols = [
    { key: 'todo', title: 'Не начата', tasks: [] },
    ...label.stages.map((st, i) => ({ key: `stage:${st.id}`, title: st.name, num: i + 1, tasks: [] })),
  ];
  const orphan = {
    key: 'orphan', title: 'Вне стадий метки', tasks: [], noDrop: true,
    hint: 'Задачи на стадии, которую убрали из метки, и задачи без стадий в работе',
  };
  const done = { key: 'done', title: 'Готово', tasks: [] };
  const byKey = Object.fromEntries(cols.map((c) => [c.key, c]));

  for (const t of tasks) {
    if (t.status === 'todo') byKey.todo.tasks.push(t);
    else if (t.status === 'done') done.tasks.push(t);
    else (byKey[`stage:${t.stages[t.currentStage]?.sourceId}`] ?? orphan).tasks.push(t);
  }
  return [...cols, ...(orphan.tasks.length ? [orphan] : []), done];
}

function statusColumns(tasks) {
  const cols = [
    { key: 'todo', title: 'Не начата', tasks: [] },
    { key: 'in_progress', title: 'В работе', tasks: [] },
    { key: 'done', title: 'Готово', tasks: [] },
  ];
  for (const t of tasks) cols.find((c) => c.key === t.status).tasks.push(t);
  return cols;
}

// ---------- перенос ----------

const laneOf = (t) => `${t.projectId}:${t.labelId}`;

// ключ приёмника: "<дорожка>|<колонка>"
async function drop(taskId, dropKey) {
  const t = getTask(taskId);
  if (!t) return;
  const [lane, colKey] = dropKey.split('|');
  if (lane !== laneOf(t)) {
    toast('Карточку можно переносить только внутри своей дорожки (свой проект и метка)', 'error');
    return;
  }
  if (colKey === 'done') {
    if (t.status !== 'done') await completeTask(t);
    return;
  }
  if (colKey === 'todo') {
    if (t.status !== 'todo') await resetTask(t);
    return;
  }
  if (colKey === 'in_progress') {
    if (t.status === 'todo') await run(() => api.StartTask(t.id));
    else if (t.status === 'done') await reopenTask(t);
    return;
  }
  if (colKey.startsWith('stage:')) {
    const index = t.stages.findIndex((s) => s.sourceId === colKey.slice(6));
    if (index < 0) {
      toast('В этой задаче нет такой стадии: она создана до изменения метки', 'error');
      return;
    }
    await moveToStage(t, index);
  }
}
setDropHandler(drop);

// ---------- отрисовка ----------

function card(t, showProject) {
  const p = taskProgress(t);
  const stage = hasStages(t) && t.status === 'in_progress' ? t.stages[t.currentStage] : null;
  const cls = ['card', isOverdue(t) && 'overdue', isDueSoon(t) && 'soon', t.status === 'done' && 'done', state.ui.openTaskId === t.id && 'selected']
    .filter(Boolean).join(' ');
  const el = h('div', {
    class: cls,
    dataset: { id: t.id },
    tabindex: 0,
    title: 'Нажмите, чтобы открыть; перетащите, чтобы сменить стадию',
    onclick: () => setUI({ openTaskId: t.id }),
    onkeydown: (e) => { if (e.key === 'Enter') setUI({ openTaskId: t.id }); },
  },
  h('div', { class: 'card-title' }, t.title),
  showProject && h('div', { class: 'card-project' }, projectName(t)),
  h('div', { class: 'card-meta' }, deadlineBadge(t)),
  stage
    ? h('div', { class: 'card-progress' },
      h('span', { class: 'card-progress-label' }, 'Стадия'), progressBar(progressOf(stage.items), { size: 'sm' }),
      h('span', { class: 'card-progress-label' }, 'Всего'), progressBar(p, { size: 'sm' }))
    : p.total ? h('div', { class: 'card-progress' }, h('span', { class: 'card-progress-label' }, hasStages(t) ? 'Всего' : 'Чек-лист'), progressBar(p, { size: 'sm' })) : null,
  );
  makeDraggable(el, t.id);
  return el;
}

function column(lane, col, { showDone, showProject }) {
  const hiddenDone = col.key === 'done' && !showDone;
  const tasks = hiddenDone ? [] : [...col.tasks].sort(col.key === 'done'
    ? (a, b) => Date.parse(b.completedAt) - Date.parse(a.completedAt)
    : byDeadline(1));

  return h('section', {
    class: `col${col.noDrop ? ' no-drop' : ''} col-${col.key.split(':')[0]}`,
    dataset: col.noDrop ? undefined : { drop: `${lane}|${col.key}` },
  },
  h('header', { class: 'col-head', title: col.hint ?? '' },
    col.num ? h('span', { class: 'col-num' }, col.num) : null,
    h('span', { class: 'col-title' }, col.title),
    h('span', { class: 'count' }, col.tasks.length)),
  h('div', { class: 'col-body' },
    tasks.map((t) => card(t, showProject)),
    hiddenDone && col.tasks.length
      ? h('button', { class: 'link-btn', onclick: () => setUI({ showDoneOnBoard: true }) }, `Показать завершённые (${col.tasks.length})`)
      : null,
    !tasks.length && !(hiddenDone && col.tasks.length) ? h('div', { class: 'col-empty' }, col.key === 'done' ? 'Перетащите сюда, чтобы завершить' : '—') : null,
  ));
}

// Одна доска, дорожки по проектам: внутри проекта — по дорожке на каждую
// метку, с которой есть задачи.
function lanes(tasks) {
  const out = [];
  for (const p of state.data.projects) {
    for (const label of state.data.labels) {
      const own = tasks.filter((t) => t.projectId === p.id && t.labelId === label.id);
      if (!own.length) continue;
      out.push({
        key: `${p.id}:${label.id}`, project: p, label, tasks: own,
        cols: label.stages.length ? stageColumns(label, own) : statusColumns(own),
      });
    }
  }
  return out;
}

function lane(l, opts) {
  const active = l.tasks.filter((t) => t.status !== 'done').length;
  return h('section', { class: 'lane', style: { '--label': l.label.color } },
    h('header', { class: 'lane-head' },
      h('h2', null, l.project.name),
      h('button', { class: 'icon-btn', title: 'Копировать ссылку на проект для чата', onclick: () => copyProjectLink(l.project) }, '🔗'),
      labelChip(l.label),
      h('span', { class: 'muted small' }, `активных: ${active}`),
      h('span', { class: 'spacer' }),
      !l.label.archived && h('button', { class: 'link-btn', onclick: () => createTask({ labelId: l.label.id, projectId: l.project.id }) }, '+ задача')),
    h('div', { class: 'board', dataset: { scroll: `lane-${l.key}` } }, l.cols.map((c) => column(l.key, c, opts))));
}
export function renderBoard() {
  const { showDoneOnBoard, projectId } = state.ui;
  const all = lanes(scopedTasks());

  return [
    h('div', { class: 'view-head' },
      h('h1', null, 'Доска'),
      h('label', { class: 'toggle' },
        h('input', { type: 'checkbox', checked: showDoneOnBoard, onchange: (e) => setUI({ showDoneOnBoard: e.target.checked }) }),
        'Показывать завершённые')),
    all.length
      ? h('div', { class: 'lanes', dataset: { scroll: 'lanes' } }, all.map((l) => lane(l, { showDone: showDoneOnBoard, showProject: false })))
      : emptyState(
        'Здесь пока пусто',
        projectId ? 'В этом проекте ещё нет задач.' : 'Создайте первую задачу — выберите метку или заведите новую.',
        h('button', { class: 'btn primary', onclick: () => createTask() }, '+ Новая задача'),
      ),
  ];
}
