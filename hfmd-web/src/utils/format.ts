import dayjs from 'dayjs';

const SIZE_UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];

/**
 * 将字节数格式化为人类可读的大小，例如 123456789 -> "117.74 MB"。
 * 非法或负数返回 "-"。
 */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) {
    return '-';
  }
  if (bytes === 0) {
    return '0 B';
  }
  let value = bytes;
  let unitIndex = 0;
  while (value >= 1024 && unitIndex < SIZE_UNITS.length - 1) {
    value /= 1024;
    unitIndex += 1;
  }
  const digits = unitIndex === 0 ? 0 : value >= 100 ? 1 : 2;
  return `${value.toFixed(digits)} ${SIZE_UNITS[unitIndex]}`;
}

/**
 * 格式化文件大小，0 或未知时显示"未知"（解析预览等场景）。
 */
export function formatSize(bytes: number): string {
  return Number.isFinite(bytes) && bytes > 0 ? formatBytes(bytes) : '未知';
}

/**
 * 格式化下载速度，非正数显示 "-"。
 */
export function formatSpeed(bytesPerSecond: number): string {
  if (!Number.isFinite(bytesPerSecond) || bytesPerSecond <= 0) {
    return '-';
  }
  return `${formatBytes(bytesPerSecond)}/s`;
}

/**
 * 将 RFC3339 时间格式化为本地时间，空值或非法值显示 "-"。
 */
export function formatTime(value: string | null | undefined): string {
  if (!value) {
    return '-';
  }
  const date = dayjs(value);
  return date.isValid() ? date.format('YYYY-MM-DD HH:mm:ss') : '-';
}

/**
 * 将 0 ~ 1 的进度换算成 0 ~ 100 的整数百分比。
 */
export function progressPercent(progress: number): number {
  if (!Number.isFinite(progress)) {
    return 0;
  }
  const clamped = Math.min(1, Math.max(0, progress));
  return Math.round(clamped * 100);
}
