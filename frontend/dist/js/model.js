// Чистые функции над данными: прогресс, статусы, дедлайны, сортировка.

import { state } from './state.js';
import { daysFromToday, formatDate, plural } from './dates.js';

export const STATUS_LABEL = { todo: 'Не начата', in_progress: 'В работе', done: 'Готово' };

const byId = (list, id) => list.find((x) => x.id === id);
export const getProject = (id) => byId(state.data.projects, id);
export const getLabel = (id) => byId(state.data.labels, id);
export const getTask = (id) => byId(state.data.tasks, id);

/** У задачи есть стадии (копия стадий метки на момент создания). */
export const hasStages = (t) => t.stages.length > 0;
export const activeLabels = () => state.data.labels.filter((t) => !t.archived);

/** Задачи с учётом общего фильтра по проекту. */
/** Задачи выбранного проекта, подходящие под строку поиска (название и описание). */
export const scopedTasks = () => {
  const p = state.ui.projectId;
  const q = state.ui.search.trim().toLowerCase();
  return state.data.tasks.filter((t) => (!p || t.projectId === p)
    && (!q || t.title.toLowerCase().includes(q) || t.description.toLowerCase().includes(q)));
};

// ---------- прогресс ----------

export const allItems = (t) => (hasStages(t) ? t.stages.flatMap((s) => s.items) : t.checklist);

export function progressOf(items) {
  const done = items.filter((i) => i.done).length;
  return { done, total: items.length, ratio: items.length ? done / items.length : 0 };
}

export const taskProgress = (t) => progressOf(allItems(t));

export function statusText(t) {
  if (t.status === 'in_progress' && hasStages(t)) {
    const st = t.stages[t.currentStage];
    return `${st?.name ?? '—'} · ${t.currentStage + 1}/${t.stages.length}`;
  }
  return STATUS_LABEL[t.status];
}

/** Неотмеченные пункты в стадиях [from, to). */
export function uncheckedStages(t, from, to) {
  const out = [];
  for (let i = from; i < to && i < t.stages.length; i++) {
    const left = t.stages[i].items.filter((x) => !x.done);
    if (left.length) out.push({ stage: t.stages[i], items: left });
  }
  return out;
}

// ---------- дедлайны ----------

export const isOverdue = (t) => t.status !== 'done' && !!t.deadline && daysFromToday(t.deadline) < 0;
export const isDueSoon = (t) => t.status !== 'done' && !!t.deadline && [0, 1].includes(daysFromToday(t.deadline));

/** { kind: overdue|soon|plain, text, hint } или null, если дедлайна нет. */
export function deadlineInfo(t) {
  if (!t.deadline) return null;
  const n = daysFromToday(t.deadline);
  const date = formatDate(t.deadline);
  if (t.status === 'done') return { kind: 'plain', text: date, hint: `Дедлайн был ${date}` };
  if (n < 0) return { kind: 'overdue', text: `Просрочено на ${-n} ${plural(-n, 'день', 'дня', 'дней')}`, hint: `Дедлайн: ${date}` };
  if (n === 0) return { kind: 'soon', text: 'Сегодня', hint: `Дедлайн: ${date}` };
  if (n === 1) return { kind: 'soon', text: 'Завтра', hint: `Дедлайн: ${date}` };
  return { kind: 'plain', text: date, hint: `Через ${n} ${plural(n, 'день', 'дня', 'дней')}` };
}

/** Сортировка по дедлайну; задачи без дедлайна всегда в конце. */
export function byDeadline(dir = 1) {
  return (a, b) => {
    if (a.deadline && b.deadline && a.deadline !== b.deadline) return dir * (a.deadline < b.deadline ? -1 : 1);
    if (!a.deadline !== !b.deadline) return a.deadline ? -1 : 1;
    return Date.parse(a.createdAt) - Date.parse(b.createdAt);
  };
}

/** «Выпуск 7» → «Выпуск 8», «Отчёт #3» → «Отчёт #4»; без числа в конце — пусто. */
export function suggestNextTitle(title) {
  const m = title.match(/^(.*?)(\d+)(\D*)$/);
  return m ? `${m[1]}${Number(m[2]) + 1}${m[3]}` : '';
}
