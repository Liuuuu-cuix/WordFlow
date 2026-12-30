# WordFlow V2.2 · 英语四六级阅读 AI 背词助手

把读过的英文文章变成个人阅读库。上传 TXT 或文字版 PDF，挑选生词加入单词本，按记忆情况安排复习。读到熟悉的词，还可以翻出它在其他文章里的原句，比较含义，再换一篇练习。

**V2.2 新增长难句拆解、跨篇相似句式检索和 Agent 综合学习任务。** 在「对比阅读」里试试“找两篇文章中结构相近的让步从句，比较主句的主语和谓语”。点击结果中的文件名，可以回到原句和上下文。

[快速开始](#快速开始) · [从旧版升级](#从旧版升级) · [对比阅读](#对比阅读) · [界面预览](#界面预览) · [试读一篇短文](#试读一篇短文) · [AI 助手](#ai-助手) · [复习规则](#复习规则) · [系统设计](#系统设计) · [API 速查](#api-速查) · [常见问题](#常见问题) · [测试与构建](#测试与构建)

## 界面预览

学习首页显示今天到期的单词、每日目标和近 7 天或 14 天的学习趋势。截图来自桌面浏览器，账号、学习记录和 AI 回复均为演示数据。点击图片可查看大图。

[![WordFlow 学习首页，包含待复习词数、学习路线、每日目标和学习趋势图](docs/screenshots/dashboard.png)](docs/screenshots/dashboard.png)

<details>
<summary>展开查看我的资料、单词本、今日复习和 AI 助手</summary>

| 我的资料 · 上传文章，查看处理进度 | 单词本 · 查词，按学习状态筛选 |
| :---: | :---: |
| [![资料页的拖放上传区、文章列表和提问入口](docs/screenshots/documents.png)](docs/screenshots/documents.png) | [![单词本按词性展示释义、四六级等级和学习状态](docs/screenshots/notebook.png)](docs/screenshots/notebook.png) |
| **今日复习 · 翻看释义，反馈记忆情况** | **AI 助手 · 输入学习目标或选择快捷练习** |
| [![复习卡片显示 improve 的释义、三种记忆反馈和待复习列表](docs/screenshots/flashcards.png)](docs/screenshots/flashcards.png) | [![词汇练习可输入学习目标，也可以选择昨天的错词、薄弱词、到期词或新词](docs/screenshots/assistant.png)](docs/screenshots/assistant.png) |

</details>

## 快速开始

准备好 Docker Compose、Node.js 和 npm。以下命令使用 PowerShell 7，前端已在 Node.js 18.20.8 下通过构建。使用 Docker 运行后端时，宿主机无需安装 Go。

### 1. 配置环境变量

```powershell
git clone https://github.com/Liuuuu-cuix/WordFlow.git
Set-Location WordFlow
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
```

如果已有本地仓库，在项目根目录执行最后一行即可。编辑 `.env`，填写三个必填项。后端和词库导入工具启动时都会检查这些值。

| 必填项 | 用途 |
| --- | --- |
| `DB_PASSWORD` | MySQL 密码。Compose 首次创建数据库时会用它设置 root 密码 |
| `JWT_SECRET` | 用于签发登录令牌，请设置足够长的随机字符串 |
| `AI_API_KEY` | 模型服务密钥。请确认账号能调用所选的对话和向量模型 |

> 请将真实密钥保留在本地。处理文档时，后端会把文章片段发送给配置的模型服务，用于分析词义和生成向量。首次体验可以使用仓库里的 [City Trees.txt](docs/examples/City%20Trees.txt)。

<details>
<summary>查看模型、检索阈值、文件上传和端口配置</summary>

完整配置见 [环境变量模板](.env.example) 和 [配置读取逻辑](config/config.go)。

| 配置项 | 默认值或说明 |
| --- | --- |
| `SERVER_PORT`、`DB_PORT`、`QDRANT_PORT` | 宿主机端口分别为 `8080`、`3307`、`6333` |
| `DB_NAME`、`DB_USER` | 默认数据库为 `wordflow`，用户为 `root` |
| `JWT_EXPIRE_HOURS` | 默认 72 小时 |
| `AI_BASE_URL` | 模板使用 `https://api.siliconflow.cn/v1`，客户端拼接 `/chat/completions` 或 `/embeddings` |
| `AI_MODEL`、`AI_RAG_MODEL` | 前者用于词汇提取、单词助手和词汇练习，后者用于文章问答和对比阅读 |
| `EMBEDDING_MODEL`、`EMBEDDING_DIMENSION` | 默认为 `BAAI/bge-m3` 和 `1024`，向量维度须与 Qdrant 集合一致 |
| `RAG_MIN_SCORE` | 最低余弦相似度，默认 `0.7`，范围为 `[-1, 1]`。可用有答案和无答案的样本评估后调整，修改后重启后端 |
| `QDRANT_HOST`、`QDRANT_COLLECTION` | 本地 Go 进程默认连接 `127.0.0.1`，Compose 后端连接 `qdrant`，默认集合为 `wordflow` |
| `UPLOAD_DIR`、`UPLOAD_MAX_SIZE_MB` | 本地默认目录为 `./uploads`，单个文件上限默认为 10 MB |

</details>

### 2. 启动后端

```powershell
docker compose up -d --build
docker compose logs -f backend
```

[Compose](docker-compose.yml) 启动 MySQL 8.0、Qdrant 和 Go 后端。[容器入口脚本](scripts/docker-entrypoint.sh) 会先导入词库，再启动 API 和后台任务。看到 `http server listening` 后，按 `Ctrl + C` 退出日志跟踪，容器会继续运行。

<details>
<summary>开发后端时，也可以用 Go 1.26.1 或更高版本在本机运行</summary>

使用下面的命令代替上面的整套 Compose 启动命令。先启动数据库，等 MySQL 就绪后再导入词库、运行服务。

```powershell
docker compose up -d mysql qdrant
docker compose ps
# 等 mysql 显示 healthy 后继续
go run ./cmd/wordbank import -file data/words.csv
go run ./cmd/server
```

本地 Go 进程默认通过 `127.0.0.1:3307` 和 `127.0.0.1:6333` 访问 MySQL 与 Qdrant。启动时会自动迁移表结构、加载词库并尝试初始化向量集合。Compose 后端将文件保存在挂载到 `/app/uploads` 的命名卷里，切换运行方式时请留意上传目录的差异。

</details>

### 3. 启动前端

在项目根目录打开另一个终端，检查后端并启动前端。

```powershell
(Invoke-RestMethod 'http://localhost:8080/api/v1/health').data
npm --prefix frontend ci
npm --prefix frontend run dev
```

当健康检查返回 `status = ok` 和 `database = up` 时，API 已连通 MySQL。打开 [http://localhost:5173](http://localhost:5173)，点击「立即注册」。[Vite](frontend/vite.config.ts) 将 `/api` 转发到 `http://localhost:8080`，如果修改了后端端口，请同步更新代理目标。

**不上传文章也能先试用。** 在「单词本」搜索 `improve`，点击「加入」。进入「复习」，查看释义并选择「记住了」。首次记住后，下一次复习安排在一天后。回到「学习首页」即可查看记录。这几步无需调用模型。

## 从旧版升级

更新代码后保留原有 `.env` 和数据卷。在项目根目录重建 Compose 后端并启动前端。

```powershell
docker compose up -d --build backend
npm --prefix frontend ci
npm --prefix frontend run dev
```

后端启动时会自动迁移表结构。已完成的历史资料首次进入查询范围时，系统会利用保留的文本块补建句子和词频索引，无需重新上传，也不会为补建索引调用模型。资料较多时，第一次查询可能需要更长时间。详见[数据迁移与检索范围](docs/reading-v2.2.md#升级与数据)。

## 对比阅读

从「对比阅读」右上角点击 **管理资料**，分别上传[四篇示例短文](docs/examples/reading)中的 TXT 文件。等它们显示「已完成」，在上传历史里只勾选这四份，点击「对比所选 4 份」。切换下列任务时会保留选定范围。

### 一个词在三篇文章里出现了五次

在「词频与用法」搜索 `address`。默认合并常见词形变化，结果是 **3 份资料、5 次**。勾选「只看相同词形」再查一次，结果是 **2 份资料、3 次**。取消勾选后重新查询，点击「辨析本页用法」，再切换到「按词义看」。

| 资料 | 包含词形变化的次数 | 可以从原文发现什么 |
| --- | ---: | --- |
| [A · 降温中心](docs/examples/reading/A_Cooling_Centers.txt) | 3 | `address extreme heat` 和 `addresses that immediate need` 都表示应对问题，`the address of the nearest center` 指地址 |
| [B · 公交站遮阳](docs/examples/reading/B_Shade_at_Bus_Stops.txt) | 0 | `tackle the danger` 也表达应对的意思。可从 A 的第一句点「其他说法」查找，词频仍为 0 |
| [C · 优先植树](docs/examples/reading/C_Trees_First.txt) | 1 | 同样写到 `address extreme heat`，但作者建议把今年的降温预算全部用于植树 |
| [D · 学习时间](docs/examples/reading/D_Study_Hours.txt) | 1 | `addressed parents` 表示向家长讲话 |

次数由系统按原文位置统计。上表的释义是[人工标注的核对示例](docs/examples/reading/expected.json)，实际模型措辞和检索结果可能不同。每页最多辨析 12 处，页面会分别显示已辨析数量和总次数。

### 不同话题也能有相同句式

打开「长难句」，选择 A，点击「浏览原句」，再点第一句的「相似句式」。先试着跳过主语后面的 `that` 从句，找出两句主干，再点「展开拆解与翻译」核对。

> **A**　Although street trees can cool a neighborhood, **a city** that hopes to address extreme heat **must also protect residents** while the trees grow.
>
> **D**　Although longer study hours can help some students, **a school** that hopes to improve exam results **must also teach students** how to plan their work.

两句都由 `Although` 引出让步从句，主句的核心分别是 `a city … must also protect` 和 `a school … must also teach`。要比较作者的主张，可切换到「文章对读」，选 A 为参照，问“哪些文章支持短期防护和长期植树并行？哪位作者对今年的预算有不同意见？”

### 让 Agent 组织一次练习

在「综合任务」输入“比较 address 在不同文章中的意思，再换一篇文章考我”。有复习记录后，还可以试试“找出近 7 天反复忘记的多义词，讲解后出 5 道题”。

系统会在所选资料里找原句、辨析用法，从讲解文章以外的资料出题。素材不足时会提示实际题量。**换篇练习单独保存答题记录，不改变单词本复习时间。** 还可以从单词详情的「我在哪见过」和复习页的「换篇考我」直接进入。

## 试读一篇短文

用仓库里的 [City Trees.txt](docs/examples/City%20Trees.txt) 试试原句填空。单词本会把文中的 `planted` 记作原形 `plant`，填空时则要写出文章里实际出现的词形。

> The city **planted** trees along busy roads to improve air quality. The new trees also provide shade and help protect the local environment. Their roots absorb rainwater and reduce the risk of flooding.

1. **上传文章。** 在「我的资料」中将文件拖入上传区。点击「刷新状态」，等文章显示「已完成」。扫描版 PDF 需要先做 OCR。
2. **挑选生词。** 点击「查看词汇」，对照文中形式、语境释义和原文句子。勾选想记的词，再点击「添加所选」。具体候选词会随模型输出而变化。
3. **练习原句。** 打开「AI 助手」中的「词汇练习」，选择「单词本新词」。如果选中了 `plant` 且找到了这条原句，题目会是 `The city ____ trees along busy roads to improve air quality.`，答案是 `planted`。核对答案后可以查看完整原句。
4. **追问文章。** 点击题目出处旁的「问这篇文章」，或在「我的资料」点击文章旁的「提问」。输入「这座城市为什么在繁忙的道路旁植树？新种的树还有哪些作用？」再用「全文依据」核对改善空气质量、遮荫和降低洪涝风险这几处信息。

| 从原句中选择生词 | 核对答案和出处（图中使用昨天的错词） |
| :---: | :---: |
| [![City Trees.txt 的候选词汇，plant 对应原文中的 planted，语境义为种植](docs/screenshots/candidates.png)](docs/screenshots/candidates.png) | [![在昨天的错词练习中填入 planted 后，查看原形、释义、完整原句和任务记录](docs/screenshots/quiz.png)](docs/screenshots/quiz.png) |

<details>
<summary>查看文章问答示例和英文出处</summary>

[![AI 助手回答城市植树的目的，并列出 City Trees.txt 中对应的英文片段](docs/screenshots/article-qa.png)](docs/screenshots/article-qa.png)

</details>

## AI 助手

在左侧导航打开「AI 助手」，可以在「词汇练习」和「文章问答」之间切换。两个模式各自保留输入草稿，按 `Ctrl + Enter` 可提交。切换模式会取消正在进行的请求，已生成的练习和答题进度会保留到离开或刷新页面。

### 词汇练习

| 想做什么 | 可以这样操作 |
| --- | --- |
| 马上练一组 | 在「快捷练习」中选择「昨天忘记的词」「近 7 天薄弱词」「当前到期词」或「单词本新词」。每组最多 5 题，服务端直接从已有记录出题，无需调用模型 |
| 用错词出题 | 从「复习」点击「用错词练习」，输入「把昨天忘记的词放回文章原句，给我 5 道练习题」 |
| 回看原句 | 输入「列出近 7 天忘记或模糊的词和原句，不出题」 |
| 练习拼写 | 输入「从到期的单词中选 3 个，考我拼写」 |

**选词范围**　错词指选择了「忘记了」的词，薄弱词还包括「模糊」。可指定今天、昨天、近 7 天或近 30 天，后两项包含今天。按浏览器时区划分自然日，未传时区时使用服务端时区。系统只选当前单词本里的词，按最后一次符合条件的反馈时间排序并去重。找不到记录时会提示调整范围。

**题型与判分**　自动出题优先使用原句，缺少原句时改考释义拼写。指定只做原句填空时会跳过缺少原句的词。判分忽略大小写和首尾空白，按目标词形匹配。可以单独重练跳过和答错的题。练习成绩只保留在当前页面，不影响复习计划和统计。

### 文章问答

提问前选择一篇已处理完成的文章。单篇短文按顺序读取全文，长文检索相关片段。没有达到相似度阈值的片段时，页面会提示依据不足。要对比多篇文章，可以从「AI 助手」进入「跨篇任务」，也可以在「我的资料」中勾选文章。

### 数据发送范围

| 操作 | 配置的模型服务会收到什么 |
| --- | --- |
| 上传文章并处理 | 用于提取词义的文本块和候选词，以及用于生成向量的文本块 |
| 在单词本点击「详情 / AI」 | 根据所用功能发送目标词，生成语境释义时还会发送相应句子 |
| 词汇练习中的自由输入 | 目标文字、选中的英文单词、可用工具和执行情况。系统在 WordFlow 内查找原句，不会自动附上账号、原句或文件名 |
| 单篇问答 | 问答模型接收问题和短文全文或长文片段。需要检索时向量模型接收问题 |
| 对比阅读 | 本地查询词频和浏览原句无需模型。辨义、结构拆解、跨篇对读和综合任务按需发送学习目标、选中词形、语境、已有义项或候选资料的原文。语义检索可将问题或参照原文发给向量模型 |

<details>
<summary>查看词汇练习的请求示例、工具调用和限制</summary>

登录后向 `POST /api/v1/ai/agent` 提交 JSON，`goal` 和 `preset` 二选一。

```json
{
  "goal": "用昨天忘记的单词出 5 道题，优先使用文章原句",
  "timezone": "Asia/Shanghai"
}
```

- **自由输入**　目标长度为 1–300 字，默认选 5 个词，最多 10 个。[模型客户端](internal/ai/study.go) 每轮提供当前可用的工具，[服务端](internal/service/study_agent.go) 校验并执行。先选词（`review_words`、`due_words` 或 `notebook_words`），按需查原句（`find_sentences`），再生成词表或练习（`show_words` 或 `make_quiz`）。最多执行 3 个工具，额外允许一次纠错，任务总超时 45 秒。
- **快捷练习**　例如 `{"preset":"recent","timezone":"Asia/Shanghai"}`。`yesterday`、`recent`、`due` 和 `notebook` 分别对应昨天忘记的词、近 7 天薄弱词、当前到期词和近期加入单词本的词。
- **原句来源**　[原句查询](internal/repository/study_repository.go) 只读取本人已完成且未删除的文章中保存的候选词上下文。每词取最新一条不超过 600 字符的非空记录。[出题逻辑](internal/service/study_quiz.go) 检查文中词形是否以完整单词出现，再用原句构造题干和答案。
- **返回结果**　`data.status` 为 `quiz`、`words`、`empty` 或 `unsupported`。`items` 包含题目或词条，`steps` 记录各步结果。异常或超时时可以重试或改用快捷练习。

前端入口为 `/assistant`。旧链接 `/agent` 和 `/chat` 分别跳转到词汇练习和文章问答。旧版 Docker 后端如果缺少练习接口，在项目根目录运行 `docker compose up -d --build backend`。

</details>

## 复习规则

新加入单词本的词立即进入待复习列表。可以从右侧列表选词，按空格键切换释义，再点击按钮或按数字键提交反馈。[调度算法](internal/algorithm/review_algorithm.go) 根据当前记忆阶段和本次反馈安排下次复习。

| 快捷键 | 反馈 | 下次复习 | 记忆阶段 |
| :---: | --- | --- | --- |
| `1` | 忘记了 `FORGOT` | 10 分钟后 | 保持不变 |
| `2` | 模糊 `VAGUE` | 24 小时后 | 降一级，最低为 0 |
| `3` | 记住了 `REMEMBERED` | 依次间隔 1、2、4、7、15、30 天 | 每次升一级，走完 30 天间隔后再次记住即标为已掌握 |

首页的复习正确率是「记住了」的次数占全部复习次数的比例。每日目标默认为新增 10 个词、复习 20 次。点击铅笔图标可以调整，目标按账号保存在当前浏览器中，不改变复习时间。

## 系统设计

[桌面前端](frontend/src) 使用 Vue 3、TypeScript、Pinia、Element Plus 和 ECharts。[Go 后端](internal/app/app.go) 在同一进程中运行 Gin HTTP API 和后台 Worker，通过 GORM 访问 MySQL。Qdrant 保存文章片段的向量和检索所需的原文。

```mermaid
flowchart LR
    A["上传 TXT / PDF"] --> B["后台解析与分块"]
    B --> C["匹配四六级词库<br/>提取语境释义"]
    C --> D["选词加入单词本"]
    D --> E["按期复习"]
    E --> F["用错词练习"]
    C -->|已保存的原句| F
    B --> G["生成向量<br/>写入 Qdrant"]
    G --> H["按用户与资料范围检索"]
    H --> I["长文问答与跨篇语义检索"]
    B --> S["短文问答直接读取全文"]
    B --> J["MySQL 记录原句、词形和结构线索"]
    J --> K["词频、语境辨义与句式对照"]
    K --> L["Agent 综合学习任务"]
    E -->|近期薄弱词| L
    I -->|候选原文| L
    L --> M["对照讲解或换篇练习"]
```

- **文档处理**　上传时在同一事务中创建文档和任务记录。[解析器](internal/parser/parser.go) 提取文本、清理空白，并按段落和句子分块。[Worker](internal/worker/worker.go) 收到上传通知后开始处理，也会每 5 秒扫描一次待处理任务。每个进程最多并发处理 2 个任务，单次超时 5 分钟。
- **词汇提取**　[词库匹配](internal/vocab/bank.go) 识别单词及常见词形变化。[提取步骤](internal/service/extraction_step.go) 每块最多选 60 个候选词，每批最多提交 8 个。模型分析语境释义、重要程度和用法。后端[校验输出](internal/ai/extractor.go)，按词库原形在批内去重。
- **查词与释义**　单词本支持按前缀和等级搜索。点击「详情 / AI」可以查看语境释义、例句、近义词辨析和记忆技巧。[单词助手](internal/service/ai_service.go) 每次根据句子解释词义，其余三项按单词缓存。
- **文章问答**　[问答服务](internal/service/rag_service.go) 校验文档归属与状态。原文不超过 8 块、合计不超过 8000 字节时按原序读取全文，`full_text=true`。其他情况按用户和文档检索最多 5 个达标片段。
- **词频与句式**　[阅读索引](internal/reading/index.go) 单独记录每次出现的位置，统计不受每块 60 个候选词的限制。[句式检索](internal/reading/syntax.go) 按从句、修饰和谓语等线索筛选其他文章里的句子，再由模型比较结构，服务端核对主语、谓语和从句片段是否出自原文。
- **跨文档 RAG**　[语义检索](internal/reading/retrieval.go) 在本人资料范围内查询篇章和段落向量，按文档归并后从 MySQL 回查原句。手动选择不超过 6 份资料对读时直接逐篇取文，较长资料会标明使用了节选。引用校验能确认出处，结论仍需结合原文判断。
- **综合学习任务**　[阅读 Agent](internal/reading/agent.go) 根据学习目标选择允许的工具。后端校验选定范围和参数，按需查询薄弱词、选取语境、辨义、出题和判分。单次任务最多 10 题，超时为 90 秒。
- **复习记录**　[复习记录与单词状态](internal/repository/review_repository.go) 在同一事务中写入。`request_id` 的唯一索引防止同一次反馈重复记账。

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
| `POST /reading/query` | 指定 `action` 和 `scope`。`all` 使用本人的全部已完成资料，`selected` 需同时传 `document_ids`。详见[阅读接口及请求示例](docs/reading-v2.2.md#http-接口) |
| `POST /reading/submit` | 提交 `occurrence_id`、`kind`、`value` 和 `request_id`，核对词义或原词形。重试时复用同一提交标识 |
| `GET /reviews/today`、`POST /reviews/submit` | 查询当前已到期的单词，提交 `user_word_id`、`feedback` 和 `request_id` |
| `GET /statistics/overview`、`GET /statistics/daily?days=14`、`GET /statistics/review` | 查看学习总览、每日趋势和复习反馈分布 |

提交复习时，`user_word_id` 取自 `GET /reviews/today` 返回条目的 `id`，与公共词库的 `word_id` 不同。每次新反馈生成唯一的 `request_id`，网络重试时沿用原值。

## 常见问题

**文档一直在处理中，怎样排查？**

先点击「刷新状态」，再通过 `docker compose logs --tail 100 backend` 或状态接口查看 `error_message` 和 `attempts`。临时错误最多自动尝试 3 次，无法打开文件或提取不到文本时直接失败。只有状态为 `failed` 的文档可以手动重试。后端重启时会把遗留的 `processing` 任务重新排队。

**健康检查正常，为什么文章处理或问答仍会失败？**

健康检查只验证 API 和 MySQL。请核对模型地址、密钥、模型权限、向量维度和 Qdrant 集合。集合初始化失败时后端仍可启动。更换向量模型后应使用匹配的集合并重新处理文档。

**词库有多少词，如何更新？**

[默认词库](data/words.csv) 包含 5,781 个词条，其中四级 3,786 个、六级 1,995 个。释义按词性分组，联合词性写作 `vt. & vi.`。原词表转换产生的 4 个残片（`ar`、`ath`、`h`、`nj.`）保留空释义。

更新 CSV 后，使用 Docker 时执行 `docker compose up -d --build backend`，本地运行时执行 `go run ./cmd/wordbank import -file data/words.csv`。导入按单词更新，保留已有单词 ID 和复习记录。只更新释义时刷新页面即可，新增单词后需要重启本地后端以重新加载匹配词表。

**删除资料会清理哪些数据？**

后端在数据库事务中软删除文档并清理任务、文本块、词汇上下文、原句、单词出现位置、缓存义项和对应的换篇练习记录，随后尝试删除磁盘文件和向量。文件或向量清理失败时，后端会在日志中记录警告。

## 测试与构建

> **测试会清空测试表。** 接口、Worker 和部分业务测试默认连接 `127.0.0.1:3307` 上的独立数据库 `wordflow_test`。自定义 `WF_TEST_MYSQL_ADMIN_DSN` 和 `WF_TEST_MYSQL_DSN` 时，请只指向专用测试实例和测试库。

在项目根目录运行以下命令。前端构建包含 TypeScript 类型检查，运行 Go 测试需要 Go 1.26.1 或更高版本。

```powershell
npm --prefix frontend run test:reading
npm --prefix frontend run build
go test -count=1 -v ./...
```

[测试工具](internal/testutil/db.go) 优先使用 `WF_TEST_MYSQL_PASSWORD`。若未设置，且根目录的 `.env` 指向本机 3307 端口、用户为 root，则沿用其中的 `DB_PASSWORD`。MySQL 不可用时，部分测试会跳过，可在详细输出里检查 `SKIP`。模型与向量检索测试使用本地模拟服务或测试替身。

### 对比阅读回归测试

[Vue 组件测试](frontend/tests/reading.test.mjs) 检查管理资料入口、范围选择、词频展示、句子拆解和练习进度。[后端测试](internal/reading/library_test.go) 覆盖历史资料回填、重复词、跨账号隔离、句式筛选及引用核对。

如需用本机 Qdrant 验证上传、跨篇检索、长短文问答和删除清理，可在 MySQL 和 Qdrant 启动后运行[完整流程测试](internal/api/reading_api_test.go)。

```powershell
$env:WF_TEST_QDRANT = "1"
try {
    go test -count=1 -v ./internal/api -run '^TestReadingWorkflow$'
} finally {
    Remove-Item Env:WF_TEST_QDRANT
}
```

测试在 `127.0.0.1:6333` 创建临时集合，结束后自动清理。对话模型和向量模型返回固定的测试数据，结果用于验证流程。下方的词汇练习评测仅覆盖 `/ai/agent`，跨篇任务的真实模型准确率尚未评测。

### 词汇练习评测

```powershell
# 验证模型协议、工具调用与接口行为
go test -count=1 -v -run '^TestStudy' ./internal/ai ./internal/service ./internal/api
# 离线复核已保存的评测成绩
go test -count=1 ./cmd/studyeval
```

[接口测试](internal/api/study_api_test.go) 使用独立 MySQL 测试库验证多轮调用、用户隔离、日期边界、文档状态和快捷练习。

在 40 条自建中文指令上，使用 Qwen2.5-7B-Instruct 和合成学习记录，优化前后各执行两轮。分阶段提供工具说明后，任务成功率从 27/80（33.75%）提高到 59/80（73.75%），超时计为失败。两轮使用同一组指令，详见[题集、逐题记录与复测方法](eval/study/README.md)。
