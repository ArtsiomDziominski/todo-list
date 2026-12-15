// Действия пользователя, в которых есть вопросы и предупреждения:
// переходы по стадиям, завершение и «следующая задача», создание задачи.

import { api, errorText } from './api.js';
import { h, confirmDialog, formDialog, toast } from './dom.js';
import { state, run, setUI } from './state.js';
import { activeLabels, getTask, getLabel, hasStages, suggestNextTitle, uncheckedStages } from './model.js';
import { daysFromToday, formatDate, plural } from './dates.js';

// ---------- предупреждение о неотмеченных пунктах ----------

function uncheckedDetails(groups) {
  return h('div', { class: 'warn-list' }, groups.map(({ stage, items }) => h('div', { class: 'warn-group' },
    stage && h('div', { class: 'warn-stage' }, stage.name),
    h('ul', null, items.map((i) => h('li', null, i.text))),
  )));
}

async function confirmUnchecked(groups, { title, okText }) {
  const n = groups.reduce((s, g) => s + g.items.length, 0);
  if (!n) return true;
  return confirmDialog({
    title,
    message: `Не отмечено ${n} ${plural(n, 'пункт', 'пункта', 'пунктов')}. Продолжить всё равно?`,
    details: uncheckedDetails(groups),
    okText,
    cancelText: 'Остаться',
  });
}

// ---------- статусы и стадии ----------

export const startTask = (t) => run(() => api.StartTask(t.id));

export async function nextStage(t) {
  const ok = await confirmUnchecked(uncheckedStages(t, t.currentStage, t.currentStage + 1), {
    title: `Перейти на стадию «${t.stages[t.currentStage + 1].name}»?`,
    okText: 'Перейти',
  });
  if (ok) await run(() => api.NextStage(t.id));
}

export const prevStage = (t) => run(() => api.PrevStage(t.id));

/** Перенос на доске на стадию index (может перескочить несколько стадий). */
export async function moveToStage(t, index) {
  if (t.status === 'in_progress' && t.currentStage === index) return;
  const from = t.status === 'todo' ? 0 : t.currentStage;
  if (t.status !== 'done' && index > from) {
    const ok = await confirmUnchecked(uncheckedStages(t, from, index), {
      title: `Перенести на стадию «${t.stages[index].name}»?`,
      okText: 'Перенести',
    });
    if (!ok) return;
  }
  await run(() => api.SetStage(t.id, index));
}

export async function completeTask(t) {
  const groups = hasStages(t)
    ? uncheckedStages(t, 0, t.stages.length)
    : [{ stage: null, items: t.checklist.filter((i) => !i.done) }].filter((g) => g.items.length);
  const ok = await confirmUnchecked(groups, { title: `Завершить «${t.title}»?`, okText: 'Завершить' });
  if (!ok) return;
  const res = await run(() => api.CompleteTask(t.id));
  if (res.ok && hasStages(t)) await offerNextTask(getTask(t.id) ?? t);
}

/** Вопрос после завершения задачи со стадиями. Без «да» ничего не создаётся. */
export async function offerNextTask(t) {
  const label = getLabel(t.labelId);
  if (!label) return;
  if (label.archived) {
    toast(`Метка «${label.name}» в архиве — следующую задачу с ней создать нельзя`);
    return;
  }
  const yes = await confirmDialog({
    title: 'Создать следующую задачу по этому шаблону?',
    message: `Метка «${label.name}». Дальше откроется форма с теми же параметрами — их можно поправить.`,
    okText: 'Да',
    cancelText: 'Нет',
  });
  if (!yes) return;
  await createSimilarTask(t, { next: true });
}

// ---------- выбор метки в формах ----------

const NEW_LABEL = '__new__';

function labelFields(value) {
  const labels = activeLabels();
  return [
    {
      name: 'labelId', label: 'Метка', type: 'select', value: labels.some((l) => l.id === value) ? value : labels[0]?.id ?? NEW_LABEL,
      options: [
        ...labels.map((l) => ({ value: l.id, label: `${l.name} — ${l.stages.length ? `${l.stages.length} ${plural(l.stages.length, 'стадия', 'стадии', 'стадий')}` : 'без стадий'}` })),
        { value: NEW_LABEL, label: '+ Новая метка…' },
      ],
      hint: 'Метка задаёт стадии задачи. Метка без стадий — простые статусы.',
      onchange: (v, inputs) => toggleNewLabel(inputs, v === NEW_LABEL),
    },
    { name: 'newLabel', label: 'Название новой метки', maxlength: 80, placeholder: 'Например, Статья, Покупки, Ремонт', hidden: labels.length > 0, required: !labels.length },
  ];
}

function toggleNewLabel(inputs, on) {
  const field = inputs.newLabel.closest('.field');
  field.hidden = !on;
  inputs.newLabel.required = on;
  if (on) inputs.newLabel.focus();
}

