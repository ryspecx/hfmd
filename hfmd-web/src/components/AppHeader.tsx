import {
  GithubOutlined,
  PlusCircleOutlined,
  SettingOutlined,
  UnorderedListOutlined,
} from '@ant-design/icons';
import { Button, Menu, Typography } from 'antd';
import type { MenuProps } from 'antd';
import type { AppInfo, PageKey } from '../types';

interface AppHeaderProps {
  /** 当前激活的功能页 */
  active: PageKey;
  info: AppInfo | null;
  onNavigate: (page: PageKey) => void;
}

const FALLBACK_REPO = 'https://github.com/ryspecx/hfmd';

// 统一功能入口，任务列表为默认首页
const MENU_ITEMS: MenuProps['items'] = [
  { key: 'tasks', icon: <UnorderedListOutlined />, label: '任务列表' },
  { key: 'new', icon: <PlusCircleOutlined />, label: '新建任务' },
  { key: 'settings', icon: <SettingOutlined />, label: '配置' },
];

/**
 * 顶部导航：品牌信息、功能菜单与仓库入口，常驻页面顶部。
 */
export default function AppHeader({ active, info, onNavigate }: AppHeaderProps) {
  return (
    <header className="hf-header">
      <div className="hf-header-inner">
        <div className="hf-brand">
          <div className="hf-logo" aria-hidden="true">
            hf
          </div>
          <div className="hf-brand-text">
            <Typography.Text strong className="hf-brand-title">
              HF Model Downloader
            </Typography.Text>
            <Typography.Text type="secondary" className="hf-brand-sub">
              模型文件下载器
            </Typography.Text>
          </div>
        </div>

        <Menu
          className="hf-nav"
          mode="horizontal"
          selectedKeys={[active]}
          items={MENU_ITEMS}
          onClick={({ key }) => onNavigate(key as PageKey)}
        />

        <Button
          className="hf-repo-button"
          icon={<GithubOutlined />}
          href={info?.repo || FALLBACK_REPO}
          target="_blank"
          rel="noreferrer"
        >
          GitHub
        </Button>
      </div>
    </header>
  );
}
