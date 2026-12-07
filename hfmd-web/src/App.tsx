import { ArrowLeftOutlined } from '@ant-design/icons';
import { App as AntdApp, Button, ConfigProvider, Layout, Typography } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { useCallback, useEffect, useState } from 'react';
import { getConfig, getErrorMessage, getInfo } from './api';
import AppHeader from './components/AppHeader';
import NewTaskPage from './pages/NewTaskPage';
import SettingsPage from './pages/SettingsPage';
import TasksPage from './pages/TasksPage';
import type { AppConfig, AppInfo, PageKey } from './types';

/** 每个功能页对应的 URL hash */
const PAGE_HASHES: Record<PageKey, string> = {
  tasks: '#/tasks',
  new: '#/new',
  settings: '#/settings',
};

/** 功能页标题与说明 */
const PAGE_META: Record<PageKey, { title: string; description: string }> = {
  tasks: { title: '任务列表', description: '查看下载进度，管理下载、暂停、取消与删除' },
  new: { title: '新建任务', description: '粘贴模型源地址，解析文件信息后加入下载队列' },
  settings: { title: '配置', description: '设置模型镜像源与本地模型根路径' },
};

const FALLBACK_REPO = 'https://github.com/ryspecx/hfmd';

/** 从 URL hash 解析当前功能页 */
function readPageFromHash(): PageKey {
  const hash = window.location.hash.replace(/^#\/?/, '');
  if (hash === 'new' || hash === 'settings') {
    return hash;
  }
  return 'tasks';
}

function HfmdApp() {
  const [page, setPage] = useState<PageKey>(readPageFromHash);
  const [info, setInfo] = useState<AppInfo | null>(null);
  const [config, setConfig] = useState<AppConfig | null>(null);
  const [configError, setConfigError] = useState<string | null>(null);

  /** 加载配置，返回最新配置以便调用方使用 */
  const loadConfig = useCallback(async () => {
    try {
      const data = await getConfig();
      setConfig(data);
      setConfigError(null);
      return data;
    } catch (err) {
      setConfigError(getErrorMessage(err));
      return null;
    }
  }, []);

  useEffect(() => {
    let disposed = false;
    void (async () => {
      try {
        const data = await getInfo();
        if (!disposed) {
          setInfo(data);
        }
      } catch {
        // 应用信息获取失败时使用内置默认值
      }
    })();
    void loadConfig();
    return () => {
      disposed = true;
    };
  }, [loadConfig]);

  // 支持浏览器前进/后退切换功能页
  useEffect(() => {
    const onHashChange = () => setPage(readPageFromHash());
    window.addEventListener('hashchange', onHashChange);
    return () => window.removeEventListener('hashchange', onHashChange);
  }, []);

  /** 切换功能页并同步 URL hash */
  const navigate = useCallback((next: PageKey) => {
    if (readPageFromHash() !== next) {
      window.location.hash = PAGE_HASHES[next];
    }
    setPage(next);
  }, []);

  const meta = PAGE_META[page];
  const repo = info?.repo || FALLBACK_REPO;

  return (
    <Layout className="hf-shell">
      <AppHeader active={page} info={info} onNavigate={navigate} />

      <Layout.Content className="hf-content">
        <div className="hf-content-inner">
          <div className="hf-page-head">
            <div className="hf-page-head-text">
              <Typography.Title level={3} className="hf-page-title">
                {meta.title}
              </Typography.Title>
              <Typography.Text type="secondary" className="hf-page-desc">
                {meta.description}
              </Typography.Text>
            </div>
            {page !== 'tasks' ? (
              <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('tasks')}>
                返回任务列表
              </Button>
            ) : null}
          </div>

          {page === 'tasks' ? <TasksPage onGoNewTask={() => navigate('new')} /> : null}
          {page === 'new' ? <NewTaskPage modelRoot={config?.modelRoot ?? ''} /> : null}
          {page === 'settings' ? (
            <SettingsPage
              config={config}
              error={configError}
              onSaved={setConfig}
              onReload={loadConfig}
            />
          ) : null}
        </div>
      </Layout.Content>

      <Layout.Footer className="hf-footer">
        <Typography.Text type="secondary">
          hfmd {info?.version || 'v0.0.1'} · 作者 {info?.author || 'Robin.Young'} ·{' '}
          <Typography.Link href={repo} target="_blank" rel="noreferrer">
            {repo.replace(/^https?:\/\//, '')}
          </Typography.Link>
        </Typography.Text>
      </Layout.Footer>
    </Layout>
  );
}

/**
 * 应用入口：注入 antd 中文语言包与统一主题。
 */
export default function App() {
  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: '#2563eb',
          colorInfo: '#2563eb',
          borderRadius: 10,
          colorBgLayout: '#f5f7fb',
          fontFamily:
            "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'Helvetica Neue', Arial, sans-serif",
        },
        components: {
          Card: { borderRadiusLG: 16 },
          Menu: { itemBorderRadius: 10, itemHeight: 44, itemMarginInline: 8 },
          Table: { headerBg: '#f8fafc', headerColor: '#475569' },
        },
      }}
    >
      <AntdApp>
        <HfmdApp />
      </AntdApp>
    </ConfigProvider>
  );
}
