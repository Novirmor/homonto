import type { HealthInfo, ProjectEntry, RunRecord, WorkflowDef } from "./types";

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const token = localStorage.getItem("homonto_factory_token") || "";
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    ...(init?.headers as Record<string, string> | undefined),
  };
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  const res = await fetch(path, { ...init, headers });
  if (!res.ok) {
    let msg = `${res.status} ${res.statusText}`;
    try {
      const body = (await res.json()) as { error?: string };
      if (body.error) msg = body.error;
    } catch {
      // ignore non-json error
    }
    throw new Error(msg);
  }
  return (await res.json()) as T;
}

export const api = {
  health: () => req<HealthInfo>("/api/health"),
  listProjects: () => req<ProjectEntry[]>("/api/projects"),
  addProject: (path: string) =>
    req<ProjectEntry>("/api/projects", {
      method: "POST",
      body: JSON.stringify({ path }),
    }),
  listWorkflows: (projectId: string) =>
    req<WorkflowDef[]>(`/api/p/${encodeURIComponent(projectId)}/workflows`),
  listRuns: (projectId: string) =>
    req<RunRecord[]>(`/api/p/${encodeURIComponent(projectId)}/runs`),
  submitRun: (
    projectId: string,
    payload: {
      task: string;
      workflow: string;
      runner: string;
      model: string;
      variants: number;
      dryRun: boolean;
    }
  ) =>
    req<RunRecord[]>(`/api/p/${encodeURIComponent(projectId)}/runs`, {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  cancelRun: (projectId: string, runId: string) =>
    req<{ ok: boolean }>(`/api/p/${encodeURIComponent(projectId)}/runs/${encodeURIComponent(runId)}/cancel`, {
      method: "POST",
    }),
  runFirst: (projectId: string, runId: string) =>
    req<RunRecord>(`/api/p/${encodeURIComponent(projectId)}/runs/${encodeURIComponent(runId)}/run-first`, {
      method: "POST",
    }),
  archiveRun: (projectId: string, runId: string, archived: boolean) =>
    req<RunRecord>(`/api/p/${encodeURIComponent(projectId)}/runs/${encodeURIComponent(runId)}/archive`, {
      method: "POST",
      body: JSON.stringify({ archived }),
    }),
  removeWorktree: (projectId: string, runId: string) =>
    req<{ ok: boolean }>(`/api/p/${encodeURIComponent(projectId)}/runs/${encodeURIComponent(runId)}/remove-worktree`, {
      method: "POST",
    }),
  createDraftPR: (projectId: string, runId: string, dryRun: boolean) =>
    req<{ url: string }>(`/api/p/${encodeURIComponent(projectId)}/runs/${encodeURIComponent(runId)}/pr`, {
      method: "POST",
      body: JSON.stringify({ dryRun }),
    }),
  pickVariant: (projectId: string, groupId: string, runId: string) =>
    req<RunRecord>(`/api/p/${encodeURIComponent(projectId)}/groups/${encodeURIComponent(groupId)}/pick`, {
      method: "POST",
      body: JSON.stringify({ runId }),
    }),
  getDiff: async (projectId: string, runId: string): Promise<string> => {
    const token = localStorage.getItem("homonto_factory_token") || "";
    const headers: Record<string, string> = {};
    if (token) headers["Authorization"] = `Bearer ${token}`;
    const res = await fetch(
      `/api/p/${encodeURIComponent(projectId)}/runs/${encodeURIComponent(runId)}/diff`,
      { headers }
    );
    if (!res.ok) throw new Error(`${res.status} ${res.statusText}`);
    return await res.text();
  },
};

export function sseUrl(path: string): string {
  const token = localStorage.getItem("homonto_factory_token") || "";
  if (!token) return path;
  const sep = path.includes("?") ? "&" : "?";
  return `${path}${sep}token=${encodeURIComponent(token)}`;
}
