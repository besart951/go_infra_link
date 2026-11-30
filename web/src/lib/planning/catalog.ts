import type { Entry, EntryKind } from "./session.svelte";
export const alarmTypes = {
  string: "Text",
  number: "Zahl",
  integer: "Ganzzahl",
  boolean: "Ja / Nein",
  enum: "Auswahlwert",
  duration: "Dauer",
  state_map: "Zustandsliste",
  json: "JSON",
} as const;
export type AlarmFieldType = keyof typeof alarmTypes;
export type ValidationRules = Record<string, unknown>;
export type AlarmOverride = {
  fieldId: string;
  required?: boolean;
  defaultValue?: string;
  unitId?: string;
  validation?: ValidationRules;
  validationJson?: string;
};
export type AlarmField = {
  mappingId?: string;
  key?: string;
  group?: string;
  editable?: boolean;
  validation?: ValidationRules;
  validationJson?: string;
  fieldId: string;
  required: boolean;
  defaultValue: string;
  unitId: string;
};
export type CatalogMetadata = {
  useTypeFields?: boolean;
  typeRevision?: number;
  overrides?: AlarmOverride[];
  defaultUnitId?: string;
  referenceNumber?: number;
  values?: { position: number; text: string }[];
  symbol?: string;
  type?: AlarmFieldType;
  alarmTypeId?: string;
  fields?: AlarmField[];
  number?: number;
  normNotNormal?: number;
  normError?: number;
  normNormal?: number;
  eventCategory?: string;
  internalDescription?: string;
  meaning?: string;
};
export function effectiveFields(entry: Entry) {
  return (
    entry.metadata?.fields ??
    (entry.parentId
      ? [{ fieldId: entry.parentId, required: true, defaultValue: "", unitId: "" }]
      : [])
  );
}
export function draftMetadata(kind: EntryKind, entry?: Entry): CatalogMetadata {
  const metadata = structuredClone(entry?.metadata ?? {});
  const preferRuleText = <T extends AlarmField | AlarmOverride>(mapping: T) => {
    if (mapping.validation !== undefined) {
      mapping.validationJson ??= JSON.stringify(mapping.validation);
      delete mapping.validation;
    }
    return mapping;
  };
  metadata.fields?.forEach(preferRuleText);
  metadata.overrides?.forEach(preferRuleText);
  if (kind === "state_text")
    return {
      ...metadata,
      values: Array.from({ length: 16 }, (_, i) => ({
        position: i + 1,
        text: metadata.values?.find((item) => item.position === i + 1)?.text ?? "",
      })),
    };
  if (kind === "alarm_field") return { ...metadata, type: metadata.type ?? "string" };
  if (kind === "alarm_type") return { ...metadata, fields: metadata.fields ?? [] };
  if (kind === "alarm_definition")
    return {
      ...metadata,
      fields: metadata.fields ?? (entry ? effectiveFields(entry).map(preferRuleText) : []),
    };
  return metadata;
}
export function catalogSummary(item: Entry, entries: Entry[]): string {
  const meta = item.metadata;
  if (!meta) return "";
  switch (item.kind) {
    case "state_text":
      return meta.referenceNumber == null
        ? ""
        : "Referenz " +
            meta.referenceNumber +
            " · " +
            (meta.values ?? [])
              .filter((v) => v.text)
              .map((v) => v.position + " " + v.text)
              .join(" · ");
    case "unit":
      return meta.symbol ?? "";
    case "alarm_field":
      return alarmTypes[meta.type ?? "string"];
    case "notification_class":
      return meta.number == null ? "" : "Nr. " + meta.number + " · " + (meta.meaning ?? "");
    case "alarm_definition":
      return [
        entries.find((v) => v.id === meta.alarmTypeId)?.name,
        ...effectiveFields(item).map((f) => entries.find((v) => v.id === f.fieldId)?.name),
      ]
        .filter(Boolean)
        .join(" · ");
    default:
      return "";
  }
}

export function alarmIssue(type: AlarmFieldType, value: string, required: boolean) {
  if (!value) return required ? "Füllen Sie dieses Pflichtfeld aus." : "";
  if (new TextEncoder().encode(value).length > 16384)
    return "Der Wert darf höchstens 16 KiB umfassen.";
  if (type === "boolean")
    return value === "true" || value === "false" ? "" : "Wählen Sie Ja oder Nein.";
  if (type === "string" || type === "enum")
    return value.trim() === value && [...value].length <= 250 && !/\p{Cc}/u.test(value)
      ? ""
      : "Geben Sie höchstens 250 Zeichen ohne äussere Leerzeichen ein.";
  if (type === "integer") {
    if (!/^(0|-?[1-9]\d*)$/.test(value)) return "Geben Sie eine ganze Zahl ein.";
    const n = BigInt(value);
    return n >= -(2n ** 63n) && n <= 2n ** 63n - 1n
      ? ""
      : "Die Ganzzahl liegt ausserhalb des zulässigen Bereichs.";
  }
  try {
    const parsed: unknown = JSON.parse(value);
    if (type === "json") return parsed !== null ? "" : "Geben Sie einen JSON-Wert ein.";
    if (type === "state_map") {
      if (typeof parsed === "object" && parsed && !Array.isArray(parsed)) {
        const entries = Object.entries(parsed);
        if (
          entries.length &&
          entries.every(
            ([key, label]) =>
              /^(?:[1-9]|1[0-6])$/.test(key) &&
              typeof label === "string" &&
              [...label].length <= 250,
          )
        )
          return "";
      }
      return "Ordnen Sie den Positionen 1 bis 16 je einen Text zu.";
    }
    if (
      typeof parsed === "number" &&
      Number.isFinite(parsed) &&
      value.trim() === value &&
      (type !== "duration" || parsed >= 0)
    )
      return "";
  } catch {
    /* The expected format is explained below the field. */
  }
  return type === "json" || type === "state_map"
    ? "Geben Sie gültiges JSON ein."
    : type === "duration"
      ? "Geben Sie eine positive Dauer oder 0 ein."
      : "Geben Sie eine Zahl mit Dezimalpunkt ein.";
}
