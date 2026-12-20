# 青屿校招

青屿校招是我用 Vue 3 和 Go 写的校园招聘平台。学生可以筛选岗位、上传简历、跟踪投递进度。HR 可以发布岗位、查阅候选人的原始材料，也可以让 DeepSeek 对照任职要求，给出匹配亮点、待核实的差距和面试问题。

做这个项目时，我最想解决的一个问题是，**学生投完简历又换了文件，HR 打开时应该看到哪一版？** 青屿会同时保留投递时的简历和岗位要求。之后哪怕两边都改了资料，HR 看到的内容、下载的原件和 AI 分析的依据仍然一致。

[本地启动](#本地启动) · [系统设计与时序图](docs/design.md) · [HTTP 与 SSE 接口](docs/api.md) · [AI 配置与测试](docs/run.md)

![学生端的校园岗位列表、城市与方向筛选、简历和投递进度](docs/images/jobs.png)

| HR 管理岗位，查看各岗位的投递量 | 在投递详情里对照简历和 AI 匹配结果 |
| --- | --- |
| [![HR 岗位管理](docs/images/hr.png)](docs/images/hr.png) | [![AI 匹配分析](docs/images/match.png)](docs/images/match.png) |

## 本地启动

准备好 Git 和 Docker Compose v2，使用 Linux 容器。前端和两个 Go 服务都在镜像里构建，本机无需安装 Node.js、Go 或 MySQL。

```sh
git clone https://github.com/zhenzhu666/qingyu-campus.git
cd qingyu-campus
```

在 Windows 的 PowerShell 7 里运行

```powershell
./scripts/init-local.ps1
docker compose up -d --build --wait --wait-timeout 150
```

在 macOS 或 Linux 上使用 OpenSSL 生成本地密钥

```sh
sh scripts/init-local.sh
docker compose up -d --build --wait --wait-timeout 150
```

打开 [注册页](http://127.0.0.1:18080/register)。首次启动会建表并写入示例岗位。用 `docker compose stop` 停止服务，数据保留在本机。

### 用两个账号体验一次投递

1. 在第一个标签页注册 **HR**。点「新建岗位」，填写岗位名称、城市、职责和要求，保存草稿后点「上架」。建议用自己的岗位做演示，这样才能在当前 HR 账号下收到简历。
2. 在另一个标签页注册 **学生**。打开「我的简历」，上传仓库里的 [resume.pdf](scripts/fixtures/resume.pdf)，核对自动填入的姓名和项目经历，点「确认简历」。
3. 回到「校园岗位」，找到刚上架的岗位，点「投递简历」并确认。切到 HR 端，打开「收到的投递」并查看详情。学生点击「我的投递」页内的「刷新」按钮，状态会从「待查看」变成「已查看」。
4. 试着把学生简历换成 [resume-alt.docx](scripts/fixtures/resume-alt.docx) 并确认。新简历的姓名是苏青。重新打开上一次投递，里面仍是林小禾，下载到的也是那份 PDF。

默认使用本地对象存储，AI 关闭。想先体验分析流程，可以使用 [模拟模式](docs/run.md#模拟分析)。接入 [DeepSeek](docs/run.md#接入-deepseek) 后，HR 在详情页点击「开始分析」才会发起模型请求。

## 系统怎么工作

```mermaid
flowchart LR
    UI["Vue 3 + TypeScript"] -->|HTTP| N["Nginx"]
    N -->|/api/v1| W["Web · Gin"]
    W -->|gRPC| L["Logic · Go"]
    L -->|GORM| DB[("MySQL 8.4")]
    L -->|简历原件| S[("RustFS / OBS / OSS")]
    L -->|岗位与简历字段| M["DeepSeek"]
```

我把后端拆成两个 Go 服务。**Web** 处理浏览器请求、JWT、超时和错误码，也负责把 gRPC 流转换成浏览器能读的响应。**Logic** 校验用户对具体岗位和投递的访问权限，执行数据库事务，读写简历文件并调用模型。两个服务通过 [Protobuf 接口](api/v1/portal.proto) 通信，只有 Logic 连接数据库。

| 功能 | 具体实现 |
| --- | --- |
| 登录与角色权限 | Vue Router 区分学生和 HR 页面，Pinia 保存当前标签页的登录状态。密码用 Argon2id 加盐计算摘要。Logic 从 JWT 取得用户身份，查询时再按岗位归属限制访问。 |
| 岗位和收件箱 | Vue 3、TypeScript 和 Element Plus 实现列表、表单和对话框。MySQL 在分页前按城市、标题分类和关键词筛选。HR 顶部的岗位总数与待查看数单独统计，翻页或筛选时保持稳定。 |
| 简历解析 | Web 分块转发文件。Logic 用 Poppler 提取 PDF 文字，用 Go 的 ZIP 和 XML 库读取 DOCX，按简历分段回填草稿。学生核对后再确认。单份上限 10 MiB，扫描件可手动补录。 |
| 文件与版本 | 原件写入私有对象存储，MySQL 分开保存草稿和正式版。每次更新都校验 `revision`，两个标签页同时编辑时，旧页面不能覆盖新内容。 |
| 投递与查阅 | GORM 事务先锁岗位，再锁简历，保存岗位和正式简历的快照及原件引用。`(student_id, job_id)` 唯一索引拦住重复投递。首次查阅更新状态，有投递的岗位可以下架，不能删除。 |

### AI 分析为什么要保存结果

一次分析可能持续几十秒。如果结果已经写入数据库，浏览器却没收到最后一条成功消息，HR 再打开详情时应该能直接看到结果。

- Logic 读取投递快照，提取任职要求、教育经历、技能和项目经历，过滤已知姓名、联系方式等信息。PDF 和 DOCX 原件留在对象存储里。
- 同一条投递同时只允许一个分析任务执行。Logic 先在短事务里登记任务，释放数据库锁后再请求 DeepSeek。
- 页面用 `fetch` 读取 SSE 事件，依次展示读取快照、请求模型、校验内容和保存结果的进度。模型返回的评分、亮点、差距和面试问题通过校验并写入 MySQL 后，页面才收到成功事件。
- 如果最后一条事件丢失，重新打开详情就能读取已保存的结果。失败由 HR 决定是否重试，服务不会自动重复调用。

## 从哪里读代码

| 想了解的部分 | 源码入口 |
| --- | --- |
| 岗位的筛选和统计 | [学生岗位页](frontend/src/views/Jobs.vue) · [HR 工作台](frontend/src/views/HrJobs.vue) · [查询条件](logic-service/internal/jobs/filters.go) |
| 简历怎么变成表单 | [文件解析](logic-service/internal/parser/text.go) · [字段识别](logic-service/internal/parser/fields.go) · [简历版本](logic-service/internal/resume) |
| 投递后哪些内容会保留 | [投递事务](logic-service/internal/applications/apply.go) · [查阅与下载](logic-service/internal/applications/query.go) · [表结构](migrations/001_init.sql) |
| AI 请求从发起到展示 | [分析任务](logic-service/internal/analysis/service.go) · [DeepSeek 客户端](logic-service/internal/model/deepseek.go) · [SSE 转发](web/internal/httpapi/analysis.go) · [前端解析](frontend/src/api/stream.ts) |
| 怎么验证这些行为 | [并发投递测试](logic-service/internal/applications/concurrency_test.go) · [Playwright 重启与文件比对](frontend/e2e/portal.spec.ts) · [运行测试](docs/run.md#运行测试) |
