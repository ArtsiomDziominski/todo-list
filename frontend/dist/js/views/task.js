// Карточка задачи — правая колонка из плиток: статус и действия, дедлайн,
// прогресс, даты, описание, стадии с чекбоксами (или чек-лист простой задачи).

import { h } from '../dom.js';
import { api } from '../api.js';
import { state, setUI, run, render } from '../state.js';
import { getTask, isOverdue, isDueSoon, hasStages, progressOf, taskProgress, STATUS_LABEL } from '../model.js';
import { deadlineBadge, labelChip, progressBar } from '../components.js';
import { formatStamp, todayISO, addDaysISO } from '../dates.js';
import { copyTaskLink } from '../links.js';
import { completeTask, createSimilarTask, deleteTask, nextStage, prevStage, reopenTask, resetTask, startTask } from '../flows.js';

const info = (t) => ({ projectId: t.projectId, title: t.title, description: t.description, deadline: t.deadline });
const saveInfo = (t, patch) => run(() => api.UpdateTaskInfo(t.id, { ...info(t), ...patch }));

// ---------- плитки ----------

function headerTile(t) {
  return h('div', { class: 'sub-tile head-tile span-2' },
    h('div', { class: 'panel-top' },
      labelChip(t) ?? h('span', { class: 'muted small' }, 'без метки'),
      h('span', { class: 'panel-tools' },
        h('button', { class: 'icon-btn', title: 'Копировать ссылку для чата', onclick: () => copyTaskLink(t) }, '🔗'),
        h('button', { class: 'icon-btn', title: 'Создать такую же задачу', onclick: () => createSimilarTask(t) }, '⧉'),
        h('button', { class: 'icon-btn', title: 'Закрыть (Esc)', onclick: () => setUI({ openTaskId: null }) }, '✕'))),
    h('textarea', {
      class: 'title-input',
      rows: 1,
      value: t.title,
      maxlength: 200,
      'aria-label': 'Название задачи',
      onkeydown: (e) => { if (e.key === 'Enter') { e.preventDefault(); e.target.blur(); } },
      onchange: (e) => { if (e.target.value.trim() !== t.title) saveInfo(t, { title: e.target.value }); },
    }),
    h('label', { class: 'inline-field' },
      h('span', { class: 'muted small' }, 'Проект'),
      h('select', { onchange: (e) => saveInfo(t, { projectId: e.target.value }) },
        state.data.projects.map((p) => h('option', { value: p.id, selected: p.id === t.projectId }, p.name)))),
  );
}

function statusTile(t) {
  const templated = hasStages(t);
  const last = templated && t.currentStage === t.stages.length - 1;
  let actions;
  if (t.status === 'todo') {
    actions = [h('button', { class: 'btn primary', onclick: () => startTask(t) }, '▶ Взять в работу')];
  } else if (t.status === 'in_progress') {
    actions = templated
      ? [
        h('button', { class: 'btn', disabled: t.currentStage === 0, onclick: () => prevStage(t) }, '← Вернуть на предыдущую'),
        last ? null : h('button', { class: 'btn primary', onclick: () => nextStage(t) }, 'Следующая стадия →'),
        h('button', { class: `btn ${last ? 'primary' : ''}`, onclick: () => completeTask(t) }, '✓ Завершить'),
      ]
      : [
        h('button', { class: 'btn primary', onclick: () => completeTask(t) }, '✓ Завершить'),
        h('button', { class: 'btn', onclick: () => resetTask(t) }, 'Вернуть в «не начата»'),
      ];
  } else {
    actions = [
      h('button', { class: 'btn', onclick: () => reopenTask(t) }, '↺ Вернуть в работу'),
      h('button', { class: 'btn primary', onclick: () => createSimilarTask(t, { next: templated }) }, '+ Создать такую же…'),
    ];
  }

  const stage = templated && t.status === 'in_progress' ? t.stages[t.currentStage] : null;
  return h('div', { class: `sub-tile status-tile span-2 status-${t.status}` },
    h('div', { class: 'tile-label' }, 'Статус'),
    h('div', { class: 'status-big' },
      stage ? [h('span', { class: 'stage-num' }, `${t.currentStage + 1}/${t.stages.length}`), stage.name] : STATUS_LABEL[t.status]),
    h('div', { class: 'actions' }, actions),
  );
}

function deadlineTile(t) {
  const cls = isOverdue(t) ? ' overdue' : isDueSoon(t) ? ' soon' : '';
  return h('div', { class: `sub-tile deadline-tile${cls}` },
    h('div', { class: 'tile-label' }, 'Дедлайн'),
    h('div', { class: 'deadline-value' }, deadlineBadge(t, { empty: true })),
    h('div', { class: 'deadline-edit' },
      h('input', { type: 'date', value: t.deadline, 'aria-label': 'Дедлайн', onchange: (e) => saveInfo(t, { deadline: e.target.value }) }),
      t.deadline ? h('button', { class: 'icon-btn', title: 'Убрать дедлайн', onclick: () => saveInfo(t, { deadline: '' }) }, '✕') : null),
    t.status !== 'done' && h('div', { class: 'quick-dates' },
      h('button', { class: 'chip-btn', onclick: () => saveInfo(t, { deadline: todayISO() }) }, 'сегодня'),
      h('button', { class: 'chip-btn', onclick: () => saveInfo(t, { deadline: addDaysISO(1) }) }, 'завтра'),
      h('button', { class: 'chip-btn', onclick: () => saveInfo(t, { deadline: addDaysISO(7) }) }, '+неделя')),
  );
}

