/// <reference types="vite/client" />

export interface SystemInfo {
  name: string;
  version: string;
  javaVersion: string;
}

export interface ToolInfo {
  id: string;
  name: string;
  category: string;
  description: string;
}

export interface TodoRecord {
  id: string;
  name: string;
  state: string;
  type?: string;
  labels?: string | null;
  remark?: string | null;
  createTime?: string | null;
  start?: string;
  end?: string;
}

export interface NoteRecord {
  id: string;
  content: string;
  date?: string | null;
  state: string;
}

export interface CommandRecord {
  id: string;
  cmd: string;
  tags?: string[] | null;
  alias?: string | null;
  remark?: string | null;
  frequency?: number | null;
  createTime?: string | null;
  updateTime?: string | null;
}

export interface TimerStatistics {
  day: string;
  cnt: number;
  total: number;
}

export interface ActionRecord {
  id: string;
  name: string;
  type: string;
  state: string;
  category?: string | null;
  labels?: string | null;
  refs?: string | null;
  remark?: string | null;
  start?: string | null;
  end?: string | null;
  duration?: number | null;
  createTime?: string | null;
  updateTime?: string | null;
}

export interface ActionComment {
  id: string;
  actionId: string;
  content: string;
  createTime?: string | null;
}

export interface ActionCheckList {
  id: string;
  actionId: string;
  content: string;
  first: number;
  last: number;
  current: number;
  createTime?: string | null;
  updateTime?: string | null;
}

export interface ActionRecordDetail {
  record: ActionRecord;
  comments: ActionComment[];
  checklists: ActionCheckList[];
  other?: unknown;
}

export interface HabitDefinition {
  id?: string;
  actionId?: string;
  category: "check" | "value";
  note?: string | null;
  unit?: string | null;
  freqNum?: number | null;
  freqDen?: number | null;
  question?: string | null;
  targetValue?: number | null;
  targetType?: "AtLeast" | "AtMost" | null;
}

export interface HabitRecord {
  action: ActionRecord;
  habit: HabitDefinition;
  checkLists: ActionCheckList[];
}

export interface PhotoAlbum {
  id: string;
  name: string;
  type: "MANUAL" | "SMART";
  sourceRoots: string;
  recursive: boolean;
  coverPhotoId?: string | null;
  status: string;
  createTime?: string | null;
  updateTime?: string | null;
}

export interface PhotoRecord {
  id: string;
  albumId: string;
  fileName: string;
  relativePath: string;
  sourcePath: string;
  mimeType?: string | null;
  sha256: string;
  size: number;
  width?: number | null;
  height?: number | null;
  takenAt?: string | null;
  metadataStatus: string;
  metadataJson?: string | null;
  status: string;
  trashedAt?: string | null;
  createTime?: string | null;
  updateTime?: string | null;
}

export interface ActionType {
  id: string;
  name: string;
  type: string;
}

export interface SearchResult<T> {
  type: string;
  id: string;
  title: string;
  score: number;
  data: T;
}

export interface ToolResult {
  result: string
}

export interface DimensionCount {
  name: string;
  count: number;
}

export interface ActionStatistics {
  total: number;
  statusCounts: DimensionCount[];
  categoryCounts: DimensionCount[];
  statusOptions: string[];
  categoryOptions: string[];
}

export interface PhotoStatistics {
  total: number;
  albumCount: number;
  statusCounts: DimensionCount[];
  categoryCounts: DimensionCount[];
  statusOptions: string[];
  categoryOptions: string[];
}

let baseUrl = import.meta.env.DEV ? "/proxy" : window.location.origin;

export function setBackendUrl(url: string) {
  baseUrl = url.replace(/\/+$/, "") || (import.meta.env.DEV ? "/proxy" : window.location.origin);
}

