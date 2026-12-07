import {
  DeleteOutlined,
  InfoCircleOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  StopOutlined,
} from '@ant-design/icons';
import {
  App,
  Button,
  Descriptions,
  Empty,
  Popconfirm,
  Popover,
  Progress,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import type { TableColumnsType } from 'antd';
import { useState } from 'react';
import {
  cancelTask,
  deleteTask,
  getErrorMessage,
  pauseTask,
  startTask,
} from '../api';
import type { Task, TaskStatus } from '../types';
import { formatBytes, formatSize, formatSpeed, formatTime, progressPercent } from '../utils/format';

interface TaskTableProps {
  tasks: Task[];
  loading: boolean;
  /** 操作后立即刷新任务列表 */
  onRefresh: () => Promise<void> | void;
  /** 空列表时跳转到新建任务页 */
  onGoNewTask: () => void;
  /** 当前是否处于检索/筛选状态 */
  hasFilter?: boolean;
}

interface StatusMeta {
  label: string;
  color: string;
  order: number;
}

const STATUS_META: Record<TaskStatus, StatusMeta> = {
  pending: { label: '待下载', color: 'default', order: 0 },
  downloading: { label: '下载中', color: 'processing', order: 1 },
  paused: { label: '已暂停', color: 'warning', order: 2 },
  error: { label: '失败', color: 'error', order: 3 },
  canceled: { label: '已取消', color: 'default', order: 4 },
  completed: { label: '已完成', color: 'success', order: 5 },
};

/** 可点击"下载"的状态 */
const STARTABLE_STATUSES: TaskStatus[] = ['pending', 'paused', 'error', 'canceled'];

/** 状态下拉选项（任务列表筛选用） */
export const TASK_STATUS_OPTIONS = (Object.keys(STATUS_META) as TaskStatus[]).map((value) => ({
  value,
  label: STATUS_META[value].label,
}));

function statusMeta(status: TaskStatus): StatusMeta {
  return STATUS_META[status] ?? { label: status, color: 'default', order: 99 };
}

function progressStatusOf(status: TaskStatus): 'normal' | 'active' | 'success' | 'exception' {
  switch (status) {
    case 'downloading':
      return 'active';
    case 'completed':
      return 'success';
    case 'error':
      return 'exception';
    default:
      return 'normal';
  }
}

/**
 * 任务详情：展示模型解析信息，便于区分同名任务。
 */
function TaskDetail({ task }: { task: Task }) {
  return (
    <div className="hf-task-detail">
      <Descriptions
        column={1}
        size="small"
        colon={false}
        items={[
          { key: 'name', label: '任务名称', children: task.name },
          { key: 'fileName', label: '文件名', children: task.fileName || '-' },
          { key: 'size', label: '文件大小', children: formatSize(task.size) },
          {
            key: 'sourceUrl',
            label: '模型源地址',
            children: (
              <Typography.Text copyable={{ text: task.sourceUrl }} className="hf-break">
                {task.sourceUrl}
              </Typography.Text>
            ),
          },
          {
            key: 'downloadUrl',
            label: '下载地址',
            children: (
              <Typography.Text copyable={{ text: task.downloadUrl }} className="hf-break">
                {task.downloadUrl}
              </Typography.Text>
            ),
          },
          { key: 'filePath', label: '保存路径', children: <span className="hf-break">{task.filePath}</span> },
          { key: 'createdAt', label: '创建时间', children: formatTime(task.createdAt) },
        ]}
      />
    </div>
  );
}

/**
 * 任务列表：展示进度、速度、状态并提供下载 / 暂停 / 取消 / 删除操作。
 */
export default function TaskTable({ tasks, loading, onRefresh, onGoNewTask, hasFilter = false }: TaskTableProps) {
  const { message } = App.useApp();
  const [actionKey, setActionKey] = useState<string | null>(null);

  const runAction = async (key: string, action: () => Promise<unknown>, successText: string) => {
    setActionKey(key);
    try {
      await action();
      message.success(successText);
      await onRefresh();
    } catch (err) {
      message.error(getErrorMessage(err));
    } finally {
      setActionKey(null);
    }
  };

  const columns: TableColumnsType<Task> = [
    {
      title: 'ID',
      key: 'index',
      width: 64,
      align: 'center',
      // 行序：按当前展示顺序从 1 开始编号，与任务唯一 ID 无关
      render: (_: unknown, __: Task, index: number) => index + 1,
    },
    {
      title: '任务名称',
      dataIndex: 'name',
      key: 'name',
      width: 180,
      ellipsis: true,
      sorter: (a, b) => a.name.localeCompare(b.name, 'zh-Hans-CN'),
      render: (name: string, task) => (
        <Tooltip title={task.fileName || name}>
          <Typography.Text>{name}</Typography.Text>
        </Tooltip>
      ),
    },
    {
      title: '大小',
      dataIndex: 'size',
      key: 'size',
      width: 90,
      render: (size: number) => formatSize(size),
    },
    {
      title: '进度',
      dataIndex: 'progress',
      key: 'progress',
      width: 190,
      render: (_: number, task) => (
        <div className="hf-progress">
          <Progress
            percent={task.status === 'completed' ? 100 : progressPercent(task.progress)}
            size="small"
            status={progressStatusOf(task.status)}
          />
          <Typography.Text type="secondary" className="hf-progress-meta">
            {formatBytes(task.downloaded)} /{' '}
            {task.size > 0 ? formatBytes(task.size) : '未知'}
          </Typography.Text>
        </div>
      ),
    },
    {
      title: '速度',
      dataIndex: 'speed',
      key: 'speed',
      width: 100,
      render: (speed: number, task) =>
        task.status === 'downloading' ? formatSpeed(speed) : '-',
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 100,
      sorter: (a, b) => statusMeta(a.status).order - statusMeta(b.status).order,
      render: (status: TaskStatus, task) => {
        const meta = statusMeta(status);
        const tag = <Tag color={meta.color}>{meta.label}</Tag>;
        if (status === 'error' && task.error) {
          return <Tooltip title={task.error}>{tag}</Tooltip>;
        }
        return tag;
      },
    },
    {
      title: '详情',
      key: 'detail',
      width: 90,
      align: 'center',
      render: (_, task) => (
        <Popover
          title="模型信息"
          trigger={['hover', 'click']}
          placement="right"
          content={<TaskDetail task={task} />}
        >
          <Button type="link" size="small" icon={<InfoCircleOutlined />}>
            详情
          </Button>
        </Popover>
      ),
    },
    {
      title: '时间',
      key: 'time',
      width: 180,
      defaultSortOrder: 'ascend',
      sorter: (a, b) => Date.parse(a.createdAt) - Date.parse(b.createdAt),
      render: (_, task) => (
        <div className="hf-time-cell">
          <span>
            <em>创建</em>
            {formatTime(task.createdAt)}
          </span>
          <span>
            <em>完成</em>
            {formatTime(task.completedAt)}
          </span>
        </div>
      ),
    },
    {
      title: '操作',
      key: 'actions',
      width: 170,
      render: (_, task) => {
        const startLoading = actionKey === `${task.id}:start`;
        const pauseLoading = actionKey === `${task.id}:pause`;
        const cancelLoading = actionKey === `${task.id}:cancel`;
        const deleteLoading = actionKey === `${task.id}:delete`;

        return (
          <Space size={4} wrap>
            {STARTABLE_STATUSES.includes(task.status) ? (
              <Button
                type="link"
                size="small"
                icon={<PlayCircleOutlined />}
                loading={startLoading}
                onClick={() =>
                  void runAction(`${task.id}:start`, () => startTask(task.id), '已开始下载')
                }
              >
                下载
              </Button>
            ) : null}
            {task.status === 'downloading' ? (
              <Button
                type="link"
                size="small"
                icon={<PauseCircleOutlined />}
                loading={pauseLoading}
                onClick={() =>
                  void runAction(`${task.id}:pause`, () => pauseTask(task.id), '已暂停下载')
                }
              >
                暂停
              </Button>
            ) : null}
            {task.status === 'downloading' ? (
              <Button
                type="link"
                size="small"
                icon={<StopOutlined />}
                loading={cancelLoading}
                onClick={() =>
                  void runAction(`${task.id}:cancel`, () => cancelTask(task.id), '已取消下载')
                }
              >
                取消
              </Button>
            ) : null}
            <Popconfirm
              title="确定删除该任务吗？"
              description="已完成文件不会被删除"
              okText="删除"
              cancelText="取消"
              okButtonProps={{ danger: true }}
              onConfirm={() =>
                void runAction(`${task.id}:delete`, () => deleteTask(task.id), '任务已删除')
              }
            >
              <Button
                type="link"
                size="small"
                danger
                icon={<DeleteOutlined />}
                loading={deleteLoading}
              >
                删除
              </Button>
            </Popconfirm>
          </Space>
        );
      },
    },
  ];

  return (
    <Table<Task>
      className="hf-task-table"
      rowKey="id"
      columns={columns}
      dataSource={tasks}
      loading={loading}
      pagination={false}
      scroll={{ x: 1164 }}
      locale={{
        emptyText: hasFilter ? (
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description={
              <Space orientation="vertical" size={6}>
                <span>没有符合条件的任务</span>
                <Typography.Text type="secondary">
                  请调整任务名称关键字或状态筛选条件
                </Typography.Text>
              </Space>
            }
          />
        ) : (
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description={
              <Space orientation="vertical" size={6}>
                <span>暂无下载任务</span>
                <Typography.Text type="secondary">
                  前往「新建任务」页面添加模型下载地址
                </Typography.Text>
                <Button type="primary" ghost size="small" onClick={onGoNewTask}>
                  新建任务
                </Button>
              </Space>
            }
          />
        ),
      }}
    />
  );
}
