// Верхний ряд плиток-сводок (Bento). Клик по плитке ведёт к нужным задачам.

import { h } from '../dom.js';
import { state, setUI } from '../state.js';
import { byDeadline, isDueSoon, isOverdue, scopedTasks } from '../model.js';
import { deadlineBadge, projectName } from '../components.js';
import { formatWeekday } from '../dates.js';

function openList(patch) {
  setUI({ view: 'list', list: { ...state.ui.list, status: 'active', ...patch } });
}

export function renderStats() {
  const active = scopedTasks().filter((t) => t.status !== 'done');
  const inProgress = active.filter((t) => t.status === 'in_progress').length;
  const todo = active.length - inProgress;
  const overdue = active.filter(isOverdue);
  const soon = active.filter(isDueSoon);
  const upcoming = active.filter((t) => t.deadline && !isOverdue(t)).sort(byDeadline(1))[0];

  return h('section', { class: 'stats' },
    h('button', { class: 'tile stat', onclick: () => openList({ overdueOnly: false }) },
      h('span', { class: 'stat-label' }, 'В работе'),
      h('span', { class: 'stat-value' }, inProgress),
      h('span', { class: 'stat-sub' }, `ещё не начато: ${todo}`)),
    h('button', { class: `tile stat${overdue.length ? ' stat-overdue' : ''}`, onclick: () => openList({ overdueOnly: true }) },
      h('span', { class: 'stat-label' }, 'Просрочено'),
      h('span', { class: 'stat-value' }, overdue.length),
      h('span', { class: 'stat-sub' }, overdue.length ? 'нажмите, чтобы посмотреть' : 'всё в срок')),
    h('button', { class: `tile stat${soon.length ? ' stat-soon' : ''}`, onclick: () => openList({ overdueOnly: false, sortDir: 'asc' }) },
      h('span', { class: 'stat-label' }, 'Сегодня и завтра'),
      h('span', { class: 'stat-value' }, soon.length),
      h('span', { class: 'stat-sub' }, 'дедлайны на подходе')),
    upcoming
      ? h('button', { class: 'tile stat stat-wide', onclick: () => setUI({ openTaskId: upcoming.id }) },
        h('span', { class: 'stat-label' }, 'Ближайший дедлайн'),
        h('span', { class: 'stat-title' }, upcoming.title),
        h('span', { class: 'stat-sub' }, deadlineBadge(upcoming), ' ', formatWeekday(upcoming.deadline), ' · ', projectName(upcoming)))
      : h('div', { class: 'tile stat stat-wide' },
        h('span', { class: 'stat-label' }, 'Ближайший дедлайн'),
        h('span', { class: 'stat-title muted' }, 'Нет задач с дедлайном')),
  );
}