export function getBackendUrl() {
  return baseUrl;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${baseUrl}${path}`, {
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
    ...init,
  });

  if (!response.ok) {
    throw new Error(`Backend HTTP ${response.status}`);
  }

  const contentType = response.headers.get("content-type") ?? "";
  if (contentType.includes("application/json")) {
    return response.json() as Promise<T>;
  }

  return response.text() as unknown as T;
}

async function search<T>(query: string, type: string, actionType?: string): Promise<SearchResult<T>[]> {
  const params = new URLSearchParams({ q: query.trim(), type });
  if (actionType) params.set("actionType", actionType);
  return request<SearchResult<T>[]>(`/search?${params.toString()}`);
}

function normalizeTools(raw: string[]): ToolInfo[] {
  return raw.map((toolId) => ({
    id: toolId,
    name: toolId,
    category: "Tool",
    description: `The ${toolId} tool`,
  }));
}

export const api = {
  actionStatistics: async (year = "", state = "", category = ""): Promise<ActionStatistics> => {
    const params = new URLSearchParams();
    if (year) params.set("year", year);
    if (state) params.set("state", state);
    if (category) params.set("category", category);
    return request<ActionStatistics>(`/action/statistics/summary${params.size ? `?${params}` : ""}`);
  },
  actionPage: async (page = 1, size = 10, year = "", state = "", category = ""): Promise<ActionRecord[]> => {
    const params = new URLSearchParams({
      page: String(page),
      size: String(size),
    });
    if (year) params.set("year", year);
    if (state) params.set("state", state);
    if (category) params.set("category", category);
    return request<ActionRecord[]>(`/action?${params}`);
  },
  photoStatistics: async (year = "", status = "", category = ""): Promise<PhotoStatistics> => {
    const params = new URLSearchParams();
    if (year) params.set("year", year);
    if (status) params.set("state", status);
    if (category) params.set("category", category);
    return request<PhotoStatistics>(`/photo/statistics/summary${params.size ? `?${params}` : ""}`);
  },
  photoPage: async (page = 1, size = 10, year = "", status = "", category = ""): Promise<PhotoRecord[]> => {
    const params = new URLSearchParams({
      page: String(page),
      size: String(size),
    });
    if (year) params.set("year", year);
    if (status) params.set("state", status);
    if (category) params.set("category", category);
    return request<PhotoRecord[]>(`/photo/photos?${params}`);
  },
  photoAlbums: async (): Promise<PhotoAlbum[]> =>
    request<PhotoAlbum[]>("/photo/albums"),
  photoCreateAlbum: async (album: Partial<PhotoAlbum>): Promise<PhotoAlbum> =>
    request<PhotoAlbum>("/photo/albums", {
      method: "POST",
      body: JSON.stringify(album),
    }),
  photoUpdateAlbum: async (id: string, album: Partial<PhotoAlbum>): Promise<PhotoAlbum> =>
    request<PhotoAlbum>(`/photo/albums/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(album),
    }),
  photoDeleteAlbum: async (id: string): Promise<void> => {
    await request<void>(`/photo/albums/${encodeURIComponent(id)}`, {
      method: "DELETE",
    });
  },
  photoAlbumPhotos: async (id: string): Promise<PhotoRecord[]> =>
    request<PhotoRecord[]>(`/photo/albums/${encodeURIComponent(id)}/photos`),
  photoScanAlbum: async (id: string): Promise<Record<string, unknown>> =>
    request<Record<string, unknown>>(`/photo/albums/${encodeURIComponent(id)}/scan`, {
      method: "POST",
      body: "{}",
    }),
  photoTrash: async (id: string): Promise<void> => {
    await request<void>(`/photo/photos/${encodeURIComponent(id)}`, {
      method: "DELETE",
    });
  },
  photoRestore: async (id: string): Promise<void> => {
    await request<void>(`/photo/trash/${encodeURIComponent(id)}/restore`, {
      method: "POST",
    });
  },
  photoTrashList: async (): Promise<PhotoRecord[]> =>
    request<PhotoRecord[]>("/photo/trash/photos"),
  photoThumbnailUrl: (id: string): string =>
    `${baseUrl}/photo/photos/${encodeURIComponent(id)}/thumbnail`,
  photoContentUrl: (id: string): string =>
    `${baseUrl}/photo/photos/${encodeURIComponent(id)}/content`,
  systemInfo: async (): Promise<SystemInfo> => {
    await request<string[]>("/");
    return {
      name: "The Source Box",
      version: "local",
      javaVersion: "Java backend ready",
    };
  },
  tools: async (): Promise<ToolInfo[]> => {
    const raw = await request<string[]>("/");
    return normalizeTools(raw);
  },
  todoList: async (query = "", page = 1, size = 10): Promise<TodoRecord[]> => {
    if (query.trim()) {
      const results = await search<ActionRecord>(query, "action", "todo");
      const todos = results
        .map((result) => result.data)
        .filter((record) => record.type === "todo" && record.state === "todo")
        .map((record) => ({
          ...record,
          start: record.start ?? undefined,
          end: record.end ?? undefined,
        }));
      const pageSize = Math.max(size - 1, 1);
      const start = (page - 1) * pageSize;
      return todos.slice(start, start + size);
    }

    const params = new URLSearchParams({
      state: "todo",
      type: "todo",
      page: String(page),
      size: String(size),
    });
    return request<TodoRecord[]>(`/action?${params.toString()}`);
  },
  navigationLinks: async (): Promise<ActionRecord[]> => {
    const params = new URLSearchParams({
      state: "todo",
      labels: "link,nav",
      size: "50"
    });
    return request<ActionRecord[]>(`/action?${params.toString()}`);
  },
  todoCreate: async (todo: Partial<TodoRecord>): Promise<TodoRecord> => {
    const payload = {
      ...todo,
      state: todo.state ?? "todo",
      type: todo.type ?? "todo",
      start: todo.start ?? formatDateTime(new Date()),
      end: todo.end ?? formatDateTime(new Date()),
    };

    return request<TodoRecord>("/action", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
  todoUpdate: async (todo: TodoRecord): Promise<TodoRecord> => {
    return request<TodoRecord>("/action", {
      method: "POST",
      body: JSON.stringify({
        ...todo,
        type: todo.type ?? "todo",
        state: todo.state,
        start: todo.start ?? formatDateTime(new Date()),
        end: todo.end ?? formatDateTime(new Date()),
      }),
    });
  },
  todoDelete: async (id: string): Promise<void> => {
    await request<void>(`/action/${id}`, {
      method: "DELETE",
    });
  },
  habitList: async (query = "", page = 1, size = 10): Promise<ActionRecord[]> => {
    if (query.trim()) {
      const results = await search<ActionRecord>(query, "action", "habit");
      const habits = results
        .map((result) => result.data)
        .filter((record) => record.type === "habit");
      const pageSize = Math.max(size - 1, 1);
      const start = (page - 1) * pageSize;
      return habits.slice(start, start + size);
    }

    const params = new URLSearchParams({ type: "habit", page: String(page), size: String(size) });
    return request<ActionRecord[]>(`/action?${params.toString()}`);
  },
  habitSave: async (habitRecord: HabitRecord): Promise<ActionRecord> => {
    return request<ActionRecord>("/action/habit", {
      method: "POST",
      body: JSON.stringify(habitRecord),
    });
  },
  habitRecord: async (id: string): Promise<HabitRecord> => {
    return request<HabitRecord>(`/action/habit/${encodeURIComponent(id)}`);
  },
  habitValueSave: async (actionId: string, checklist: Partial<ActionCheckList>): Promise<ActionCheckList> => {
    return request<ActionCheckList>(`/action/habit/${encodeURIComponent(actionId)}`, {
      method: "POST",
      body: JSON.stringify(checklist),
    });
  },
  habitDelete: async (actionId: string): Promise<void> => {
    await request<void>(`/action/habit/${encodeURIComponent(actionId)}`, {
      method: "DELETE",
    });
  },
  bookList: async (
    query = "",
    category = "",
    page = 1,
    size = 10,
  ): Promise<ActionRecord[]> => {
    const params = new URLSearchParams({
      type: "book",
      page: String(page),
      size: String(size),
    });
    if (query.trim()) params.set("name", query.trim());
    if (category) params.set("category", category);
    return request<ActionRecord[]>(`/action?${params.toString()}`);
  },
  bookDownloadUrl: (id: string): string =>
    `${baseUrl}/action/book/download/${encodeURIComponent(id)}`,
  timerRecord: async (record: {
    name: string;
    state: string;
    type: string;
    remark: string;
    start: string;
    end: string;
    duration: number;
  }): Promise<TodoRecord> => {
    return request<TodoRecord>("/action", {
      method: "POST",
      body: JSON.stringify(record),
    });
  },
  timerStatistics: async (): Promise<TimerStatistics[]> => {
    return request<TimerStatistics[]>("/action/statistics/day/timer");
  },
  recordList: async (query = "", page = 1, size = 10): Promise<ActionRecord[]> => {
    if (query.trim()) {
      const results = await search<ActionRecord>(query, "action", "record");
      const records = results
        .map((result) => result.data)
        .filter((record) => record.type === "record");
      const pageSize = Math.max(size - 1, 1);
      const start = (page - 1) * pageSize;
      return records.slice(start, start + size);
    }

    const params = new URLSearchParams(query.trim().replace(/^\?/, ""));
    params.set("type", "record");
    params.set("page", String(page));
    params.set("size", String(size));
    return request<ActionRecord[]>(`/action?${params.toString()}`);
  },
  recordCandidates: async (name: string): Promise<ActionRecord[]> => {
    const params = new URLSearchParams({
      type: "record",
      name: name.trim(),
      page: "1",
      size: "10",
    });
    return request<ActionRecord[]>(`/action?${params.toString()}`);
  },
  recordSave: async (record: Partial<ActionRecord>): Promise<ActionRecord> => {
    return request<ActionRecord>("/action", {
      method: "POST",
      body: JSON.stringify({
        ...record,
        type: "record",
        state: record.state ?? "todo",
        labels: record.labels ?? "",
      }),
    });
  },
  recordDetail: async (id: string): Promise<ActionRecordDetail> => {
    return request<ActionRecordDetail>(`/action/${encodeURIComponent(id)}`);
  },
  actionTypes: async (type: string): Promise<ActionType[]> => {
    const query = new URLSearchParams({ type });
    return request<ActionType[]>(`/action/types?${query.toString()}`);
  },
  recordComments: async (id: string): Promise<ActionComment[]> => {
    return request<ActionComment[]>(`/action/comment/${encodeURIComponent(id)}`);
  },
  recordCommentAdd: async (id: string, content: string): Promise<ActionComment> => {
    return request<ActionComment>(`/action/comment/${encodeURIComponent(id)}`, {
      method: "POST",
      body: JSON.stringify({ content }),
    });
  },
  recordCheckLists: async (id: string): Promise<ActionCheckList[]> => {
    return request<ActionCheckList[]>(`/action/checklist/${encodeURIComponent(id)}`);
  },
  recordCheckListSave: async (actionId: string, checklist: Partial<ActionCheckList>): Promise<ActionCheckList> => {
    return request<ActionCheckList>(`/action/checklist/${encodeURIComponent(actionId)}`, {
      method: "POST",
      body: JSON.stringify(checklist),
    });
  },
  recordCheckListDelete: async (id: string): Promise<void> => {
    await request<void>(`/action/checklist/${encodeURIComponent(id)}`, {
      method: "DELETE",
    });
  },
  noteList: async (): Promise<NoteRecord[]> => {
    return request<NoteRecord[]>("/note/list");
  },
  noteSearch: async (query: string): Promise<NoteRecord[]> => {
    const results = await search<NoteRecord>(query, "note");
    return results.map((result) => result.data);
  },
  noteSave: async (note: Partial<NoteRecord>): Promise<NoteRecord> => {
    return request<NoteRecord>("/note/note", {
      method: "POST",
      body: JSON.stringify({
        ...note,
        date: note.date ?? formatDateTime(new Date()),
        state: note.state ?? "NORMAL",
      }),
    });
  },
  noteDelete: async (id: string): Promise<void> => {
    await request<void>(`/note/${id}`, {
      method: "DELETE",
    });
  },
  commandSearch: async (query = ""): Promise<CommandRecord[]> => {
    if (query.trim()) {
      const results = await search<CommandRecord>(query, "command");
      return results.map((result) => result.data);
    }

    const params = new URLSearchParams();
    return request<CommandRecord[]>(`/cmd/quick${params.toString() ? `?${params.toString()}` : ""}`);
  },
  commandSave: async (command: Partial<CommandRecord>): Promise<CommandRecord> => {
    return request<CommandRecord>("/cmd", {
      method: "POST",
      body: JSON.stringify({
        ...command,
        id: command.id ?? undefined,
        alias: command.alias ?? null,
        tags: command.tags ?? [],
        remark: command.remark ?? null,
        frequency: command.frequency ?? 0,
        createTime: command.createTime ?? formatDateTime(new Date()),
        updateTime: command.updateTime ?? formatDateTime(new Date()),
      }),
    });
  },
  commandDelete: async (id: string): Promise<void> => {
    await request<void>(`/cmd/${id}`, {
      method: "DELETE",
    });
  },
  htmlDownload: async (payload: Record<string, string>): Promise<string> => {
    return request<string>("/htmlDown", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
  convert: async (payload: Record<string, string>): Promise<ToolResult> => {
    return request<ToolResult>("/converts", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
};

function formatDateTime(date: Date) {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}
