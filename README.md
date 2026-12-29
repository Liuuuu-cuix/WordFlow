# 英语四六级阅读AI背词助手（WordFlow）

上传一篇英文文章后，你可以在原句里查看生词的含义，把想记的词加入单词本，按到期时间复习。选择一篇已处理的文章提问时，回答会附上检索到的原文片段，方便回看上下文。

项目包含 [Vue 3 前端](frontend/src)和 [Go 后端](internal/app/app.go)。Gin 提供 HTTP API，后台 Worker 与 API 运行在同一个进程中。后端通过 GORM 将用户、文档、词汇和复习记录写入 MySQL，Qdrant 保存文章片段的向量及检索所需的原文。

[快速开始](#快速开始) · [验证主要功能](#验证主要功能) · [复习规则](#复习规则) · [API 速查](#api-速查) · [数据与排查](#数据与排查)

## 从文章到单词本

```mermaid
flowchart TD
    A["上传 UTF-8 TXT 或文字版 PDF"] --> B["保存文件，在 MySQL 中创建文档和任务"]
    B --> C["Worker 解析文本，匹配词库并提取语境释义"]
    C --> D["词汇与原句写入 MySQL，文本块向量写入 Qdrant"]
    D --> E["查看候选词，选择加入单词本"]
    E --> F["提交复习反馈，计算下次复习时间"]
    D --> G["针对该文档提问"]
    G --> H["检索相关片段，生成回答并返回来源"]
```

- **文档处理**　上传文件后，后端在同一事务中创建文档和任务记录。[解析器](internal/parser/parser.go)提取文本、清理空白，并按段落和句子切分文本块。当前没有 OCR 功能，PDF 需要包含可提取的文字。
- **选词**　[词库匹配](internal/vocab/bank.go)先识别原文中的四六级单词并处理常见词形变化。[提取步骤](internal/service/extraction_step.go)每个文本块最多取 60 个候选词，每次最多提交 8 个。模型给出语境释义、重要程度和解释，后端[校验候选范围、原文和重要程度](internal/ai/extractor.go)，在每批结果内按词库原形去重。
- **查词**　单词本支持按前缀查询公共词库，也能查看这个词在自己文章里的用法。单词助手按句子解释词义，按单词缓存例句、近义词辨析和记忆技巧。
- **文章问答**　[问答服务](internal/service/rag_service.go)先检查文档归属和处理状态，再把问题转成向量。后端按用户 ID 和文档 ID 从 Qdrant 检索最多 5 个片段，只将余弦相似度达到阈值且原文非空的片段交给问答模型。`sources` 按相同顺序返回片段 ID、原文和相似度分数。没有可用片段时，直接提示依据不足，返回空来源列表并跳过问答模型。
- **复习与统计**　新加入的单词立即进入待复习列表。仪表盘显示新增词数、复习次数、连续学习天数和到期数量。正确率按选择“记住了”的次数占全部复习次数的比例计算。

## 快速开始

需要 Docker Compose 和 Node.js。前端已在 Node.js 18.20.8 下构建过。本地编译后端时还需要 Go 1.26.1 或更高版本。以下命令使用 PowerShell 7，均从项目根目录开始。

### 1. 配置本地环境

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
```

编辑 `.env`，填入 `DB_PASSWORD`、`JWT_SECRET` 和 `AI_API_KEY`。服务和词库导入工具都要求这三个值非空。请将真实密钥保留在本地。[完整配置模板](.env.example)与[配置读取逻辑](config/config.go)可供核对。

| 配置项 | 如何填写 |
| --- | --- |
| `DB_PASSWORD`、`DB_NAME` | 与 MySQL 实例一致。Compose 首次创建数据库时也使用这两个值 |
| `JWT_SECRET` | 自行生成的随机签名密钥，默认令牌有效期为 72 小时 |
| `AI_BASE_URL`、`AI_API_KEY` | 对话与向量接口共用地址和密钥。示例地址为 `https://api.siliconflow.cn/v1`，客户端会拼接 `/chat/completions` 或 `/embeddings` |
| `AI_MODEL`、`AI_RAG_MODEL` | 前者用于词汇提取和单词助手，后者用于文章问答。选择账号可调用的模型 |
| `RAG_MIN_SCORE` | 文章问答的最低余弦相似度，默认 `0.7`，范围为 `[-1, 1]`，等于阈值的片段会保留。建议用有答案和无答案的样本评估后调整，修改后重启后端 |
| `EMBEDDING_MODEL`、`EMBEDDING_DIMENSION` | 示例为 `BAAI/bge-m3` 和 `1024`。输出维度须与 Qdrant 集合一致 |
| `QDRANT_HOST`、`QDRANT_PORT`、`QDRANT_COLLECTION` | 本地默认使用 `127.0.0.1:6333` 和 `wordflow` 集合 |
| `UPLOAD_DIR`、`UPLOAD_MAX_SIZE_MB` | 本地默认保存到 `./uploads`，单个文件上限为 10 MB |

**文档隐私**　提取词汇、生成向量和问答时，服务会把相应的文章内容或问题发送至配置的模型服务。首次验证可使用下方示例短文。

### 2. 启动后端

选择一种方式即可。两种方式都需要单独启动前端。

**方式 A · Docker Compose**

```powershell
docker compose up -d --build
docker compose logs -f backend
```

[Compose](docker-compose.yml)启动 MySQL 8.0、Qdrant 和后端。[容器入口脚本](scripts/docker-entrypoint.sh)先导入词库，再启动 API 和 Worker。上传文件存放在挂载到 `/app/uploads` 的命名卷中。退出日志跟踪后容器会继续运行。

**方式 B · 本地运行 Go**

```powershell
docker compose up -d mysql qdrant
# MySQL 就绪后执行
go run ./cmd/wordbank import -file data/words.csv
go run ./cmd/server
```

本地 Go 进程通过宿主机的 `3307` 和 `6333` 端口访问 MySQL 和 Qdrant。启动服务时会自动迁移数据库表、加载词库并尝试初始化向量集合。切换运行方式时，注意容器卷和本地 `uploads/` 使用不同的文件存储位置。

### 3. 启动前端

在另一个终端中先检查后端，再启动 Vue 开发服务器。

```powershell
(Invoke-RestMethod 'http://localhost:8080/api/v1/health').data
Set-Location frontend
npm ci
npm run dev
```

当 `status` 为 `ok` 且 `database` 为 `up` 时，API 可以连接 MySQL。模型接口和 Qdrant 需要通过文档处理和问答另行验证。

打开 `http://localhost:5173` 注册账号。前端使用 Vue 3、TypeScript、Pinia、Element Plus 和 ECharts。[Vite](frontend/vite.config.ts)将 `/api` 代理到 `http://localhost:8080`。如果修改了后端端口，请同步修改代理目标。

## 验证主要功能

**先验证词库与复习。** 在“单词本”中搜索 `improve` 并点击“加入”。打开“复习”，对该词选择“记住了”。首次记住后，下一次复习安排在一天后。回到“仪表盘”查看本次记录。这条路径不需要向模型发请求。

**再验证文档处理与问答。** 将下面的英文保存为 UTF-8 编码的 `article.txt`。

```text
The city planted trees along busy roads to improve air quality.
The new trees also provide shade and help protect the local environment.
```

1. 进入“我的资料”，点击“上传 TXT / PDF”。点击“刷新状态”，等文档显示“已完成”。
2. 点击“词汇”，检查候选词的文中形式、语境释义和原句。点击“加入”即可将选中的词放进个人单词本。
3. 进入“AI 问答”，选择 `article.txt`，提问“这座城市为什么在繁忙的道路旁植树？” 对照“参考原文片段”，检查回答是否提到改善空气质量。

## 复习规则

[调度算法](internal/algorithm/review_algorithm.go)用当前记忆阶段和本次反馈计算下一次复习时间。

| 反馈 | 下次复习 | 记忆阶段 |
| --- | --- | --- |
| 忘记了 `FORGOT` | 10 分钟后 | 保持不变 |
| 模糊 `VAGUE` | 24 小时后 | 降一级，最低为 0 |
| 记住了 `REMEMBERED` | 按阶段依次间隔 1、2、4、7、15、30 天 | 每次升一级，走完 30 天间隔后再次记住则标记为 `MASTERED` |

提交复习时，`user_word_id` 取自 `GET /reviews/today` 返回条目的 `id`，与公共词库的 `word_id` 不同。每次新反馈生成唯一的 `request_id`，网络重试时沿用原值。[复习记录和单词状态](internal/repository/review_repository.go)在同一事务内写入，`request_id` 唯一索引避免重复记账。

## API 速查

前缀为 `/api/v1`。健康检查、注册和登录无需令牌，其他接口需要 `Authorization: Bearer <token>`。成功响应包含 `code: 0`、`message` 和 `data`。注册或登录后从 `data.token` 读取 JWT。完整定义见 [router.go](internal/router/router.go)。

| 方法与路径 | 用途 |
| --- | --- |
| `GET /health` | 检查 API 和 MySQL 连接 |
| `POST /auth/register`、`POST /auth/login`、`GET /auth/me` | 注册、登录、获取当前用户。注册和登录使用 `username`、`password`，密码用 bcrypt 哈希保存 |
| `POST /documents`、`GET /documents` | 上传文件或查看文档列表。上传使用 `multipart/form-data`，字段名为 `file` |
| `GET /documents/:id`、`DELETE /documents/:id` | 查看或删除自己的文档 |
| `GET /documents/:id/status`、`POST /documents/:id/retry` | 查询处理状态、失败原因和尝试次数，或重新处理失败的文档 |
| `GET /documents/:id/words` | 查看候选词汇和是否已加入单词本 |
| `GET /words?query=im&level=cet4`、`GET /words/:id` | 搜索公共词库、查看词条及个人上下文 |
| `POST /words/:id/learn`、`DELETE /words/:id/learn`、`GET /user/words` | 加入、移出或查看个人单词本 |
| `POST /ai/words/:id/explain` | 语境释义。可传入 `sentence`，未传时使用该词在本人文章中的第一条原句 |
| `POST /ai/words/:id/examples`、`POST /ai/words/:id/compare`、`POST /ai/words/:id/mnemonic` | 生成例句、辨析近义词、提供记忆技巧 |
| `POST /ai/chat` | 提交 `document_id` 和 `question`，返回回答及检索来源 |
| `GET /reviews/today`、`POST /reviews/submit` | 查询当前已到期的单词，提交 `user_word_id`、`feedback` 和 `request_id` |
| `GET /statistics/overview`、`GET /statistics/daily?days=14`、`GET /statistics/review` | 查看学习总览、每日趋势和复习反馈分布 |

## 数据与排查

- **词库与释义**　[words.csv](data/words.csv)保留 5,781 个词条，四级 3,786 个、六级 1,995 个。释义按词性分组，例如 `n. 植物、工厂、设施、设备；vt. 栽种、种植、建立、设立`。联合词性写作 `vt. & vi.`。原词表转换产生的四个残片（`ar`、`ath`、`h`、`nj.`）保留空释义。
- **更新现有词库**　使用 Docker 时运行 `docker compose up -d --build backend`，本地运行时执行 `go run ./cmd/wordbank import -file data/words.csv`。导入按单词更新，保留已有单词 ID 和复习记录。只更新释义时刷新页面即可。若新增了单词，需重启本地后端以重新加载匹配词表。
- **文档长时间未完成**　[Worker](internal/worker/worker.go)由上传通知唤醒，也会每 5 秒扫描一次待处理任务。每个进程最多同时处理 2 个任务，单次处理设置 5 分钟超时。启动时会把遗留的 `processing` 任务重新排队。
- **文档处理失败**　先查看状态接口的 `error_message` 和 `attempts`。可重试错误默认最多自动尝试 3 次，文件无法打开或提取不到文本时直接失败。扫描件需要先做 OCR。只有 `failed` 状态可以手动重试。
- **健康检查正常但向量写入失败**　核对模型接口地址、密钥、向量维度和 Qdrant 集合。集合初始化失败时服务仍可启动。更换向量模型后应使用匹配的集合并重新处理文档。
- **删除文档**　服务在数据库事务内软删除文档并清理任务、文本块和词汇上下文，随后尝试删除磁盘文件和向量。后两步失败只记录警告，排查时需查看后端日志。

## 测试与构建

```powershell
# 在项目根目录执行
go test -count=1 -v ./...
npm --prefix frontend run build
```

接口、Worker 和部分业务测试使用独立的 MySQL 库 `wordflow_test`，默认连接 `127.0.0.1:3307`。本地连接优先使用 `WF_TEST_MYSQL_PASSWORD`，未设置时，若项目根目录的 `.env` 指向本机 3307 端口且用户为 root，则沿用其中的 `DB_PASSWORD`。测试会清空测试表，若设置 `WF_TEST_MYSQL_ADMIN_DSN` 和 `WF_TEST_MYSQL_DSN`，请只指向专用测试实例和测试库。MySQL 不可用时相关用例会跳过，可在详细输出中检查 `SKIP`。模型调用和向量检索测试使用本地模拟服务或测试替身，无需真实 API 密钥。
