import type { ComponentType } from "react";
import { AppSheet, AppTitle } from "./AppSheet";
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
  app: { label: "sheet.app", page: "/apps", Body: AppSheet, Title: AppTitle },
  service: { label: "sheet.service", page: "/services", Body: ServiceSheet },
  insight: { label: "sheet.insight", Body: InsightSheet, Title: InsightTitle },
};
