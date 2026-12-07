/** 应用与任务相关的后端数据结构（与 Go 后端 API 契约保持一致） */

/** 前端功能页标识 */
export type PageKey = 'tasks' | 'new' | 'settings';

/** 任务状态 */
export type TaskStatus =
  | 'pending'
  | 'downloading'
  | 'paused'
  | 'completed'
  | 'canceled'
  | 'error';

/** 下载任务 */
export interface Task {
  id: number;
  name: string;
  sourceUrl: string;
  downloadUrl: string;
  storeDir: string;
  filePath: string;
  fileName: string;
  size: number;
  downloaded: number;
  /** 下载进度，取值范围 0 ~ 1 */
  progress: number;
  /** 字节每秒，未下载时为 0 */
  speed: number;
  status: TaskStatus;
  error: string;
  createdAt: string;
  completedAt: string | null;
}

/** GET /api/info 返回的应用信息 */
export interface AppInfo {
  version: string;
  author: string;
  repo: string;
  defaultModelRoot: string;
  platform: string;
}

/** 应用配置 */
export interface AppConfig {
  modelMirrorSource: string;
  modelRoot: string;
  defaultModelRoot: string;
  /** 历史上被后端接受的模型根路径 */
  pathHistory: string[];
}

/** 更新配置的请求体 */
export interface ConfigUpdate {
  modelMirrorSource: string;
  modelRoot: string;
}

/** GET /api/fs 返回的子目录 */
export interface DirEntry {
  name: string;
  path: string;
}

/** GET /api/fs 返回的目录列表 */
export interface DirListing {
  path: string;
  parent: string;
  dirs: DirEntry[];
}

/** POST /api/tasks/preview 返回的解析结果 */
export interface TaskPreview {
  fileName: string;
  downloadUrl: string;
  size: number;
  contentType: string;
  storeDir: string;
  filePath: string;
  taskName: string;
}

/** 创建任务的请求体 */
export interface CreateTaskInput {
  modelSource: string;
  targetDir?: string;
  taskName?: string;
}

/** 解析任务的请求体 */
export interface PreviewTaskInput {
  modelSource: string;
  targetDir?: string;
}

/** 返回单个任务的操作结果 */
export interface TaskResponse {
  task: Task;
}
