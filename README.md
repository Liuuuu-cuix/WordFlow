# 英语四六级阅读AI背词助手（WordFlow）

上传一篇英文文章后，你可以在原句里查看生词的含义，把想记的词加入单词本，按到期时间复习。[AI助手](#ai助手) 可以用读过的文章为错词出填空题，也能回答关于文章的问题，并附上检索到的原文片段。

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
    D --> G["AI助手 · 文章问答"]
    F --> I["AI助手 · 词汇练习"]
    I --> J["原句填空、释义拼写和错题重练"]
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
| `AI_MODEL`、`AI_RAG_MODEL` | 前者用于词汇提取、单词助手和词汇练习，后者用于文章问答。选择账号可调用的模型 |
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
3. 点击 `article.txt` 旁的「提问」，或进入「AI助手」的「文章问答」并选择该文件。提问“这座城市为什么在繁忙的道路旁植树？” 对照「参考原文片段」，检查回答是否提到改善空气质量。

## AI助手

顶部导航的「AI助手」入口为 `/assistant`。旧链接 `/agent` 和 `/chat` 分别跳转到「词汇练习」和「文章问答」。两个模式共用输入框，分别保留草稿。切换模式会取消正在进行的请求，已生成的练习和答题进度会保留到离开或刷新页面。

- **词汇练习**　可以从「复习」页点击「用错词练习」。查看词表或核对答案后，点击原句旁的「问这篇文章」，即可带着该文章进入问答。切回「词汇练习」能接着答题。
- **文章问答**　选择已处理完成的文章，输入问题或选用示例，点击「提问」。助手仅检索所选文章，回答下方按编号列出参考片段。模型服务会收到问题和检索到的相关片段。

已有 Docker 环境首次引入词汇练习接口时，在项目根目录运行 `docker compose up -d --build backend` 重新构建后端。两个接口都已可用时，合并入口只需更新前端。

### 试用词汇练习

1. 先按上面的示例上传植树短文。文章处理完成后，将候选词中的一个词加入单词本，在「复习」中选择「忘记了」。要保留自己的真实学习进度，可以用测试账号演示。
2. 输入「用今天忘记的单词，结合我上传的文章出题」，点击「开始任务」。任务记录会列出实际完成的步骤以及找到的词数和原句数。
3. 填入文章实际使用的词形。例如原句为 `The city planted trees.`，题干为 `The city ____ trees.`，答案是 `planted`。核对后可以回看原句、文件名、释义和可选的 AI 助记。跳过和答错的题可以单独重练。
4. 没有文章时，可直接给单词本加词，点击「快捷练习」里的「单词本新词」。这一路径不请求模型，不需要等待复习到期。

| 可以尝试的目标 | 预期结果 |
| --- | --- |
| 把昨天忘记的词放回文章原句，给我 5 道练习题 | 按昨天的「忘记了」记录去重选词，优先原句填空，缺少原句时改用释义拼写 |
| 列出近 7 天忘记或模糊的词和原句，不出题 | 直接查看词表、释义和已有出处 |
| 从到期的单词中选 3 个，考我拼写 | 按到期顺序选词，直接看中文写英文 |

**数据范围。** 错词只指「忘记了」，薄弱词包含「忘记了」和「模糊」。时间范围支持今天、昨天、近 7 天和近 30 天，后两者包含今天。按浏览器时区划分自然日，未传时区时采用服务端时区。仅从当前单词本选词，按最后一次符合条件的反馈排序，同一单词只出一次。无匹配记录时停止，不会偷偷切换到其他日期。

**原句和答案。** [原句查询](internal/repository/study_repository.go) 按单词 ID 匹配本人已处理完成、尚未删除的文章中保存的生词上下文。每词取最新一条不超过 600 字符的非空记录，检查文中词形是否以完整单词出现。未提取为候选词的段落不参与查找。指定只出原句填空时，缺少依据的词会跳过。[出题逻辑](internal/service/study_quiz.go) 从已有数据构造题干和答案。浏览器忽略答案大小写和首尾空白，按目标词形判分，不判同义词。成绩只在本轮页面中保留，刷新后清除，不写入复习记录。

### 词汇练习的调用方式及限制

登录后向 `POST /api/v1/ai/agent` 提交 JSON。`goal` 和 `preset` 二选一。

```json
{"goal":"用昨天忘记的单词出 5 道题，优先使用文章原句","timezone":"Asia/Shanghai"}
```

- **自由输入**　目标为 1–300 字。[模型客户端](internal/ai/study.go) 复用 `AI_MODEL` 和现有 JSON 对话接口。模型按轮选择一个工具，[服务端](internal/service/study_agent.go) 校验参数、执行并反馈结果。可用工具依次为选词（`review_words`、`due_words` 或 `notebook_words`）、按需检索（`find_sentences`）、输出（`show_words` 或 `make_quiz`）。不支持的目标可返回 `unsupported`。默认 5 个词，上限 10 个。最多执行 3 个工具，额外允许一次纠正无效选择，任务总超时 45 秒。模型请求沿用客户端的有限重试。
- **快捷练习**　例如 `{"preset":"recent","timezone":"Asia/Shanghai"}`。可选 `yesterday`、`recent`、`due` 和 `notebook`，分别对应昨天忘记的词、近 7 天薄弱词、当前到期词和近期加入单词本的词。每次最多 5 题，直接调用本地工具。原有服务启动配置仍然适用。
- **返回结果**　`data.status` 为 `quiz`、`words`、`empty` 或 `unsupported`，`items` 为题目或词条，`steps` 记录执行结果。模型异常或超时时，页面可取消、重试或选择快捷练习。
- **隐私**　自由输入会把目标文本、所选英文单词、可用工具和步骤统计发送给配置的模型服务。本功能不会把账号、原句或文件名自动附加到请求中。请勿在目标中输入敏感信息。用户身份来自登录状态，模型无法指定账号或文档编号。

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
| `POST /ai/agent` | 提交 `goal` 或 `preset` 及可选的 `timezone`，生成练习或查看单词与原句 |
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

单独验证 AI助手的词汇练习可执行 `go test -count=1 -v -run '^TestStudy' ./internal/ai ./internal/service ./internal/api`。模型协议和服务测试可离线执行。[接口测试](internal/api/study_api_test.go) 需要独立 MySQL 测试库，使用本地模拟模型验证多轮调用、用户隔离、日期边界、文档状态和快捷练习。

**真实模型任务评测**　对 40 条自建中文指令，使用 Qwen2.5-7B-Instruct 和独立 MySQL 合成数据，优化前后各执行两轮。按阶段提供工具说明后，任务成功率从 27/80（33.75%）提高到 59/80（73.75%），超时计失败。详见[题集、逐题记录与复测方法](eval/study/README.md)。运行 `go test -count=1 ./cmd/studyeval` 可离线复核已有成绩。

```powershell
# 在项目根目录执行
go test -count=1 -v ./...
npm --prefix frontend run build
```

接口、Worker 和部分业务测试使用独立的 MySQL 库 `wordflow_test`，默认连接 `127.0.0.1:3307`。本地连接优先使用 `WF_TEST_MYSQL_PASSWORD`，未设置时，若项目根目录的 `.env` 指向本机 3307 端口且用户为 root，则沿用其中的 `DB_PASSWORD`。测试会清空测试表，若设置 `WF_TEST_MYSQL_ADMIN_DSN` 和 `WF_TEST_MYSQL_DSN`，请只指向专用测试实例和测试库。MySQL 不可用时相关用例会跳过，可在详细输出中检查 `SKIP`。模型调用和向量检索测试使用本地模拟服务或测试替身，无需真实 API 密钥。
