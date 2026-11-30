const prefix = "infralink-editor-draft-v1:";
let logoutGeneration = 0;

export function editorDraftGeneration() {
  return logoutGeneration;
}

export function clearEditorDraftStorage() {
  logoutGeneration++;
  try {
    for (let index = sessionStorage.length - 1; index >= 0; index--) {
      const key = sessionStorage.key(index);
      if (key?.startsWith(prefix)) sessionStorage.removeItem(key);
    }
  } catch {
    // Browsers may prevent use of storage entirely.
  }
}

export function readEditorDraft(scope: string): unknown {
  try {
    const saved = sessionStorage.getItem(prefix + scope);
    return saved ? JSON.parse(saved) : null;
  } catch {
    return null;
  }
}

export function writeEditorDraft(scope: string, value: object | null) {
  try {
    if (value) sessionStorage.setItem(prefix + scope, JSON.stringify(value));
    else sessionStorage.removeItem(prefix + scope);
  } catch {
    // Browser storage limits must not interrupt the in-memory draft.
  }
}
