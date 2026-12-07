import {
  FileSearchOutlined,
  FolderOpenOutlined,
  PlusOutlined,
  SearchOutlined,
} from '@ant-design/icons';
import { App, Button, Card, Col, Descriptions, Input, Row, Space, Typography } from 'antd';
import { useState } from 'react';
import { createTask, getErrorMessage, previewTask } from '../api';
import type { TaskPreview } from '../types';
import { formatSize } from '../utils/format';

interface NewTaskPageProps {
  /** 当前模型根路径，用于提示相对路径的落点 */
  modelRoot: string;
}

const SOURCE_PLACEHOLDER =
  '例如：https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/blob/main/model_index.json';

/**
 * 将相对路径按模型根路径拼接，仅用于界面提示实际落点。
 */
function resolveStoreDir(modelRoot: string, targetDir: string): string {
  const target = targetDir.trim();
  if (!target) {
    return modelRoot;
  }
  if (target.startsWith('/') || /^[a-zA-Z]:[\\/]/.test(target)) {
    return target;
  }
  if (!modelRoot) {
    return target;
  }
  const sep = modelRoot.includes('\\') ? '\\' : '/';
  return `${modelRoot.replace(/[\\/]+$/, '')}${sep}${target}`;
}

/**
 * 新建任务页：解析模型信息并创建下载任务。
 */
export default function NewTaskPage({ modelRoot }: NewTaskPageProps) {
  const { message } = App.useApp();
  const [modelSource, setModelSource] = useState('');
  const [targetDir, setTargetDir] = useState('');
  const [taskName, setTaskName] = useState('');
  const [preview, setPreview] = useState<TaskPreview | null>(null);
  const [previewing, setPreviewing] = useState(false);
  const [creating, setCreating] = useState(false);

  /** 校验模型源地址，返回去除首尾空白后的值 */
  const validateSource = (): string | null => {
    const source = modelSource.trim();
    if (!source) {
      message.error('请输入模型源地址');
      return null;
    }
    return source;
  };

  const handlePreview = async () => {
    const source = validateSource();
    if (!source) {
      return;
    }
    setPreviewing(true);
    try {
      const result = await previewTask({ modelSource: source, targetDir: targetDir.trim() });
      setPreview(result);
    } catch (err) {
      setPreview(null);
      message.error(getErrorMessage(err));
    } finally {
      setPreviewing(false);
    }
  };

  const handleCreate = async () => {
    const source = validateSource();
    if (!source) {
      return;
    }
    setCreating(true);
    try {
      // 未手动解析时先自动解析，确保任务信息（文件名、大小、落点）已经确认
      if (!preview) {
        const result = await previewTask({ modelSource: source, targetDir: targetDir.trim() });
        setPreview(result);
      }
      await createTask({
        modelSource: source,
        targetDir: targetDir.trim(),
        taskName: taskName.trim(),
      });
      message.success('任务已添加，可继续添加下一个');
      setModelSource('');
      setTargetDir('');
      setTaskName('');
      setPreview(null);
    } catch (err) {
      message.error(getErrorMessage(err));
    } finally {
      setCreating(false);
    }
  };

  const storeDirHint = resolveStoreDir(modelRoot, targetDir);

  return (
    <Row gutter={[20, 20]} align="stretch">
      <Col xs={24} xl={15}>
        <Card
          className="hf-card"
          variant="borderless"
          title="下载信息"
          extra={<Typography.Text type="secondary">仅支持单文件地址</Typography.Text>}
        >
          <div className="hf-form">
            <div className="hf-field">
              <label className="hf-field-label" htmlFor="hf-model-source">
                模型源地址
              </label>
              <Input
                id="hf-model-source"
                size="large"
                value={modelSource}
                onChange={(event) => {
                  setModelSource(event.target.value);
                  setPreview(null);
                }}
                placeholder={SOURCE_PLACEHOLDER}
                allowClear
              />
              <Typography.Text type="secondary" className="hf-field-help">
                仅支持 https 单文件地址，Huggingface 地址会按镜像源自动转换为实际下载地址
              </Typography.Text>
            </div>

            <div className="hf-field">
              <label className="hf-field-label" htmlFor="hf-target-dir">
                模型本地路径（TARGET_DIR）
              </label>
              <Input
                id="hf-target-dir"
                size="large"
                value={targetDir}
                onChange={(event) => {
                  setTargetDir(event.target.value);
                  setPreview(null);
                }}
                placeholder="loras 或 /models/loras"
                allowClear
              />
              <Typography.Text type="secondary" className="hf-field-help">
                支持绝对路径或相对路径，留空则直接保存到模型根路径。
              </Typography.Text>
              <div className="hf-path-hint">
                <FolderOpenOutlined />
                <span>预计保存目录：</span>
                <code>{storeDirHint || '-'}</code>
              </div>
            </div>

            <div className="hf-field">
              <label className="hf-field-label" htmlFor="hf-task-name">
                任务名称（选填）
              </label>
              <Input
                id="hf-task-name"
                size="large"
                value={taskName}
                onChange={(event) => setTaskName(event.target.value)}
                placeholder={preview ? `留空则使用文件名：${preview.taskName}` : '留空则使用文件名'}
                allowClear
              />
            </div>

            <Space size={12} wrap className="hf-form-actions">
              <Button
                icon={<SearchOutlined />}
                loading={previewing}
                onClick={() => void handlePreview()}
              >
                解析模型信息
              </Button>
              <Button
                type="primary"
                icon={<PlusOutlined />}
                loading={creating}
                onClick={() => void handleCreate()}
              >
                添加任务
              </Button>
            </Space>
          </div>
        </Card>
      </Col>

      <Col xs={24} xl={9}>
        <Card
          className="hf-card hf-preview-card"
          variant="borderless"
          title="解析结果"
          extra={
            preview ? (
              <Typography.Text type="secondary">
                任务名：{preview.taskName || preview.fileName}
              </Typography.Text>
            ) : null
          }
        >
          {preview ? (
            <Descriptions
              column={1}
              size="small"
              colon={false}
              items={[
                { key: 'fileName', label: '文件名', children: preview.fileName },
                { key: 'size', label: '文件大小', children: formatSize(preview.size) },
                { key: 'contentType', label: '文件类型', children: preview.contentType || '未知' },
                {
                  key: 'downloadUrl',
                  label: '下载地址',
                  children: (
                    <Typography.Text
                      copyable={{ text: preview.downloadUrl }}
                      className="hf-break"
                    >
                      {preview.downloadUrl}
                    </Typography.Text>
                  ),
                },
                { key: 'filePath', label: '保存路径', children: preview.filePath },
              ]}
            />
          ) : (
            <div className="hf-preview-empty">
              <FileSearchOutlined className="hf-preview-empty-icon" />
              <Typography.Text strong>等待解析</Typography.Text>
              <Typography.Text type="secondary">
                填写模型源地址后点击「解析模型信息」，这里会展示文件名、大小、类型与最终保存路径。
              </Typography.Text>
            </div>
          )}
        </Card>
      </Col>
    </Row>
  );
}
