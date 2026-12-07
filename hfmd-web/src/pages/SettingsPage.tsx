import { FolderOpenOutlined, SaveOutlined } from '@ant-design/icons';
import { Alert, App, Button, Card, Input, Space, Tag, Typography } from 'antd';
import { useEffect, useState } from 'react';
import { getErrorMessage, updateConfig } from '../api';
import type { AppConfig } from '../types';
import DirectoryPickerModal from '../components/DirectoryPickerModal';

interface SettingsPageProps {
  config: AppConfig | null;
  /** 配置加载失败时的错误信息 */
  error: string | null;
  /** 保存成功后同步全局配置 */
  onSaved: (config: AppConfig) => void;
  /** 重新加载配置 */
  onReload: () => void | Promise<unknown>;
}

/**
 * 配置页：模型镜像源与本地模型根路径，支持目录浏览与历史路径快捷选择。
 */
export default function SettingsPage({ config, error, onSaved, onReload }: SettingsPageProps) {
  const { message } = App.useApp();
  const [mirrorSource, setMirrorSource] = useState(config?.modelMirrorSource ?? '');
  const [modelRoot, setModelRoot] = useState(config?.modelRoot ?? '');
  const [saving, setSaving] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(false);

  useEffect(() => {
    setMirrorSource(config?.modelMirrorSource ?? '');
    setModelRoot(config?.modelRoot ?? '');
  }, [config?.modelMirrorSource, config?.modelRoot]);

  const handleSave = async () => {
    if (!mirrorSource.trim()) {
      message.error('请输入模型镜像源地址');
      return;
    }
    if (!modelRoot.trim()) {
      message.error('请输入本地模型根路径');
      return;
    }
    setSaving(true);
    try {
      const next = await updateConfig({
        modelMirrorSource: mirrorSource.trim(),
        modelRoot: modelRoot.trim(),
      });
      setMirrorSource(next.modelMirrorSource);
      setModelRoot(next.modelRoot);
      onSaved(next);
      message.success('配置已保存');
    } catch (err) {
      message.error(getErrorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  if (!config) {
    if (error) {
      return (
        <Alert
          type="error"
          showIcon
          title="加载配置失败"
          description={error}
          action={
            <Button size="small" onClick={() => void onReload()}>
              重试
            </Button>
          }
        />
      );
    }
    return <Card className="hf-card" variant="borderless" loading />;
  }

  return (
    <Space orientation="vertical" size={20} style={{ width: '100%' }}>
      {error ? (
        <Alert
          type="warning"
          showIcon
          title="配置可能不是最新状态"
          description={error}
          action={
            <Button size="small" onClick={() => void onReload()}>
              重新加载
            </Button>
          }
        />
      ) : null}

      <Card
        className="hf-card"
        variant="borderless"
        title="模型镜像源"
        extra={<Typography.Text type="secondary">MODEL_MIRROR_SOURCE</Typography.Text>}
      >
        <div className="hf-form">
          <div className="hf-field">
            <label className="hf-field-label" htmlFor="hf-mirror-source">
              镜像源地址
            </label>
            <Input
              id="hf-mirror-source"
              size="large"
              value={mirrorSource}
              onChange={(event) => setMirrorSource(event.target.value)}
              placeholder="https://hf-mirror.com"
              allowClear
            />
            <Typography.Text type="secondary" className="hf-field-help">
              未填写协议时会自动补全 https://；目前仅支持 https 协议。
            </Typography.Text>
          </div>
        </div>
      </Card>

      <Card
        className="hf-card"
        variant="borderless"
        title="本地模型根路径"
        extra={<Typography.Text type="secondary">MODEL_ROOT</Typography.Text>}
      >
        <div className="hf-form">
          <div className="hf-field">
            <label className="hf-field-label" htmlFor="hf-model-root">
              根路径
            </label>
            <Space.Compact style={{ width: '100%' }}>
              <Input
                id="hf-model-root"
                size="large"
                value={modelRoot}
                onChange={(event) => setModelRoot(event.target.value)}
                placeholder={config.defaultModelRoot}
                allowClear
              />
              <Button size="large" icon={<FolderOpenOutlined />} onClick={() => setPickerOpen(true)}>
                浏览
              </Button>
            </Space.Compact>
            <Typography.Text type="secondary" className="hf-field-help">
              模型最终保存到该目录下的相对路径中，默认：{config.defaultModelRoot || '-'}
            </Typography.Text>
          </div>

          {config.pathHistory.length > 0 ? (
            <div className="hf-history">
              <Typography.Text type="secondary">历史路径：</Typography.Text>
              <Space size={[8, 8]} wrap>
                {config.pathHistory.map((path) => (
                  <Tag
                    key={path}
                    className="hf-history-tag"
                    color={path === modelRoot ? 'blue' : undefined}
                    onClick={() => setModelRoot(path)}
                  >
                    {path}
                  </Tag>
                ))}
              </Space>
            </div>
          ) : null}
        </div>
      </Card>

      <Card className="hf-card hf-save-bar" variant="borderless">
        <Space size={12} wrap>
          <Button
            type="primary"
            size="large"
            icon={<SaveOutlined />}
            loading={saving}
            onClick={() => void handleSave()}
          >
            保存配置
          </Button>
          <Typography.Text type="secondary">保存后新任务将按新的镜像源与根路径解析。</Typography.Text>
        </Space>
      </Card>

      <DirectoryPickerModal
        open={pickerOpen}
        initialPath={modelRoot.trim() || config.defaultModelRoot}
        onCancel={() => setPickerOpen(false)}
        onSelect={(path) => {
          setModelRoot(path);
          setPickerOpen(false);
        }}
      />
    </Space>
  );
}
