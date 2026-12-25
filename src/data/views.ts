/** What the pages show. Filled from the kit once it can read cases. */
export type CaseState = "emergency" | "expired" | "ordered" | "court" | "closed";

export type Warning = "bypassed" | "incomplete" | "appeal-overdue";

export interface CaseView {
  id: string;
  holder: string;
  state: CaseState;
  appealed: boolean;
  warnings: Warning[];
}
