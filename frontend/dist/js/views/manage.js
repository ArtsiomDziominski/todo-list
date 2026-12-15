// Проекты и метки. Метка редактируется как черновик и сохраняется целиком
// кнопкой «Сохранить» — уже созданные задачи при этом не меняются.

import { h, confirmDialog, formDialog, toast } from '../dom.js';
import { api } from '../api.js';
import { state, setUI, run, render } from '../state.js';
import { getLabel } from '../model.js';
import { createProject } from '../flows.js';
import { plural } from '../dates.js';
import { copyProjectLink } from '../links.js';

const COLORS = ['#6366f1', '#0ea5e9', '#10b981', '#84cc16', '#f59e0b', '#ef4444', '#ec4899', '#8b5cf6', '#14b8a6', '#64748b'];

// ---------- черновик метки ----------

let draft = null; // { id, name, color, stages: [{ id, name, items: [{ id, text }] }] }
let draftSource = ''; // JSON исходной версии — чтобы понять, есть ли изменения
let focusKey = null; // какое поле сфокусировать после перерисовки

const strip = (l) => ({
  id: l.id,
  name: l.name,
  color: l.color,
  stages: l.stages.map((s) => ({ id: s.id, name: s.name, items: s.items.map((i) => ({ id: i.id, text: i.text })) })),
});

const isDirty = () => !!draft && JSON.stringify(draft) !== draftSource;

function loadDraft(label) {
  draft = label ? strip(label) : null;
  draftSource = draft ? JSON.stringify(draft) : '';
}

/** Спросить, можно ли бросить несохранённый черновик. */
export async function confirmLeaveLabelEditor() {
  if (state.ui.view !== 'manage' || !isDirty()) return true;
  const ok = await confirmDialog({
    title: 'Есть несохранённые изменения метки',
    message: 'Если уйти сейчас, изменения пропадут.',
    okText: 'Уйти без сохранения',
    cancelText: 'Остаться',
    danger: true,
  });
  if (ok) loadDraft(getLabel(draft.id));
  return ok;
}

async function selectLabel(id) {
  if (draft?.id === id) return;
  if (!(await confirmLeaveLabelEditor())) return;
  loadDraft(getLabel(id));
  setUI({ manageLabelId: id });
}

const move = (arr, i, d) => {
  const j = i + d;
  if (j < 0 || j >= arr.length) return;
  [arr[i], arr[j]] = [arr[j], arr[i]];
};

function edit(fn, nextFocus = null) {
  fn();
  focusKey = nextFocus;
  render();
}

const tasksWith = (key, id) => state.data.tasks.filter((t) => t[key] === id).length;
const tasksText = (n) => `${n} ${plural(n, 'задача', 'задачи', 'задач')}`;

// ---------- проекты ----------

function projectsTile() {
  return h('section', { class: 'tile manage-tile projects-tile' },
    h('div', { class: 'tile-head' }, h('h2', null, 'Проекты'), h('button', { class: 'btn primary', onclick: createProject }, '+ Проект')),
    state.data.projects.length ? null : h('div', { class: 'hint' }, 'Проектов пока нет.'),
    h('div', { class: 'manage-list' }, state.data.projects.map((p) => {
      const n = tasksWith('projectId', p.id);
      return h('div', { class: 'manage-row' },
        h('input', {
          class: 'inline-input',
          value: p.name,
          maxlength: 80,
          'aria-label': 'Название проекта',
          onkeydown: (e) => { if (e.key === 'Enter') e.target.blur(); },
          onchange: (e) => run(() => api.RenameProject(p.id, e.target.value)),
        }),
        h('span', { class: 'muted small' }, tasksText(n)),
        h('button', { class: 'icon-btn', title: 'Копировать ссылку на проект для чата', onclick: () => copyProjectLink(p) }, '🔗'),
        h('button', {
          class: 'icon-btn',
          title: n ? 'Нельзя удалить: в проекте есть задачи' : 'Удалить проект',
          onclick: async () => {
            if (n) return toast('В проекте есть задачи — сначала удалите их или перенесите в другой проект', 'error');
            if (await confirmDialog({ title: `Удалить проект «${p.name}»?`, okText: 'Удалить', danger: true })) {
              run(() => api.DeleteProject(p.id));
            }
          },
        }, '✕'));
    })),
  );
}

// ---------- метки ----------

