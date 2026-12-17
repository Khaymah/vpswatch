import type { ComponentType } from "react";
import { InsightSheet, InsightTitle } from "./InsightSheet";
import { ServiceSheet } from "./ServiceSheet";
import type { Key } from "../../i18n";

export interface SheetKind {
  label: Key;
  page?: string;
  Body: ComponentType<{ id: string }>;
  Title?: ComponentType<{ id: string }>;
}

export const SHEETS: Record<string, SheetKind> = {
  service: { label: "sheet.service", page: "/services", Body: ServiceSheet },
  insight: { label: "sheet.insight", Body: InsightSheet, Title: InsightTitle },
};
