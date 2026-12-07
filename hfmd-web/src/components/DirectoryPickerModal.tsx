import { FolderOutlined, HomeOutlined } from '@ant-design/icons';
import { Alert, Breadcrumb, Button, Empty, Modal, Space, Spin, Typography } from 'antd';
import { useCallback, useEffect, useRef, useState } from 'react';
import { getErrorMessage, listDir } from '../api';
import type { DirEntry } from '../types';

interface DirectoryPickerModalProps {
  open: boolean;
  /** 打开时展示的初始目录，为空则展示服务端默认目录（通常为用户主目录） */
  initialPath: string;
  onCancel: () => void;
  onSelect: (path: string) => void;
}

interface Crumb {
  name: string;
  path: string;
}

/** 根据绝对路径生成面包屑数据 */
function buildCrumbs(path: string): Crumb[] {
  const segments = path.split('/').filter(Boolean);
  return [
    { name: '根目录', path: '/' },
    ...segments.map((segment, index) => ({
      name: segment,
      path: `/${segments.slice(0, index + 1).join('/')}`,
    })),
  ];
}

/**
 * 目录选择弹窗：通过 GET /api/fs 逐级浏览并选中当前目录。
 */
export default function DirectoryPickerModal({
  open,
  initialPath,
  onCancel,
  onSelect,
}: DirectoryPickerModalProps) {
  const [path, setPath] = useState('');
  const [parent, setParent] = useState('');
  const [dirs, setDirs] = useState<DirEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const requestIdRef = useRef(0);

  const load = useCallback(async (target: string) => {
    const requestId = requestIdRef.current + 1;
    requestIdRef.current = requestId;
    setLoading(true);
    setError(null);
    try {
      const data = await listDir(target);
      if (requestId !== requestIdRef.current) {
        return;
      }
      setPath(data.path);
      setParent(data.parent ?? '');
      setDirs(Array.isArray(data.dirs) ? data.dirs : []);
    } catch (err) {
      if (requestId === requestIdRef.current) {
        setError(getErrorMessage(err));
      }
    } finally {
      if (requestId === requestIdRef.current) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    if (open) {
      void load(initialPath);
    }
  }, [open, initialPath, load]);

  const crumbs = buildCrumbs(path);

  return (
    <Modal
      open={open}
      title="选择模型根路径"
      width={560}
      onCancel={onCancel}
      footer={[
        <Button key="cancel" onClick={onCancel}>
          取消
        </Button>,
        <Button key="select" type="primary" disabled={!path} onClick={() => onSelect(path)}>
          选择当前目录
        </Button>,
      ]}
    >
      <Space orientation="vertical" size={12} style={{ width: '100%' }}>
        <Space wrap size={8} className="hf-picker-toolbar">
          <Button
            size="small"
            icon={<HomeOutlined />}
            onClick={() => void load('')}
            disabled={loading}
          >
            主目录
          </Button>
          <Button
            size="small"
            onClick={() => void load(parent)}
            disabled={!parent || loading}
          >
            上一级
          </Button>
          <Breadcrumb
            items={crumbs.map((crumb, index) => ({
              title:
                index === crumbs.length - 1 ? (
                  <span>{crumb.name}</span>
                ) : (
                  <Typography.Link onClick={() => void load(crumb.path)}>
                    {crumb.name}
                  </Typography.Link>
                ),
            }))}
          />
        </Space>

        <Typography.Text type="secondary" className="hf-picker-path">
          当前目录：{path || '-'}
        </Typography.Text>

        {error ? <Alert type="error" showIcon message={error} /> : null}

        <Spin spinning={loading}>
          <div className="hf-dir-list">
            {dirs.length > 0 ? (
              dirs.map((dir) => (
                <div
                  key={dir.path}
                  className="hf-dir-item"
                  role="button"
                  tabIndex={0}
                  onClick={() => void load(dir.path)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      void load(dir.path);
                    }
                  }}
                >
                  <FolderOutlined className="hf-dir-icon" />
                  <span>{dir.name}</span>
                </div>
              ))
            ) : (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={loading ? '加载中...' : '该目录下没有子目录'}
              />
            )}
          </div>
        </Spin>
      </Space>
    </Modal>
  );
}