function labelsTile() {
  const item = (l) => h('button', {
    class: `tpl-btn${state.ui.manageLabelId === l.id ? ' active' : ''}`,
    onclick: () => selectLabel(l.id),
  },
  h('span', { class: 'tpl-name' }, h('i', { class: 'label-dot', style: { '--label': l.color } }), l.name),
  h('span', { class: 'muted small' }, `${l.stages.length ? `${l.stages.length} ${plural(l.stages.length, 'стадия', 'стадии', 'стадий')}` : 'без стадий'} · ${tasksText(tasksWith('labelId', l.id))}`));

  const active = state.data.labels.filter((l) => !l.archived);
  const archived = state.data.labels.filter((l) => l.archived);
  return h('section', { class: 'tile manage-tile templates-tile' },
    h('div', { class: 'tile-head' },
      h('h2', null, 'Метки'),
      h('button', {
        class: 'btn primary',
        onclick: async () => {
          if (!(await confirmLeaveLabelEditor())) return;
          const v = await formDialog({ title: 'Новая метка', okText: 'Создать', fields: [{ name: 'name', label: 'Название', required: true, placeholder: 'Например, Статья, Релиз, Ремонт' }] });
          if (!v) return;
          const res = await run(() => api.CreateLabel(v.name, ''));
          if (res.ok) { loadDraft(res.value); setUI({ manageLabelId: res.value.id }); }
        },
      }, '+ Метка')),
    h('div', { class: 'manage-list' }, active.map(item)),
    archived.length ? [h('div', { class: 'nav-head' }, h('span', null, 'Архив')), h('div', { class: 'manage-list' }, archived.map(item))] : null,
  );
}

function stageBlock(st, si) {
  return h('div', { class: 'sub-tile stage-edit' },
    h('div', { class: 'stage-edit-head' },
      h('span', { class: 'stage-index' }, si + 1),
      h('input', {
        class: 'inline-input strong',
        value: st.name,
        placeholder: 'Название стадии',
        dataset: { focus: `stage-${si}` },
        oninput: (e) => { st.name = e.target.value; updateSaveState(); },
      }),
      h('button', { class: 'icon-btn', title: 'Выше', disabled: si === 0, onclick: () => edit(() => move(draft.stages, si, -1)) }, '↑'),
      h('button', { class: 'icon-btn', title: 'Ниже', disabled: si === draft.stages.length - 1, onclick: () => edit(() => move(draft.stages, si, 1)) }, '↓'),
      h('button', { class: 'icon-btn', title: 'Удалить стадию', onclick: () => edit(() => draft.stages.splice(si, 1)) }, '✕')),
    h('div', { class: 'items-edit' }, st.items.map((it, ii) => h('div', { class: 'item-edit' },
      h('span', { class: 'item-bullet' }, '☐'),
      h('input', {
        class: 'inline-input',
        value: it.text,
        placeholder: 'Пункт',
        dataset: { focus: `item-${si}-${ii}` },
        oninput: (e) => { it.text = e.target.value; updateSaveState(); },
        onkeydown: (e) => {
          if (e.key === 'Enter') { e.preventDefault(); edit(() => st.items.splice(ii + 1, 0, { id: '', text: '' }), `item-${si}-${ii + 1}`); }
        },
      }),
      h('button', { class: 'icon-btn', title: 'Выше', disabled: ii === 0, onclick: () => edit(() => move(st.items, ii, -1)) }, '↑'),
      h('button', { class: 'icon-btn', title: 'Ниже', disabled: ii === st.items.length - 1, onclick: () => edit(() => move(st.items, ii, 1)) }, '↓'),
      h('button', { class: 'icon-btn', title: 'Удалить пункт', onclick: () => edit(() => st.items.splice(ii, 1)) }, '✕')))),
    h('button', { class: 'link-btn', onclick: () => edit(() => st.items.push({ id: '', text: '' }), `item-${si}-${st.items.length}`) }, '+ пункт'),
  );
}

