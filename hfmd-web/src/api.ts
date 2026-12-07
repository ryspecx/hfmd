import type {
  AppConfig,
  AppInfo,
  ConfigUpdate,
  CreateTaskInput,
  DirListing,
  PreviewTaskInput,
  Task,
  TaskPreview,
  TaskResponse,
} from './types';

/** 后端 API 基础路径，开发环境由 Vite 代理到 Go 服务 */
const API_BASE = '/api';

/** 后端返回的错误，message 为后端给出的中文提示 */
export class ApiError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

/**
 * 统一请求封装：解析 JSON，并根据后端 {"error": "..."} 结构抛出 ApiError。
 */
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response;
  try {
    response = await fetch(`${API_BASE}${path}`, {
      headers: { 'Content-Type': 'application/json' },
      ...init,
    });
  } catch {
    throw new ApiError('无法连接后端服务，请确认服务已启动', 0);
  }

  if (!response.ok) {
    let message = `请求失败（HTTP ${response.status}）`;
    try {
      const data: unknown = await response.json();
      if (data && typeof data === 'object' && 'error' in data) {
        const { error } = data as { error?: unknown };
        if (typeof error === 'string' && error.trim() !== '') {
          message = error;
        }
      }
    } catch {
      // 响应体不是 JSON，使用默认提示
    }
    throw new ApiError(message, response.status);
  }

  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

/**
 * 从任意异常中提取可展示的中文错误信息。
 */
export function getErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return '未知错误，请稍后重试';
}

/** 获取应用信息（版本、作者、仓库、默认模型根路径） */
export function getInfo(): Promise<AppInfo> {
  return request<AppInfo>('/info');
}

/** 获取当前配置 */
export function getConfig(): Promise<AppConfig> {
  return request<AppConfig>('/config');
}

/** 保存配置，后端会校验镜像源与模型根路径 */
export function updateConfig(input: ConfigUpdate): Promise<AppConfig> {
  return request<AppConfig>('/config', {
    method: 'PUT',
    body: JSON.stringify(input),
  });
}

/** 浏览目录，path 为空时返回用户主目录 */
export function listDir(path: string): Promise<DirListing> {
  const query = path ? `?path=${encodeURIComponent(path)}` : '';
  return request<DirListing>(`/fs${query}`);
}

/** 解析模型信息（可能耗时十余秒，需展示加载状态） */
export function previewTask(input: PreviewTaskInput): Promise<TaskPreview> {
  return request<TaskPreview>('/tasks/preview', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

/** 创建下载任务 */
export async function createTask(input: CreateTaskInput): Promise<Task> {
  const data = await request<TaskResponse>('/tasks', {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return data.task;
}

/** 获取全部任务（按创建顺序） */
export async function listTasks(): Promise<Task[]> {
  const data = await request<{ tasks: Task[] }>('/tasks');
  return Array.isArray(data.tasks) ? data.tasks : [];
}

/** 开始 / 继续下载 */
export async function startTask(id: number): Promise<Task> {
  const data = await request<TaskResponse>(`/tasks/${id}/start`, { method: 'POST' });
  return data.task;
}

/** 暂停下载 */
export async function pauseTask(id: number): Promise<Task> {
  const data = await request<TaskResponse>(`/tasks/${id}/pause`, { method: 'POST' });
  return data.task;
}

/** 取消下载 */
export async function cancelTask(id: number): Promise<Task> {
  const data = await request<TaskResponse>(`/tasks/${id}/cancel`, { method: 'POST' });
  return data.task;
}

/** 删除任务（不会删除已下载的文件） */
export function deleteTask(id: number): Promise<{ message: string }> {
  return request<{ message: string }>(`/tasks/${id}`, { method: 'DELETE' });
}
