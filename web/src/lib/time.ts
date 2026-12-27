import { TZDate } from "@date-fns/tz";
import { format, parseISO } from "date-fns";

export function resolveTimeZone(value: unknown) {
  if (typeof value !== "string" || value === "browser") return undefined;

  try {
    return new Intl.DateTimeFormat(undefined, { timeZone: value }).resolvedOptions().timeZone;
  } catch {
    return undefined;
  }
}

export function timeLabel(value: string, timeZone?: string) {
  const date = parseISO(value);
  return format(timeZone ? new TZDate(date, timeZone) : date, "h:mm aaa");
}