function editorTile() {
  const label = getLabel(state.ui.manageLabelId);
  if (!label) {
    return h('section', { class: 'tile manage-tile editor-tile' },
      h('div', { class: 'empty' }, h('div', { class: 'empty-title' }, 'Выберите метку'), h('div', { class: 'empty-text' }, 'Слева — список меток. Здесь можно менять название, цвет, стадии и пункты.')));
  }
  if (!draft || draft.id !== label.id) loadDraft(label);
  const dirty = isDirty();
  const usedBy = tasksWith('labelId', label.id);

  const save = async () => {
    const res = await run(() => api.SaveLabel(draft));
    if (res.ok) { loadDraft(res.value); render(); toast('Метка сохранена. Уже созданные задачи не изменились.', 'success'); }
  };

  return h('section', { class: 'tile manage-tile editor-tile', dataset: { scroll: 'label-editor' } },
    h('div', { class: 'tile-head' },
      h('input', { class: 'inline-input title', value: draft.name, 'aria-label': 'Название метки', oninput: (e) => { draft.name = e.target.value; updateSaveState(); } }),
      label.archived ? h('span', { class: 'pill' }, 'в архиве') : null),
    h('div', { class: 'swatches', role: 'radiogroup', 'aria-label': 'Цвет метки' },
      COLORS.map((c) => h('button', {
        class: `swatch${draft.color === c ? ' active' : ''}`,
        style: { '--label': c },
        title: c,
        role: 'radio',
        'aria-checked': String(draft.color === c),
        onclick: () => edit(() => { draft.color = c; }),
      }))),
    h('div', { class: 'note' },
      draft.stages.length
        ? 'Задачи с этой меткой идут по стадиям ниже. '
        : 'Стадий нет — у задач с этой меткой простые статусы «не начата / в работе / готово» и свой чек-лист. Добавьте стадии, чтобы вести задачи по этапам. ',
      'Изменения применяются только к новым задачам',
      usedBy ? ` — ${tasksText(usedBy)} с этой меткой сохранят свои стадии и пункты.` : '.'),
    h('div', { class: 'stages-edit' }, draft.stages.map(stageBlock)),
    h('button', {
      class: 'btn wide dashed',
      onclick: () => edit(() => draft.stages.push({ id: '', name: '', items: [] }), `stage-${draft.stages.length}`),
    }, '+ Стадия'),
    h('div', { class: 'editor-actions' },
      h('button', { class: 'btn primary', id: 'label-save', disabled: !dirty, onclick: save }, 'Сохранить'),
      h('button', { class: 'btn', id: 'label-revert', disabled: !dirty, onclick: () => { loadDraft(label); render(); } }, 'Отменить изменения'),
      h('span', { class: 'spacer' }),
      h('button', {
        class: 'btn',
        onclick: async () => {
          if (!(await confirmLeaveLabelEditor())) return;
          const res = await run(() => api.DuplicateLabel(label.id));
          if (res.ok) { loadDraft(res.value); setUI({ manageLabelId: res.value.id }); }
        },
      }, 'Дублировать'),
      label.archived
        ? h('button', { class: 'btn', onclick: () => run(() => api.RestoreLabel(label.id)) }, 'Вернуть из архива')
        : h('button', {
          class: 'btn danger',
          onclick: async () => {
            const ok = await confirmDialog({
              title: `Удалить метку «${label.name}»?`,
              message: usedBy
                ? `С меткой есть задачи (${usedBy}), поэтому она уйдёт в архив: новые задачи с ней создать будет нельзя, старые останутся на доске.`
                : 'Задач с этой меткой нет, она будет удалена полностью.',
              okText: usedBy ? 'В архив' : 'Удалить',
              danger: true,
            });
            if (!ok) return;
            const res = await run(() => api.DeleteLabel(label.id));
            if (res.ok && !res.value) { loadDraft(null); setUI({ manageLabelId: null }); }
          },
        }, 'Удалить')),
  );
}

// включаем/выключаем «Сохранить» без перерисовки, чтобы не терять фокус при наборе
function updateSaveState() {
  const dirty = isDirty();
  for (const id of ['label-save', 'label-revert']) {
    const b = document.getElementById(id);
    if (b) b.disabled = !dirty;
  }
}

export function renderManage() {
  if (!state.ui.manageLabelId && state.data.labels.length) {
    state.ui.manageLabelId = state.data.labels[0].id;
  }
  const out = [
    h('div', { class: 'view-head' }, h('h1', null, 'Проекты и метки')),
    h('div', { class: 'manage-grid' }, projectsTile(), labelsTile(), editorTile()),
  ];
  if (focusKey) {
    const key = focusKey;
    focusKey = null;
    requestAnimationFrame(() => document.querySelector(`[data-focus="${key}"]`)?.focus());
  }
  return out;
}
