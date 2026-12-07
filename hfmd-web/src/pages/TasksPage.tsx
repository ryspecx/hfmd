import {
  CheckCircleOutlined,
  CloudDownloadOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
  UnorderedListOutlined,
} from '@ant-design/icons';
import { Alert, Button, Card, Col, Input, Row, Select, Space, Typography } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { getErrorMessage, listTasks } from '../api';
import TaskTable, { TASK_STATUS_OPTIONS } from '../components/TaskTable';
import type { Task, TaskStatus } from '../types';
import { formatBytes } from '../utils/format';

/** 任务列表轮询间隔（毫秒） */
const POLL_INTERVAL = 1000;

interface TasksPageProps {
  /** 跳转到新建任务页 */
  onGoNewTask: () => void;
}

interface StatItem {
  key: string;
  label: string;
  value: string | number;
  icon: ReactNode;
  tone: 'blue' | 'violet' | 'green' | 'amber';
}

/**
 * 任务列表页：任务概览统计与下载任务管理。
 */
export default function TasksPage({ onGoNewTask }: TasksPageProps) {
  const [tasks, setTasks] = useState<Task[]>([]);
  const [loading, setLoading] = useState(true);
  const [pollError, setPollError] = useState<string | null>(null);
  const [keyword, setKeyword] = useState('');
  const [statusFilter, setStatusFilter] = useState<TaskStatus[]>([]);

  /** 立即刷新任务列表（供操作后调用） */
  const refreshTasks = useCallback(async () => {
    try {
      const list = await listTasks();
      setTasks(list);
      setPollError(null);
    } catch (err) {
      setPollError(getErrorMessage(err));
    }
  }, []);

  // 每 1 秒轮询任务列表；轮询失败只保留一条提示，避免重复弹窗
  useEffect(() => {
    let disposed = false;
    let timer: number | undefined;

    const tick = async () => {
      try {
        const list = await listTasks();
        if (!disposed) {
          setTasks(list);
          setPollError(null);
        }
      } catch (err) {
        if (!disposed) {
          setPollError(getErrorMessage(err));
        }
      } finally {
        if (!disposed) {
          setLoading(false);
          timer = window.setTimeout(() => void tick(), POLL_INTERVAL);
        }
      }
    };

    void tick();
    return () => {
      disposed = true;
      if (timer !== undefined) {
        window.clearTimeout(timer);
      }
    };
  }, []);

  const stats = useMemo<StatItem[]>(() => {
    const downloading = tasks.filter((task) => task.status === 'downloading').length;
    const completed = tasks.filter((task) => task.status === 'completed').length;
    const downloaded = tasks.reduce((sum, task) => sum + (task.downloaded || 0), 0);
    return [
      {
        key: 'total',
        label: '任务总数',
        value: tasks.length,
        icon: <UnorderedListOutlined />,
        tone: 'blue',
      },
      {
        key: 'downloading',
        label: '下载中',
        value: downloading,
        icon: <CloudDownloadOutlined />,
        tone: 'violet',
      },
      {
        key: 'completed',
        label: '已完成',
        value: completed,
        icon: <CheckCircleOutlined />,
        tone: 'green',
      },
      {
        key: 'volume',
        label: '已下载数据',
        value: formatBytes(downloaded),
        icon: <CloudDownloadOutlined />,
        tone: 'amber',
      },
    ];
  }, [tasks]);

  /** 按名称关键字与状态筛选后的任务列表 */
  const filteredTasks = useMemo(() => {
    const key = keyword.trim().toLowerCase();
    return tasks.filter((task) => {
      const matchName =
        !key ||
        task.name.toLowerCase().includes(key) ||
        (task.fileName || '').toLowerCase().includes(key);
      const matchStatus = statusFilter.length === 0 || statusFilter.includes(task.status);
      return matchName && matchStatus;
    });
  }, [tasks, keyword, statusFilter]);

  const hasFilter = keyword.trim() !== '' || statusFilter.length > 0;

  return (
    <Space orientation="vertical" size={20} style={{ width: '100%' }}>
      <Row gutter={[16, 16]}>
        {stats.map((item) => (
          <Col key={item.key} xs={12} lg={6}>
            <Card className="hf-card hf-stat-card" variant="borderless">
              <div className={`hf-stat-icon hf-tone-${item.tone}`}>{item.icon}</div>
              <div className="hf-stat-body">
                <Typography.Text type="secondary" className="hf-stat-label">
                  {item.label}
                </Typography.Text>
                <div className="hf-stat-value">{item.value}</div>
              </div>
            </Card>
          </Col>
        ))}
      </Row>

      <Card
        className="hf-card"
        variant="borderless"
        title="全部任务"
        extra={
          <Space size={8}>
            <Typography.Text type="secondary" className="hf-card-subtitle">
              {hasFilter ? `${filteredTasks.length} / ${tasks.length} 个任务` : `${tasks.length} 个任务`}
            </Typography.Text>
            <Button size="small" icon={<ReloadOutlined />} onClick={() => void refreshTasks()}>
              刷新
            </Button>
            <Button size="small" type="primary" icon={<PlusOutlined />} onClick={onGoNewTask}>
              新建任务
            </Button>
          </Space>
        }
        styles={{ body: { padding: 0 } }}
      >
        <div className="hf-table-toolbar">
          <Input
            allowClear
            prefix={<SearchOutlined />}
            placeholder="搜索任务名称"
            value={keyword}
            onChange={(event) => setKeyword(event.target.value)}
            style={{ width: 260 }}
          />
          <Select
            mode="multiple"
            allowClear
            maxTagCount="responsive"
            placeholder="按状态筛选"
            options={TASK_STATUS_OPTIONS}
            value={statusFilter}
            onChange={setStatusFilter}
            style={{ minWidth: 220, maxWidth: 360 }}
          />
        </div>
        {pollError ? (
          <Alert
            className="hf-poll-alert"
            type="warning"
            showIcon
            title={`任务列表刷新失败：${pollError}`}
          />
        ) : null}
        <TaskTable
          tasks={filteredTasks}
          loading={loading}
          hasFilter={hasFilter}
          onRefresh={refreshTasks}
          onGoNewTask={onGoNewTask}
        />
      </Card>
    </Space>
  );
}
