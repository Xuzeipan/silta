# Silta 第二阶段 · v0.2.0 智能命名

## 使用流程

1. 从托盘打开独立的命名窗口，或按默认快捷键 ⌥⌘N。macOS 有普通选区时可用它预填，没有选区或读不到时直接手输。仅打开窗口不发模型请求。
2. 输入「用户是否已登录」，选「布尔变量」，回车生成。将最近一次类型保存在本机配置中。命名快捷键可在设置中修改，原翻译快捷键 ⌥⌘T 保持独立。
3. 按推荐顺序列出 3 至 5 个名称，每项附一条中文说明，第一项标为推荐。例如 `isLoggedIn` 表示当前会话是否登录，`hasActiveSession` 强调是否有有效会话。
4. 切换格式时在本机重新拼写全部名称。用上下键选择，回车复制当前格式的名称并关闭窗口。Esc 取消，不把候选写入剪贴板。
5. 请求失败时保留输入和类型，允许重试。用户改动输入、类型或关闭窗口后，过期结果不得覆盖新状态。

## 实施顺序

1. 在 `internal/naming` 中集中定义类型、默认格式及命名规则。模型提供按词分隔的英文名称和中文说明，客户端负责格式转换。文件取文件名主体，路由取单个路径段，避免猜测后缀和上级目录。
2. 复用 `translate.Request` 和 `translate.Translate`，使用当前模式、模型、接口和超时。仅发送类型规则与用户确认的输入。响应约定为 JSON 数组，每项含 `name` 和 `explanation`。忽略无效项，按顺序去重，最多取五项。有效项不足三项则提示重试。错误中不回显原始响应和密钥。
3. 在配置、托盘和快捷键注册处接入新入口。兼容未包含命名设置的旧配置。为命名窗口独立管理输入、等待、结果、失败和关闭状态，沿用系统主题和现有剪贴板能力。
4. 自动测试覆盖格式、解析和接口隔离，再检查应用构建与实机交互。

| 类型 | 默认格式 | 示例 |
| --- | --- | --- |
| 页面 | PascalCase | UserProfilePage |
| 组件 | PascalCase | UserCard |
| 变量 | camelCase | userCount |
| 布尔变量 | camelCase | isLoggedIn |
| 函数 | camelCase | loadUser |
| 类 | PascalCase | UserService |
| 接口 | PascalCase | UserRepository |
| 常量 | UPPER_SNAKE_CASE | MAX_RETRIES |
| 文件 | kebab-case | user-profile |
| 数据库表 | snake_case | user_profiles |
| 路由 | kebab-case | user-profile |
| 英文词组 | English Phrase | User Profile |

## 验收清单

在 `desktop/` 运行自动检查。

- [x] `go test ./internal/naming` 验证全部默认值、六种格式、重复项、响应异常及请求隔离。
- [x] `go test ./...` 覆盖现有翻译、配置和选区保护逻辑。
- [x] `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o /tmp/silta-darwin .` 和 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/silta-linux .` 均通过。

- [x] MyGo 无界面测试验证输入、选项切换、格式转换、方向键、回车复制、Esc 与编辑取消请求。

在目标桌面上逐项复核。

- [ ] 托盘与快捷键均可打开窗口。更换快捷键并重启，验证新键和最近类型生效，翻译入口仍可用。
- [ ] macOS 选中中文时可预填并编辑。无选区或无辅助功能权限仍可输入。隐藏剪贴板内容不会成为输入。
- [ ] 输入法确认选词后可正常提交。空输入不发请求。检查十二种类型的默认值及推荐标记。
- [ ] 生成一次后断开模型服务，仍可切换六种格式。上下键切换后回车只复制名称。Esc 关闭后迟到的响应不会重开窗口。
- [ ] 分别令本地和在线服务失败，检查另一服务请求数为零。恢复服务后可重试。返回非 JSON 或重复项过多时也可重试。
- [ ] 浅色和深色下检查长名称、说明和错误信息。再次翻译英文短语及多行日志，确认浮窗和剪贴板行为保持一致。
