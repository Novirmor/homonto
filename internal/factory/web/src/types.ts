export type RunStatus =
  | "queued"
  | "running"
  | "waiting"
  | "review"
  | "done"
  | "failed"
  | "cancelled";

export interface StepState {
  id: string;
  kind: "agent" | "command";
  status: string;
  attempts: number;
  tokens?: number;
  costUsd?: number;
  error?: string;
  sessionId?: string;
  startedAt?: string;
  finishedAt?: string;
}

export interface RunRecord {
  id: string;
  projectId: string;
  groupId?: string;
  variant?: number;
  title: string;
  task: string;
  workflow: string;
  runner: string;
  model?: string;
  status: RunStatus;
  archived?: boolean;
  priority?: number;
  worktreePath?: string;
  branch?: string;
  baseBranch?: string;
  prUrl?: string;
  steps?: StepState[];
  tokensUsed?: number;
  costUsd?: number;
  peakRssBytes?: number;
  error?: string;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
}

export interface RunEvent {
  seq: number;
  timestamp: string;
  type: "status" | "step_start" | "step_end" | "text" | "tool_call" | "tool_result" | "error" | "usage";
  stepId?: string;
  text?: string;
  toolName?: string;
  toolArgs?: string;
  error?: string;
  tokens?: number;
  costUsd?: number;
}

export interface ProjectEntry {
  id: string;
  path: string;
  name: string;
  addedAt: string;
}

export interface WorkflowStepDef {
  id: string;
  prompt?: string;
  command?: string;
  runner?: string;
  model?: string;
  onFail?: { retry: string; max: number };
}

export interface WorkflowDef {
  name: string;
  description?: string;
  builtin: boolean;
  steps: WorkflowStepDef[];
}

export interface HealthInfo {
  ok: boolean;
  dryRun: boolean;
  runners: string[];
  defaultRunner: string;
}
