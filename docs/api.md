# 青屿校招 HTTP 与 SSE 接口

统一前缀 `/api/v1`。除简历上传、原件下载、分析事件流和空响应外，请求和响应使用 UTF-8 JSON。除注册和登录外，业务请求使用 `Authorization: Bearer <token>`。Web 设置 `X-Request-ID`，时间为 UTC RFC 3339，ID 在 JSON 中为十进制字符串。独立的 `GET /healthz` 只代表 Web 自身可访问。

## 服务边界与约定

浏览器只请求同源的 `/api/v1`。源码模式通过 Vite 代理，容器模式通过 Nginx 代理。`GET /healthz` 可直接访问 Web 或 Nginx，成功为 200。Web 与 Logic 之间的服务、消息以及流定义见 [portal.proto](../api/v1/portal.proto)。客户端提交后以服务端返回的 ID、状态和版本号为准。示例中的数据均为合成数据。

## 账号

| 方法及路径 | 输入 | 成功响应 |
|---|---|---|
| `POST /auth/register` | email、password、role | 201，签发会话 |
| `POST /auth/login` | email、password | 200，签发会话 |

邮箱去首尾空白并转小写，全局唯一。角色仅允许 `STUDENT` 或 `HR`。密码 8–72 个字符，不能全为空白。令牌有效期两小时。示例中的尖括号表示运行时提供的值。

```json
{"email":"student@example.org","password":"<自选密码>","role":"STUDENT"}
```

```json
{"token":"<访问令牌>","user":{"id":"12","email":"student@example.org","role":"STUDENT"}}
```

## 岗位

| 方法及路径 | 身份 | 请求内容 | 成功响应 |
|---|---|---|---|
| `GET /jobs` | 学生 | 分页参数 | 200，开放岗位列表 |
| `GET /jobs/:id` | 学生 | 正整数 ID | 200，开放岗位详情 |
| `GET /hr/jobs` | HR | 分页参数 | 200，本人全部岗位 |
| `POST /hr/jobs` | HR | 四个岗位字段 | 201，本人的新草稿 |
| `PATCH /hr/jobs/:id` | HR | 至少一个岗位字段或 status | 200，更新后的岗位 |
| `DELETE /hr/jobs/:id` | HR | 正整数 ID | 204，无响应体 |

字段 title、city、description、requirements 均为非空文本，长度上限依次为 100、40、5000、5000。岗位归属从认证信息获得，请求体不可指定 hrId。新建示例：

```json
{"title":"数据分析实习生","city":"武汉","description":"整理询价数据，制作周报。","requirements":"熟悉 SQL 和 Python。"}
```

上架或重新上架请求体为 `{"status":"OPEN"}`，下架为 `{"status":"CLOSED"}`。仅允许 DRAFT → OPEN、OPEN → CLOSED、CLOSED → OPEN。禁止直接修改其他 HR 的岗位。学生列表和详情用布尔值 `applied` 表示本人是否已投递。HR 列表的 `applicationCount` 为该岗位收到的投递数。已有投递的岗位可下架，删除返回 `409 JOB_HAS_APPLICATIONS`。

列表支持 `?page=1&pageSize=20`，两项默认分别为 1 和 20，范围为 1–1000000 和 1–100，默认按 ID 降序。筛选在分页前进行，`total` 为筛选后数量。详情和写操作只返回单个岗位。列表查询支持以下可选参数。

| 参数 | 适用范围 | 规则 |
|---|---|---|
| `q` | 两端 | 在岗位名、任职要求和职责中查找字面子串。`%` 和 `_` 无通配含义 |
| `sort` | 两端 | `new` 或 `old` 按岗位创建顺序倒排或正排，`updated` 按最近更新时间倒排 |
| `city`、`category` | 学生 | 城市精确匹配。类别按[标题规则](../logic-service/internal/jobs/filters.go)匹配前端、数据、测试、后端、产品运营、设计或其他 |
| `status` | HR | `DRAFT`、`OPEN` 或 `CLOSED` |

`cities` 为学生端全部在招城市。`stats` 的 `total/open/received/pending` 分别为当前 HR 的全部岗位、在招岗位、收到的简历和待查看简历，独立于列表条件。学生不会收到 HR 统计值，四项均为零。

```json
{
  "items": [{
    "id":"23","title":"数据分析实习生","city":"武汉","status":"OPEN","applied":false,"applicationCount":0,
    "description":"整理询价数据，制作周报。","requirements":"熟悉 SQL 和 Python。",
    "createdAt":"2026-12-19T06:00:00Z","updatedAt":"2026-12-19T06:01:00Z"
  }],
  "total":1,"page":1,"pageSize":20,"cities":["武汉"],"stats":{"total":0,"open":0,"received":0,"pending":0}
}
```

## 学生简历

仅限 STUDENT。学生 ID 来自令牌，接口不接受其他学生的 ID 作为查询条件。前四个接口成功均返回 HTTP 200 和最新内容。

| 方法及路径 | 输入和行为 |
|---|---|
| `GET /me/resume` | 首次返回 `{"revision":0,"draft":null,"confirmed":null}` |
| `POST /me/resume/upload` | multipart/form-data，先发十进制文本 `revision`，再发一个 `file`。仅支持 PDF、DOCX，1 至 10,485,760 字节。上传成功只生成草稿 |
| `PUT /me/resume/draft` | JSON 包含数值 `revision` 和完整 `fields` 对象，缺失字段按空字符串保存。无现有草稿时沿用正式版原件 |
| `POST /me/resume/confirm` | JSON 如 `{"revision":2}`。需有草稿、姓名和至少一种有效联系方式。已填写的联系方式均需有效 |
| `GET /me/resume/file?version=draft&revision=2` | `version` 可为 `draft` 或 `confirmed`。以附件返回所选原件，类型为 `application/octet-stream` |

