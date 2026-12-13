import Alpine from "alpinejs";
import { api, sseUrl } from "./api";
import type { ProjectEntry, RunEvent, RunRecord, RunStatus, WorkflowDef } from "./types";
import "./styles.css";

interface CockpitState {
  dark: boolean;
  loading: boolean;
  error: string;
  runners: string[];
  projects: ProjectEntry[];
  projectId: string;
  workflows: WorkflowDef[];
  runs: RunRecord[];
  selectedRunId: string;
  events: RunEvent[];
  diffText: string;
  mainTab: "log" | "diff" | "variants" | "workflows";
  listFilter: "active" | "archived";
  // Composer
  taskText: string;
  workflow: string;
  runner: string;
  model: string;
  variants: number;
  dryRun: boolean;
  submitting: boolean;
  // Add project dialog
  showAddProject: boolean;
  newProjectPath: string;

  globalSSE: EventSource | null;
  runSSE: EventSource | null;

  init(): Promise<void>;
  toggleTheme(): void;
  selectProject(id: string): Promise<void>;
  addProject(): Promise<void>;
  submitTask(): Promise<void>;
  selectRun(id: string): Promise<void>;
  loadDiff(): Promise<void>;
  cancelSelected(): Promise<void>;
  runFirstSelected(): Promise<void>;
  archiveSelected(archived: boolean): Promise<void>;
  removeWorktreeSelected(): Promise<void>;
  createDraftPR(): Promise<void>;
  pickWinner(groupId: string, runId: string): Promise<void>;
  connectGlobalSSE(): void;
  connectRunSSE(runId: string): void;
  readonly selectedRun: RunRecord | null;
  readonly needsYouRuns: RunRecord[];
  readonly workingRuns: RunRecord[];
  readonly recentRuns: RunRecord[];
  readonly archivedRuns: RunRecord[];
  readonly variantGroupRuns: RunRecord[];
  statusBadgeClass(status: RunStatus): string;
  formatTime(iso?: string): string;
}

