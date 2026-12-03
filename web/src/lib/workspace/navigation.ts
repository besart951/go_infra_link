/** Project areas in the order of the project tab bar, as in the original InfraLink. */
export const projectSections = {
  structure: "Struktur",
  devices: "Feldgeräte",
  templates: "Objektvorlagen",
  participants: "Beteiligte",
  excel: "Excel",
  history: "Historie",
  settings: "Einstellungen",
} as const;

export type ProjectSection = keyof typeof projectSections;

/** Workspace URL of a project area. Query URLs keep invitation and notification links valid. */
export function projectHref(projectId: string, section: ProjectSection): string {
  const project = "project=" + encodeURIComponent(projectId);
  switch (section) {
    case "structure":
      return "/planung?" + project;
    case "devices":
      return "/workspace?" + project;
    case "templates":
      return "/planung?" + project + "&bereich=templates";
    case "participants":
      return "/workspace?" + project + "&bereich=beteiligte";
    case "excel":
      return "/auftraege?" + project;
    case "history":
      return "/planung?" + project + "&bereich=history";
    case "settings":
      return "/planung?" + project + "&bereich=settings";
  }
}

/** The planning page hosts several project areas. */
export const planningAreas = {
  structure: "structure",
  templates: "templates",
  history: "history",
  settings: "settings",
} as const satisfies Record<string, ProjectSection>;

export type PlanningArea = keyof typeof planningAreas;

export function planningArea(value: string | null): PlanningArea {
  return value !== null && Object.hasOwn(planningAreas, value)
    ? (value as PlanningArea)
    : "structure";
}
