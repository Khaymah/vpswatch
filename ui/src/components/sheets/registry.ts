import type { ComponentType } from "react";
import { ServiceSheet } from "./ServiceSheet";
import type { Key } from "../../i18n";

export interface SheetKind {
  label: Key;
  page?: string;
  Body: ComponentType<{ id: string }>;
}

export const SHEETS: Record<string, SheetKind> = {
  service: { label: "sheet.service", page: "/services", Body: ServiceSheet },
};
