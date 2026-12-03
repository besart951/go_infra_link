const prefix = "infralink-editor-draft-v1:";
let logoutGeneration = 0;

export function editorDraftGeneration() {
  return logoutGeneration;
}

/** True once this tab is signing out; drafts no longer need protecting. */
export const signingOut = () => logoutGeneration > 0;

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
    return true;
  } catch {
    // Do not replay a superseded draft after a quota failure.
    try {
      sessionStorage.removeItem(prefix + scope);
    } catch {
      /* Storage may be blocked entirely. */
    }
    return false;
  }
}