function cockpitData(): CockpitState {
  return {
    dark: localStorage.getItem("homonto_theme") === "dark",
    loading: true,
    error: "",
    runners: ["mock"],
    projects: [],
    projectId: "",
    workflows: [],
    runs: [],
    selectedRunId: "",
    events: [],
    diffText: "",
    mainTab: "log",
    listFilter: "active",
    taskText: "",
    workflow: "quick",
    runner: "mock",
    model: "",
    variants: 1,
    dryRun: false,
    submitting: false,
    showAddProject: false,
    newProjectPath: "",
    globalSSE: null,
    runSSE: null,

    async init() {
      document.documentElement.classList.toggle("dark", this.dark);
      try {
        const health = await api.health();
        this.runners = health.runners;
        this.runner = health.defaultRunner || "mock";
        this.dryRun = health.dryRun;
        this.projects = await api.listProjects();
        if (this.projects.length > 0) {
          await this.selectProject(this.projects[0].id);
        }
        this.connectGlobalSSE();
      } catch (e) {
        this.error = e instanceof Error ? e.message : String(e);
      } finally {
        this.loading = false;
      }
    },

    toggleTheme() {
      this.dark = !this.dark;
      localStorage.setItem("homonto_theme", this.dark ? "dark" : "light");
      document.documentElement.classList.toggle("dark", this.dark);
    },

    async selectProject(id: string) {
      this.projectId = id;
      this.selectedRunId = "";
      this.events = [];
      this.diffText = "";
      try {
        const [wfs, runs] = await Promise.all([
          api.listWorkflows(id),
          api.listRuns(id),
        ]);
        this.workflows = wfs || [];
        this.runs = runs || [];
        if (this.runs.length > 0) {
          await this.selectRun(this.runs[0].id);
        }
      } catch (e) {
        this.error = e instanceof Error ? e.message : String(e);
      }
    },

    async addProject() {
      if (!this.newProjectPath.trim()) return;
      this.error = "";
      try {
        const entry = await api.addProject(this.newProjectPath.trim());
        this.projects = await api.listProjects();
        this.newProjectPath = "";
        this.showAddProject = false;
        await this.selectProject(entry.id);
      } catch (e) {
        this.error = e instanceof Error ? e.message : String(e);
      }
    },

    async submitTask() {
      if (!this.projectId || !this.taskText.trim() || this.submitting) return;
      this.submitting = true;
      this.error = "";
      try {
        const created = await api.submitRun(this.projectId, {
          task: this.taskText.trim(),
          workflow: this.workflow,
          runner: this.runner,
          model: this.model.trim(),
          variants: Number(this.variants),
          dryRun: this.dryRun,
        });
        this.taskText = "";
        for (const r of created) {
          if (!this.runs.some((x) => x.id === r.id)) {
            this.runs.unshift(r);
          }
        }
        if (created.length > 0) {
          await this.selectRun(created[0].id);
        }
      } catch (e) {
        this.error = e instanceof Error ? e.message : String(e);
      } finally {
        this.submitting = false;
      }
    },

    async selectRun(id: string) {
      this.selectedRunId = id;
      this.events = [];
      this.diffText = "";
      this.connectRunSSE(id);
      if (this.mainTab === "diff") {
        await this.loadDiff();
      }
    },

    async loadDiff() {
      if (!this.projectId || !this.selectedRunId) return;
      try {
        this.diffText = await api.getDiff(this.projectId, this.selectedRunId);
      } catch (e) {
        this.diffText = e instanceof Error ? e.message : String(e);
      }
    },

    async cancelSelected() {
      if (!this.selectedRun) return;
      await api.cancelRun(this.projectId, this.selectedRun.id);
    },

    async runFirstSelected() {
      if (!this.selectedRun) return;
      await api.runFirst(this.projectId, this.selectedRun.id);
    },

    async archiveSelected(archived: boolean) {
      if (!this.selectedRun) return;
      const updated = await api.archiveRun(this.projectId, this.selectedRun.id, archived);
      this.runs = this.runs.map((r) => (r.id === updated.id ? updated : r));
    },

    async removeWorktreeSelected() {
      if (!this.selectedRun) return;
      await api.removeWorktree(this.projectId, this.selectedRun.id);
    },

    async createDraftPR() {
      if (!this.selectedRun) return;
      this.error = "";
      try {
        await api.createDraftPR(this.projectId, this.selectedRun.id, this.dryRun);
      } catch (e) {
        this.error = e instanceof Error ? e.message : String(e);
      }
    },

    async pickWinner(groupId: string, runId: string) {
      this.error = "";
      try {
        await api.pickVariant(this.projectId, groupId, runId);
        this.runs = (await api.listRuns(this.projectId)) || [];
        await this.selectRun(runId);
      } catch (e) {
        this.error = e instanceof Error ? e.message : String(e);
      }
    },

    connectGlobalSSE() {
      if (this.globalSSE) this.globalSSE.close();
      const es = new EventSource(sseUrl("/api/events"));
      es.addEventListener("run", (ev) => {
        const rec = JSON.parse((ev as MessageEvent).data) as RunRecord;
        if (rec.projectId !== this.projectId) return;
        const idx = this.runs.findIndex((r) => r.id === rec.id);
        if (idx >= 0) {
          this.runs.splice(idx, 1, rec);
        } else {
          this.runs.unshift(rec);
        }
      });
      es.addEventListener("run-deleted", (ev) => {
        const payload = JSON.parse((ev as MessageEvent).data) as { projectId: string; id: string };
        if (payload.projectId !== this.projectId) return;
        this.runs = this.runs.filter((r) => r.id !== payload.id);
      });
      this.globalSSE = es;
    },

    connectRunSSE(runId: string) {
      if (this.runSSE) this.runSSE.close();
      if (!this.projectId || !runId) return;
      const seenSeq = new Set<number>();
      const es = new EventSource(
        sseUrl(`/api/p/${encodeURIComponent(this.projectId)}/runs/${encodeURIComponent(runId)}/events`)
      );
      es.addEventListener("run-event", (ev) => {
        const item = JSON.parse((ev as MessageEvent).data) as RunEvent;
        if (item.seq && seenSeq.has(item.seq)) return;
        if (item.seq) seenSeq.add(item.seq);
        this.events.push(item);
      });
      es.addEventListener("run", (ev) => {
        const rec = JSON.parse((ev as MessageEvent).data) as RunRecord;
        const idx = this.runs.findIndex((r) => r.id === rec.id);
        if (idx >= 0) this.runs.splice(idx, 1, rec);
      });
      this.runSSE = es;
    },

    get selectedRun(): RunRecord | null {
      return this.runs.find((r) => r.id === this.selectedRunId) || null;
    },
    get needsYouRuns(): RunRecord[] {
      return this.runs.filter((r) => !r.archived && (r.status === "review" || r.status === "waiting"));
    },
    get workingRuns(): RunRecord[] {
      return this.runs.filter((r) => !r.archived && (r.status === "running" || r.status === "queued"));
    },
    get recentRuns(): RunRecord[] {
      return this.runs.filter(
        (r) => !r.archived && (r.status === "done" || r.status === "failed" || r.status === "cancelled")
      );
    },
    get archivedRuns(): RunRecord[] {
      return this.runs.filter((r) => !!r.archived);
    },
    get variantGroupRuns(): RunRecord[] {
      if (!this.selectedRun?.groupId) return [];
      return this.runs.filter((r) => r.groupId === this.selectedRun?.groupId);
    },

    statusBadgeClass(status: RunStatus): string {
      switch (status) {
        case "running":
          return "bg-blue-500/15 text-blue-600 dark:text-blue-400 border-blue-500/30";
        case "queued":
          return "bg-amber-500/15 text-amber-600 dark:text-amber-400 border-amber-500/30";
        case "review":
        case "waiting":
          return "bg-violet-500/15 text-violet-600 dark:text-violet-400 border-violet-500/30";
        case "done":
          return "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/30";
        case "failed":
          return "bg-red-500/15 text-red-600 dark:text-red-400 border-red-500/30";
        default:
          return "bg-zinc-500/15 text-zinc-600 dark:text-zinc-400 border-zinc-500/30";
      }
    },

    formatTime(iso?: string): string {
      if (!iso) return "";
      const d = new Date(iso);
      return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
    },
  };
}

Alpine.data("cockpit", cockpitData);
Alpine.start();
