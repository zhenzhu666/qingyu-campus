# 本地运行与模型配置

[回到项目首页](../README.md) · [系统设计](design.md) · [接口文档](api.md)

在仓库根目录执行命令。以下示例用 PowerShell 7。建议使用新版 Docker Compose v2，云存储配置需要 Compose 2.30 或更高版本。

| 环境 | 网页 | MySQL | 原件存储 | AI |
| --- | --- | --- | --- | --- |
| 日常开发 | [18080](http://127.0.0.1:18080/register) | 13306 | 本机 RustFS，19000 | 默认关闭，可开启 DeepSeek |
| 模拟分析和自动化测试 | [18081](http://127.0.0.1:18081/register) | 13307 | 本机 RustFS，19001 | 固定返回一组测试结果 |
| 云存储联调 | [18082](http://127.0.0.1:18082/register) | 13308 | 华为云 OBS 或阿里云 OSS | 默认关闭 |

不同环境各用一套账号、数据库和密钥。普通运行只需要启动第一套。想直接看模拟分析，可以从第二套开始。

## 本地开发

```powershell
./scripts/init-local.ps1
docker compose up -d --build --wait --wait-timeout 150
docker compose ps
```

初始化脚本在 `.secrets/dev` 里创建本地密钥。再次执行会沿用现有文件。MySQL 在空数据卷上自动执行 [建表脚本](../migrations/001_init.sql) 和 [示例数据脚本](../scripts/seed.sql)。数据库密码与数据卷要配套保留。

- 页面入口为 [127.0.0.1:18080](http://127.0.0.1:18080)。默认示例岗位属于系统预置的 HR，体验查阅功能时用自己注册的 HR 发布岗位。
- 登录态只保存在当前标签页的内存里。刷新整个网页后需重新登录，查看投递状态可以直接用页面里的刷新按钮。
- 若 18080 被占用，在当前 PowerShell 会话先执行 `$env:W7_PORT='18090'`。数据库和对象存储的端口分别由 `W7_SQL_PORT` 和 `W7_OBJECT_PORT` 控制。切换测试环境前请另开终端，以免覆盖测试端口。
- 用 `docker compose stop` 停止本机服务。下次执行 `docker compose up -d --wait` 恢复。修改了代码后加上 `--build` 重新构建。

## 模拟分析

```powershell
./scripts/init-local.ps1 -Verify
docker compose --env-file scripts/verify.env up -d --build --wait --wait-timeout 150
```

macOS 和 Linux 下把第一行换成 `sh scripts/init-local.sh --verify`。打开 [测试环境](http://127.0.0.1:18081/register)，按[首页的双账号流程](../README.md#用两个账号体验一次投递)完成投递。HR 进入「收到的投递」，打开详情，点击「开始分析」。

此时面板标有「模拟测试」，模型适配器返回固定的 82 分。权限校验、任务状态、SSE 事件和 MySQL 读写都用真实服务，测试过程不访问外部模型。再次打开同一条投递可以看到已保存的结果。

```powershell
docker compose --env-file scripts/verify.env stop
```

## 接入 DeepSeek

先初始化日常开发环境，再在仓库根目录运行以下命令。第一条命令会提示输入密钥，输入时不会回显。

```powershell
./scripts/set-deepseek.ps1
docker compose -f compose.yaml -f compose.ai.yaml up -d --build --wait --wait-timeout 150
```

密钥保存在 `.secrets/deepseek-key`，Compose 只把它挂载给 Logic。已配置过的机器可以跳过第一条命令。更换密钥时运行 `./scripts/set-deepseek.ps1 -Replace`，然后用 `docker compose -f compose.yaml -f compose.ai.yaml up -d --force-recreate --no-deps --wait logic` 重新创建 Logic 容器。

在 [18080](http://127.0.0.1:18080) 的 HR 端打开一条尚未分析的投递。确认面板显示 `deepseek-flash`，点「开始分析」。调用会消耗模型额度。服务会过滤已知姓名和联系方式，自由文本仍可能包含个人信息，试用时可以直接上传 [合成简历](../scripts/fixtures)。

打开已分析的记录会复用历史结果。若页面在分析时断线，重新打开详情可以检查是否已保存。切回关闭模型的配置时执行

```powershell
docker compose -f compose.yaml up -d --wait
```

## 切换到云对象存储

对象存储的适配器都在 [storage](../logic-service/internal/storage)。云联调会启用独立的数据库，本机 RustFS 中的文件不会自动迁移。准备一个私有桶，授权读取桶的访问控制信息以及读写 `resumes/` 下的对象。请求、存储和下载可能产生云服务费用。

| 提供方 | 文件 | 必填变量 | 临时凭证附加变量 |
| --- | --- | --- | --- |
| 华为云 OBS | `.secrets/obs.env` | `OBS_REGION`、`OBS_BUCKET`、`OBS_ACCESS_KEY_ID`、`OBS_SECRET_ACCESS_KEY` | `OBS_SECURITY_TOKEN` |
| 阿里云 OSS | `.secrets/aliyun.env` | `OSS_REGION`、`OSS_BUCKET`、`OSS_ACCESS_KEY_ID`、`OSS_ACCESS_KEY_SECRET` | `OSS_SESSION_TOKEN` |

文件按每行一个 `名称=值` 填写，区域填 Region ID，桶名不带域名。下面以华为云为例，使用 OSS 时把第一行的 `obs` 改为 `aliyun`。

```powershell
$env:W7_CLOUD='obs'
./scripts/init-local.ps1 -Cloud $env:W7_CLOUD
docker compose -f compose.yaml -f compose.cloud.yaml up -d --build --wait --wait-timeout 150
```

可以在页面上传一份合成简历，再下载比对。也可以用 `./scripts/verify-cloud-storage.ps1 -Provider $env:W7_CLOUD -WriteTwoFixtures` 验证签名读写与匿名访问限制。该命令会上传并保留一份 PDF 和一份 DOCX。`-ReadExisting` 仅适用于上海一 OBS 环境中由 `verify-obs-flow.mjs` 写入的指定样本。

停止云联调服务时保留相同的环境变量，在同一个终端运行

```powershell
docker compose -f compose.yaml -f compose.cloud.yaml stop
```

## 运行测试

Go 单元测试需要 Go 1.25 或更高版本，以及在 PATH 中可用的 Poppler `pdftotext`。前端使用 Node.js 22.12 以上和 npm。仓库已经包含生成好的 Protobuf 代码。

```powershell
go test ./...
go vet ./...
npm.cmd --prefix frontend ci
npm.cmd --prefix frontend run test:unit
npm.cmd --prefix frontend run build
```

在 Windows 上安装 Chrome 后可以运行整套浏览器测试。下面的命令会在测试环境里写入合成数据，部分用例会短暂停止并恢复测试容器。

```powershell
./scripts/init-local.ps1 -Verify
docker compose --env-file scripts/verify.env up -d --build --wait --wait-timeout 150
$env:W7_PORTAL_RUN='docker'
$env:W7_VERIFY_OUTAGE='1'
npm.cmd --prefix frontend run test:e2e
./scripts/audit-p6.ps1
docker compose --env-file scripts/verify.env stop
```

[投递回归用例](../frontend/e2e/portal.spec.ts) 会用两份不同的简历投递两个岗位，修改岗位要求、下架岗位、发起一次模拟分析，再重启服务，逐字节比对两份原件。需要连 MySQL 验证并发写入时，在测试容器运行期间执行

```powershell
$env:SECRET_DIR=(Resolve-Path .secrets).Path
$env:DB_ADDR='127.0.0.1:13307'
$env:DB_NAME='jobportal_test'
$env:STORAGE_DRIVER='s3'
$env:S3_ADDR='127.0.0.1:19001'
go test -count=1 -tags=integration ./...
```