/** id выбранной метки; если выбрана «Новая метка…» — создаёт её. */
async function resolveLabel(values) {
  if (values.labelId !== NEW_LABEL) return values.labelId;
  try {
    const label = await api.CreateLabel(values.newLabel, '');
    toast(`Метка «${label.name}» создана. Стадии можно добавить в «Проекты и метки».`, 'success');
    return label.id;
  } catch (e) {
    toast(errorText(e), 'error');
    return null;
  }
}

/**
 * «Создать такую же»: форма заполнена параметрами задачи t, всё можно
 * поправить. Новая задача — «не начата», отметки сброшены.
 */
export async function createSimilarTask(t, { next = false } = {}) {
  const staged = hasStages(t);
  const keepDeadline = t.deadline && daysFromToday(t.deadline) >= 0;
  const values = await formDialog({
    title: next ? 'Следующая задача' : 'Создать такую же',
    intro: `На основе «${t.title}». Отметки будут сброшены, статус — «не начата».`,
    okText: 'Создать',
    fields: [
      { name: 'title', label: 'Название', required: true, value: suggestNextTitle(t.title) || t.title, maxlength: 200 },
      {
        name: 'projectId', label: 'Проект', type: 'select', value: t.projectId,
        options: state.data.projects.map((p) => ({ value: p.id, label: p.name })),
      },
      ...labelFields(t.labelId),
      {
        name: 'deadline', label: 'Дедлайн', type: 'date', value: keepDeadline ? t.deadline : '',
        hint: t.deadline && !keepDeadline ? `У исходной задачи был ${formatDate(t.deadline)} — он уже прошёл` : 'Необязательно.',
      },
      { name: 'description', label: 'Описание', type: 'textarea', value: t.description },
      staged
        ? { name: 'copyItems', type: 'checkbox', value: false, label: 'Скопировать стадии и пункты этой задачи', hint: 'с ручными правками; иначе — текущие стадии метки' }
        : { name: 'copyItems', type: 'checkbox', value: true, label: 'Скопировать чек-лист', hint: 'пункты будут не отмечены' },
    ],
  });
  if (!values) return;
  const labelId = await resolveLabel(values);
  if (!labelId) return;
  const res = await run(() => api.CreateTaskFrom(t.id, {
    projectId: values.projectId,
    labelId,
    title: values.title,
    description: values.description,
    deadline: values.deadline,
    copyItems: values.copyItems,
  }));
  if (res.ok) {
    toast(`Создана задача «${res.value.title}»`, 'success');
    setUI({ openTaskId: res.value.id });
  }
}

export async function reopenTask(t) { await run(() => api.ReopenTask(t.id)); }
export async function resetTask(t) { await run(() => api.ResetTask(t.id)); }

export async function deleteTask(t) {
  const ok = await confirmDialog({
    title: `Удалить «${t.title}»?`,
    message: 'Задача удалится вместе с отметками. Отменить это нельзя.',
    okText: 'Удалить',
    danger: true,
  });
  if (!ok) return;
  const res = await run(() => api.DeleteTask(t.id));
  if (res.ok && state.ui.openTaskId === t.id) setUI({ openTaskId: null });
}

// ---------- создание ----------

export async function createProject() {
  const values = await formDialog({
    title: 'Новый проект',
    okText: 'Создать',
    fields: [{ name: 'name', label: 'Название', required: true, maxlength: 80 }],
  });
  if (!values) return null;
  const res = await run(() => api.CreateProject(values.name));
  return res.ok ? res.value : null;
}

/** defaults: { labelId, projectId, deadline } */
export async function createTask(defaults = {}) {
  if (!state.data.projects.length) {
    const ok = await confirmDialog({
      title: 'Сначала нужен проект',
      message: 'Каждая задача принадлежит проекту. Создать проект сейчас?',
      okText: 'Создать проект',
    });
    if (!ok || !(await createProject())) return;
  }
  const values = await formDialog({
    title: 'Новая задача',
    okText: 'Создать',
    fields: [
      { name: 'title', label: 'Название', required: true, maxlength: 200 },
      {
        name: 'projectId', label: 'Проект', type: 'select', required: true,
        value: defaults.projectId || state.ui.projectId || state.data.projects[0].id,
        options: state.data.projects.map((p) => ({ value: p.id, label: p.name })),
      },
      ...labelFields(defaults.labelId),
      { name: 'deadline', label: 'Дедлайн', type: 'date', value: defaults.deadline ?? '', hint: 'Необязательно.' },
      { name: 'description', label: 'Описание', type: 'textarea', placeholder: 'Необязательно' },
    ],
  });
  if (!values) return;
  const labelId = await resolveLabel(values);
  if (!labelId) return;
  const res = await run(() => api.CreateTask({
    projectId: values.projectId,
    labelId,
    title: values.title,
    description: values.description,
    deadline: values.deadline,
  }));
  if (res.ok) setUI({ openTaskId: res.value.id });
}