function progressTile(t) {
  const p = taskProgress(t);
  return h('div', { class: 'sub-tile progress-tile' },
    h('div', { class: 'tile-label' }, 'Прогресс'),
    h('div', { class: 'big-number' }, p.total ? `${Math.round(p.ratio * 100)}%` : '—'),
    progressBar(p),
    hasStages(t) && h('div', { class: 'stage-dots' }, t.stages.map((st, i) => {
      const sp = progressOf(st.items);
      const cur = t.status === 'in_progress' && i === t.currentStage;
      return h('span', {
        class: `dot${cur ? ' current' : ''}${sp.total && sp.done === sp.total ? ' full' : ''}`,
        title: `${st.name}: ${sp.done}/${sp.total}`,
      });
    })),
  );
}

function datesTile(t) {
  return h('div', { class: 'sub-tile dates-tile' },
    h('div', { class: 'tile-label' }, 'Даты'),
    h('dl', null,
      h('dt', null, 'Создана'), h('dd', null, formatStamp(t.createdAt)),
      h('dt', null, 'Взята в работу'), h('dd', null, formatStamp(t.startedAt)),
      h('dt', null, 'Завершена'), h('dd', null, formatStamp(t.completedAt))),
  );
}

function descriptionTile(t) {
  return h('div', { class: 'sub-tile span-2' },
    h('div', { class: 'tile-label' }, 'Описание'),
    h('textarea', {
      class: 'desc-input',
      rows: 3,
      placeholder: 'Заметки, ссылки, идеи…',
      value: t.description,
      onchange: (e) => saveInfo(t, { description: e.target.value }),
    }),
  );
}

function checklist(t, stageId, items) {
  const add = (input) => {
    const text = input.value.trim();
    if (text) run(() => api.AddItem(t.id, stageId, text)).then((r) => { if (r.ok) focusAdd(stageId); });
  };
  return h('div', { class: 'checklist' },
    items.map((it) => h('label', { class: `check${it.done ? ' checked' : ''}` },
      h('input', { type: 'checkbox', checked: it.done, onchange: (e) => run(() => api.SetItemDone(t.id, stageId, it.id, e.target.checked)) }),
      h('span', { class: 'check-text' }, it.text),
      h('button', {
        class: 'icon-btn remove',
        title: 'Убрать пункт из этой задачи (метка не изменится)',
        onclick: (e) => { e.preventDefault(); run(() => api.RemoveItem(t.id, stageId, it.id)); },
      }, '✕'))),
    h('form', { class: 'add-item', onsubmit: (e) => { e.preventDefault(); add(e.target.elements.text); } },
      h('input', { name: 'text', placeholder: '+ пункт только для этой задачи', maxlength: 300, dataset: { addFor: stageId || 'checklist' } })),
  );
}

function focusAdd(stageId) {
  requestAnimationFrame(() => document.querySelector(`[data-add-for="${stageId || 'checklist'}"]`)?.focus());
}

function stageTile(t, st, i) {
  const p = progressOf(st.items);
  const current = t.status === 'in_progress' && i === t.currentStage;
  const passed = t.status === 'done' || (t.status === 'in_progress' && i < t.currentStage);
  const defaultOpen = current || (t.status === 'todo' && i === 0);
  const open = state.ui.stageOpen[st.id] ?? defaultOpen;
  const toggle = () => { state.ui.stageOpen = { ...state.ui.stageOpen, [st.id]: !open }; render(); };

  return h('div', { class: `sub-tile span-2 stage${current ? ' current' : ''}${passed ? ' passed' : ''}${open ? ' open' : ''}` },
    h('button', { class: 'stage-head', onclick: toggle, 'aria-expanded': String(open) },
      h('span', { class: 'stage-index' }, passed && p.done === p.total ? '✓' : i + 1),
      h('span', { class: 'stage-name' }, st.name, current ? h('span', { class: 'pill current-pill' }, 'текущая') : null),
      progressBar(p, { size: 'sm' }),
      h('span', { class: 'chevron' }, open ? '▾' : '▸')),
    open && checklist(t, st.id, st.items),
  );
}

// ---------- панель ----------

export function renderTaskPanel() {
  const t = getTask(state.ui.openTaskId);
  if (!t) return null;
  const cls = isOverdue(t) ? ' overdue' : '';
  return h('aside', { class: `tile detail-tile${cls}`, dataset: { scroll: `task-${t.id}` } },
    h('div', { class: 'detail-grid' },
      headerTile(t),
      statusTile(t),
      deadlineTile(t),
      progressTile(t),
      hasStages(t)
        ? t.stages.map((st, i) => stageTile(t, st, i))
        : h('div', { class: 'sub-tile span-2' }, h('div', { class: 'tile-label' }, 'Чек-лист'), checklist(t, '', t.checklist)),
      descriptionTile(t),
      datesTile(t),
      h('div', { class: 'sub-tile danger-tile' },
        h('div', { class: 'tile-label' }, 'Опасная зона'),
        h('button', { class: 'btn danger', onclick: () => deleteTask(t) }, 'Удалить задачу')),
    ),
  );
}
