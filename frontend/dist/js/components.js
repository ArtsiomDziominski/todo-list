// Повторяющиеся кусочки интерфейса.

import { h } from './dom.js';
import { deadlineInfo, getProject, getLabel, taskProgress, statusText } from './model.js';

export function deadlineBadge(t, { empty = false } = {}) {
  const info = deadlineInfo(t);
  if (!info) return empty ? h('span', { class: 'badge muted' }, 'без дедлайна') : null;
  return h('span', { class: `badge ${info.kind}`, title: info.hint }, info.kind === 'overdue' ? '⚠ ' : '', info.text);
}

export function progressBar({ done, total, ratio }, { label = true, size = '' } = {}) {
  return h('div', { class: `progress ${size}`, title: `${done} из ${total}` },
    h('div', { class: 'progress-track' }, h('div', { class: 'progress-fill', style: { width: `${Math.round(ratio * 100)}%` } })),
    label ? h('span', { class: 'progress-label' }, total ? `${done}/${total}` : '—') : null,
  );
}

export function statusPill(t) {
  return h('span', { class: `pill status-${t.status}` }, statusText(t));
}

export function typeLabel(t) {
  const l = getLabel(t.labelId);
  return l ? l.name + (l.archived ? ' (архив)' : '') : 'без метки';
}

/** Цветная метка задачи. */
export function labelChip(labelOrTask) {
  const l = 'stages' in labelOrTask && 'status' in labelOrTask ? getLabel(labelOrTask.labelId) : labelOrTask;
  if (!l) return null;
  return h('span', { class: 'label-chip', style: { '--label': l.color } }, h('i', { class: 'label-dot' }), l.name, l.archived ? ' · архив' : '');
}

export const projectName = (t) => getProject(t.projectId)?.name ?? '—';

export function emptyState(title, text, action) {
  return h('div', { class: 'empty' },
    h('div', { class: 'empty-title' }, title),
    text && h('div', { class: 'empty-text' }, text),
    action,
  );
}

/** Строка задачи с прогрессом — используется в карточке доски и списке. */
export function taskProgressMini(t) {
  return progressBar(taskProgress(t), { size: 'sm' });
}
