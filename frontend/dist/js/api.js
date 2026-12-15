// Доступ к Go-бэкенду. Wails кладёт привязанные методы в window.go.main.App;
// каждый возвращает Promise, ошибка из Go приходит строкой.

const backend = () => window.go?.main?.App;

export async function ready(timeoutMs = 5000) {
  const start = Date.now();
  while (!backend()) {
    if (Date.now() - start > timeoutMs) {
      throw new Error('Нет связи с бэкендом Wails. Запускайте приложение через `wails dev` или собранный .exe.');
    }
    await new Promise((r) => setTimeout(r, 30));
  }
}

/** api.CreateTask({...}) → window.go.main.App.CreateTask({...}) */
export const api = new Proxy({}, {
  get: (_, name) => (...args) => {
    const fn = backend()?.[name];
    if (typeof fn !== 'function') return Promise.reject(`Метод ${String(name)} не найден в бэкенде`);
    return fn(...args);
  },
});

export function errorText(e) {
  if (typeof e === 'string') return e;
  return e?.message ?? String(e);
}