`draft` 和 `confirmed` 非空时各含 `filename`、`updatedAt`、`warnings` 和 `fields`。草稿允许空字段，扫描件通过 `warnings` 提醒手动补录。修改表单不会改写原文件。每次成功修改后，使用响应里的新 revision 再操作。

```json
{"revision":1,"fields":{"name":"苏青","phone":"","email":"su.qing@example.org","school":"海桥示范大学","major":"软件工程","education":"本科","skills":"Go","projects":"自习室预约"}}
```

去除首尾空白后按字符数限制姓名 80、手机 32、邮箱 254、学校和专业各 160、教育经历与技能各 4000、项目经历 8000。上传请求体上限 12 MiB。若 `409 STALE_REVISION`，保留编辑内容并提示重新加载，不能自动覆盖。

## 投递

`:id` 是岗位编号，`:a` 是投递编号。两种列表沿用岗位分页参数，按投递时间、投递编号降序排列。

| 方法及路径 | 身份 | 成功响应 |
|---|---|---|
| `POST /jobs/:id/applications` | 学生 | 201，`{"id":"41"}`。可空请求体，前端提交 `{"revision":3}` 校验所见简历版本 |
| `GET /me/applications` | 学生 | 200，本人投递列表 |
| `GET /me/applications/:a` | 学生 | 200，本人投递详情 |
| `GET /hr/applications` | HR | 200，本人所有岗位的收件箱 |
| `GET /hr/jobs/:id/applications` | HR | 200，本人该岗位收到的投递列表 |
| `GET /hr/jobs/:id/applications/:a` | HR | 200，投递详情，首次成功查阅时标记为已查看 |
| `GET /hr/jobs/:id/applications/:a/file` | HR | 200，以附件返回投递时的简历原文件 |

列表包含 `items`、`page`、`pageSize`、`total`、`viewed` 和 `jobTitle`。`viewed` 是当前筛选结果跨页的已查看数量。HR 可用 `q` 按姓名查找、用 `status` 选取 `SUBMITTED` 或 `VIEWED`。单岗位收件箱的 `jobTitle` 为当前岗位名，汇总页为空字符串。全局收件箱仅汇总当前 HR 本人创建的岗位，详情、下载与分析仍用原岗位和投递编号共同鉴权。每条摘要包含投递时的岗位名、城市、姓名、学校、专业、文件名及投递编号、岗位编号、时间、状态。详情包含 `id`、`job`、`resume`、`status` 和 `createdAt`。`SUBMITTED` 表示待查看，`VIEWED` 表示已查看。打开列表或学生本人查阅不改变状态。

未确认正式版、岗位已关闭、重复投递、简历版本变化分别返回 409 和 `RESUME_REQUIRED`、`JOB_CLOSED`、`ALREADY_APPLIED`、`STALE_REVISION`。版本冲突后需重新核对。岗位与投递编号不匹配或记录属于其他账号时返回 404。

## AI 匹配分析

仅岗位所属 HR 可用。路径为 `/hr/jobs/:id/applications/:a/analysis`，不接收简历内容或外部模型参数。

- `GET` 只查询，返回 `state`、`model`、`promptVersion`、`elapsedMs`、`inputTokens`、`outputTokens`、`errorCode` 和 `result`。状态为 `IDLE`、`RUNNING`、`SUCCEEDED`、`FAILED`。未开启模型且无历史结果时，模型名为空。
- `POST` 无请求体。成功进入流时返回 200 和 `text/event-stream`。未登录 401，学生 403，跨 HR 或编号错配 404，已有请求运行中 409，未启用模型且无历史结果 503。成功后再次请求只返回缓存结果。
- 客户端带令牌使用 Fetch POST。常规进度依次为 `snapshot`、`request`、`validate`、`save`。最后仅一条 `result` 或 `error`。以下为缩短的模拟示例。

```text
event: progress
data: {"stage":"request"}

event: result
data: {"state":"SUCCEEDED","model":"mock","promptVersion":"w7-1","elapsedMs":1800,"inputTokens":0,"outputTokens":0,"errorCode":"","result":{"score":82,"highlights":["模拟数据：列出了 Go"],"gaps":[],"questions":["如何处理重复预约？"]}}

```

`score` 必须为 0–100 整数，`highlights`、`gaps` 可为空数组，`questions` 至少有一项。流内失败返回 `FAILED` 与公开错误码，包括 `TIMEOUT`、`RATE_LIMIT`、`INVALID_OUTPUT`、`MODEL_AUTH`、`MODEL_BALANCE`、`MODEL_UNAVAILABLE` 和 `CANCELLED`。断线或 `STREAM_INTERRUPTED` 后先 GET。遗留请求超过 90 秒查询返回 `FAILED / EXPIRED`，可主动重试。

## 失败响应

```json
{"code":"NOT_FOUND","message":"岗位不存在或已下架","requestId":"<请求编号>"}
```

| HTTP | 含义 |
|---|---|
| 400 | JSON、账号字段、岗位字段、编号或分页参数错误 |
| 401 | 登录失败、未登录、令牌无效或过期 |
| 403 | 当前角色无此权限 |
| 404 | 岗位不存在、不属于当前 HR，或学生尝试查看非开放岗位 |
| 409 | 邮箱重复，或状态转换冲突 |
| 413 | 文件或请求体超出限制 |
| 415 | 简历格式不支持、内容损坏或无法解析 |
| 500 | 其他内部错误 |
| 503 | Logic、数据库或对象存储不可用或 RPC 超时 |

简历还可能返回 400（上传内容、字段或联系方式错误）、404（版本无原件）、409（没有草稿或版本过期）。
