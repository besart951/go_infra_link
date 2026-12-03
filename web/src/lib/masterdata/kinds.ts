import { entryLabels, type EntryKind } from "$lib/planning/session.svelte";

export const kindNames: Record<EntryKind, string> = entryLabels;

export const kindPlurals: Record<EntryKind, string> = {
  system_type: "Anlagentypen",
  system_part: "Anlagenteile",
  device_type: "Apparate",
  state_text: "Zustandstexte",
  unit: "Einheiten",
  alarm_type: "Alarmtypen",
  alarm_definition: "Alarmdefinitionen",
  alarm_field: "Alarmfelder",
  notification_class: "Meldeklassen",
};

export type CatalogArea = { title: string; kinds: EntryKind[] };

/** The company master data pages and the entry kinds each page groups, as in the original InfraLink. */
export const catalogAreas = {
  catalogs: {
    title: "Kataloge",
    kinds: ["system_type", "system_part", "device_type", "state_text", "unit"],
  },
  alarms: {
    title: "Alarme",
    kinds: ["alarm_type", "alarm_definition", "alarm_field", "notification_class"],
  },
} as const satisfies Record<string, CatalogArea>;
