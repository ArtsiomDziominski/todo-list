// Список всех задач с фильтрами и сортировкой по дедлайну. Он же — архив
// (фильтр статуса «Завершённые»).

import { h } from '../dom.js';
import { state, setUI, setListFilter } from '../state.js';
import { byDeadline, isDueSoon, isOverdue, scopedTasks, taskProgress } from '../model.js';
import { deadlineBadge, emptyState, labelChip, progressBar, projectName, statusPill } from '../components.js';
import { formatStamp } from '../dates.js';

const STATUS_FILTERS = [
  { value: 'active', label: 'Активные' },
  { value: 'todo', label: 'Не начатые' },
  { value: 'in_progress', label: 'В работе' },
  { value: 'done', label: 'Завершённые' },
  { value: 'all', label: 'Все, включая завершённые' },
];

function matchStatus(t, s) {
  if (s === 'all') return true;
  if (s === 'active') return t.status !== 'done';
  return t.status === s;
}

function matchLabel(t, id) {
  if (id === 'all') return true;
  return t.labelId === id;
}

const select = (value, options, onchange, label) => h('label', { class: 'filter' },
  h('span', { class: 'filter-label' }, label),
  h('select', { onchange: (e) => onchange(e.target.value) },
    options.map((o) => h('option', { value: o.value, selected: o.value === value }, o.label))));

export function renderList() {
  const f = state.ui.list;
  const archive = f.status === 'done';
  const dir = f.sortDir === 'desc' ? -1 : 1;
  const tasks = scopedTasks()
    .filter((t) => matchStatus(t, f.status) && matchLabel(t, f.labelId) && (!f.overdueOnly || isOverdue(t)))
    .sort(byDeadline(dir));

  const filters = h('div', { class: 'filters' },
    select(state.ui.projectId, [{ value: '', label: 'Все проекты' }, ...state.data.projects.map((p) => ({ value: p.id, label: p.name }))],
      (v) => setUI({ projectId: v }), 'Проект'),
    select(f.status, STATUS_FILTERS, (v) => setListFilter({ status: v }), 'Статус'),
    select(f.labelId, [
      { value: 'all', label: 'Все метки' },
      ...state.data.labels.map((t) => ({ value: t.id, label: t.name + (t.archived ? ' (архив)' : '') })),
    ], (v) => setListFilter({ labelId: v }), 'Метка'),
    h('label', { class: `toggle${f.overdueOnly ? ' on-danger' : ''}` },
      h('input', { type: 'checkbox', checked: f.overdueOnly, onchange: (e) => setListFilter({ overdueOnly: e.target.checked }) }),
      'Только просроченные'),
    h('button', {
      class: 'btn sort-btn',
      title: 'Сортировка по дедлайну; задачи без дедлайна всегда в конце',
      onclick: () => setListFilter({ sortDir: f.sortDir === 'desc' ? 'asc' : 'desc' }),
    }, `Дедлайн ${dir === 1 ? '↑ сначала ближайшие' : '↓ сначала дальние'}`),
  );

  const row = (t) => h('button', {
    class: ['row', isOverdue(t) && 'overdue', isDueSoon(t) && 'soon', t.status === 'done' && 'done', state.ui.openTaskId === t.id && 'selected'].filter(Boolean).join(' '),
    onclick: () => setUI({ openTaskId: t.id }),
  },
  h('span', { class: 'row-main' },
    h('span', { class: 'row-title' }, t.title),
    h('span', { class: 'row-sub' }, labelChip(t), projectName(t))),
  h('span', { class: 'row-status' }, statusPill(t)),
  h('span', { class: 'row-progress' }, progressBar(taskProgress(t), { size: 'sm' })),
  h('span', { class: 'row-deadline' }, archive ? h('span', { class: 'muted small' }, `завершена ${formatStamp(t.completedAt)}`) : deadlineBadge(t, { empty: true })));

  return [
    h('div', { class: 'view-head' }, h('h1', null, archive ? 'Архив' : 'Список'), h('span', { class: 'muted' }, `${tasks.length} шт.`)),
    filters,
    tasks.length
      ? h('div', { class: 'rows', dataset: { scroll: 'list' } },
        h('div', { class: 'row row-head' },
          h('span', null, 'Задача'), h('span', null, 'Статус / стадия'), h('span', null, 'Прогресс'), h('span', null, archive ? 'Завершена' : 'Дедлайн')),
        tasks.map(row))
      : emptyState('Ничего не найдено', f.overdueOnly ? 'Просроченных задач нет.' : 'Попробуйте изменить фильтры.'),
  ];
}
