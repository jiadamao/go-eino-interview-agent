# Eino + Hertz 项目完整学习路线

## 文档目标

这份文档的目标不是让你“把文件看完”，而是让你分两阶段完成学习：

1. 第一阶段：掌握主链路，真正入门项目
2. 第二阶段：补齐非主链路、并发模型、生成机制和设计取舍，逐步接近“彻底理解项目”

学完第一阶段后，你应该能：

- 讲清主架构
- 跟懂面试主链路
- 理解 Eino 在项目里的主要接法
- 做小范围代码修改

学完第二阶段后，你应该能：

- 讲清整个系统的核心设计
- 区分不同 AI 调用范式
- 独立排查一条复杂链路
- 做中等复杂度改动而不容易改坏

## 先建立一个正确认知

本项目不是所有 AI 调用都走同一种模式，至少有三种：

- `mianshi`：`Agent + Runner + SSE`
- `prediction`：`Agent + Runner + 普通 JSON 响应`
- `resume upload`：`Go 直调 Tool + 直调 ChatModel.Generate`

学习时一定要同时看至少两条不同范式的链路，否则很容易把项目误解成“所有 AI 都是 Agent + SSE”。

## 项目地图

后端核心目录：

- `backend/main.go`：启动入口，初始化 DB、Redis、MQ、Hertz
- `backend/idl/`：接口定义，供 Hertz 代码生成使用
- `backend/api/router/`：生成的路由注册代码
- `backend/api/handler/interview/`：Handler 层，部分为生成骨架上补业务
- `backend/api/handler/interview/mianshi/`：SSE 面试引擎、会话管理、事件发送
- `backend/chatApp/chat/`：Eino 模型工厂
- `backend/chatApp/tool/`：Eino Tool 封装
- `backend/chatApp/agent/`：Agent 定义和 Prompt
- `backend/chatApp/agent_service/`：统一 Agent 调用服务层
- `backend/chatApp/agent/service/`：简历解析流水线
- `backend/internal/service/`：业务 service 层
- `backend/internal/model/`：数据库模型和 DAO
- `backend/internal/mq/`：MQ 抽象、Redis 队列、消费者

生成代码和手写代码的边界：

- `backend/api/model/**`：基本都是生成代码
- `backend/api/router/**`：生成代码为主
- `backend/api/handler/**`：带生成标记，但通常会继续承载手写业务
- `backend/chatApp/**`、`backend/internal/**`：业务核心

## 第一阶段：掌握主链路

### 阶段目标

第一阶段结束后，你应该能解释：

- 服务怎么启动
- 路由怎么进 Handler
- 一场面试是怎么从 HTTP 请求走到 Agent 的
- 用户提交答案怎么和正在运行的面试引擎接起来
- 问答和评估结果落到哪里

---

### 第 1 步：先看启动和生成机制

阅读顺序：

1. `backend/main.go`
2. `backend/internal/config/config.go`
3. `backend/internal/repository/database.go`
4. `backend/internal/repository/redis.go`
5. `backend/api/router/interview/api.go`
6. `backend/idl/api.thrift`
7. `backend/idl/mianshi/mianshi.thrift`
8. `backend/idl/interviews/interviews.thrift`
9. `backend/idl/prediction/prediction.thrift`

这一部分最重要的纠偏点：

- `backend/idl/api.thrift` 只是聚合入口，不是具体接口定义主战场
- 真正带 `api.get/api.post/api.put/api.delete` 注解的是子文件
- `hz update --idl ./idl/api.thrift --enable_extends` 会根据这些子 IDL 生成路由和 handler 骨架

这一部分要回答的问题：

- 服务怎么启动
- DB/Redis/MQ 在哪里初始化
- 路由在哪里注册
- 哪些文件是生成的
- `api.thrift` 和各个子 thrift 是什么关系

---

### 第 2 步：打通主链路一，流式面试

最适合先学的主链路：

- `POST /api/mianshi/stream/start`

阅读顺序：

1. `backend/idl/mianshi/mianshi.thrift`
2. `backend/api/handler/interview/mianshi_service.go`
3. `backend/api/handler/interview/mianshi/types.go`
4. `backend/api/handler/interview/mianshi/events.go`
5. `backend/api/handler/interview/mianshi/utils.go`
6. `backend/api/handler/interview/mianshi/engine.go`
7. `backend/chatApp/agent_service/interview/interview_agent_service.go`

这一部分要搞懂：

- 为什么这里用 SSE，而不是普通 JSON
- 为什么“开始面试”和“提交答案”是两个接口
- 为什么中间要用 `SessionManager + session_id + AnswerChan`
- 为什么引擎是一题一题生成
- `WaitForAnswerWithHeartbeat` 做了什么
- `RunInterviewLoop` 和 `SubmitMianshiAnswer` 是怎么并发协作的

学完后，你应该能自己口述：

`HTTP 请求 -> 创建面试记录 -> 创建 Session -> 启动面试引擎 goroutine -> Agent 生成问题 -> SSE 推送问题 -> 用户提交答案 -> AnswerChan 唤醒引擎 -> 下一轮`

---

### 第 3 步：专项学习 Eino 集成逻辑

这是理解 AI 集成最关键的一部分，建议按“自底向上”看。

#### 3.1 模型层

阅读文件：

- `backend/chatApp/chat/openAi.go`
- `backend/internal/model/user_model.go`
- `backend/internal/service/user/impl/user_model_impl.go`
- `backend/internal/service/common/util.go`

要理解的点：

- 用户默认模型是怎么从 DB 读出来的
- API Key 为什么是加密存储、运行时解密
- 用户配置怎么映射成 `ChatModelConfig`
- 当前真实边界是 “OpenAI-compatible 接口适配”，不是按 `protocol` 自动分发多协议

#### 3.2 工具层

阅读文件：

- `backend/chatApp/tool/get_resume_info_tool.go`
- `backend/chatApp/tool/get_mianshi_info_tool.go`
- `backend/chatApp/tool/pdfParserTool.go`

要理解的点：

- `utils.InferTool(...)` 怎么把 Go 函数变成 Eino Tool
- Tool 的输入输出结构体怎么设计
- Tool 可以被 Agent 调，也可以被 Go 直调
- 为什么 PDF 解析更适合放在业务流水线里先做，而不是一律交给 Agent 决策

#### 3.3 Agent 层

阅读文件：

- `backend/chatApp/agent/interview/comprehensive/school_comprehensive_agent.go`
- `backend/chatApp/agent/interview/comprehensive/social_comprehensive_agent.go`
- `backend/chatApp/agent/interview/specialized/go_agent.go`
- `backend/chatApp/agent/interview/specialized/java_agent.go`
- `backend/chatApp/agent/interview/specialized/mysql_agent.go`
- `backend/chatApp/agent/interview/specialized/redis_agent.go`
- `backend/chatApp/agent/interview/specialized/mq_agent.go`
- `backend/chatApp/agent/interview/comprehensive/constants.go`
- `backend/chatApp/agent/interview/specialized/constants.go`

要理解的点：

- `Instruction + Model + ToolsConfig + MaxIterations` 怎么组装成 Agent
- 不同面试类型怎么映射到不同 Prompt
- 简历工具在什么场景下会被挂到 Agent 上
- 本项目表层用的是 `ChatModelAgent`，底层更接近单 Agent ReAct 组合原语

#### 3.4 Agent 服务层

阅读文件：

- `backend/chatApp/agent_service/interview/interview_agent_service.go`

要理解的点：

- Agent 类型是怎么被选择出来的
- `adk.NewRunner(...).Run(...)` 怎么驱动 Agent 执行
- 当前项目消费的是消息级输出，不是 token 级流式输出
- callback 和最终返回值语义怎么区分
- 为什么最终结果更适合用返回值解析，而 callback 更适合只消费过程消息

---

### 第 4 步：理解 Hertz + Eino 的协同边界

记住一句话：

- Hertz 负责协议层、鉴权、参数解析、SSE 输出
- Eino 负责模型调用、工具调用、Agent 推理
- Engine 和 service 负责业务流程编排

推荐串着看：

1. `backend/idl/mianshi/mianshi.thrift`
2. `backend/api/router/interview/api.go`
3. `backend/api/handler/interview/mianshi_service.go`
4. `backend/api/handler/interview/mianshi/engine.go`
5. `backend/chatApp/agent_service/interview/interview_agent_service.go`

你最好能把每层总结成一句话：

- IDL：定义接口契约
- Router：把路径映射到 Handler
- Handler：做鉴权、校验、Session 初始化、响应模式设置
- Engine：控制业务执行顺序
- AgentService：作为业务层进入 Eino 的桥

---

### 第 5 步：学习 MQ 和异步评估链路

阅读顺序：

1. `backend/internal/mq/mq.go`
2. `backend/internal/mq/redis_queue.go`
3. `backend/internal/mq/consumer.go`
4. `backend/chatApp/agent/record_evaluation/record_evaluation_agent.go`
5. `backend/chatApp/agent/record_evaluation/answer_record_agent.go`
6. `backend/chatApp/agent/record_evaluation/constant.go`
7. `backend/chatApp/agent_service/evaluation/record_evaluation_service.go`
8. `backend/chatApp/agent_service/evaluation/answer_record_service.go`

要理解的点：

- 为什么“面试问答”和“评估生成”拆成同步 + 异步两段
- MQ 消息类型怎么设计
- Redis Pub/Sub 为什么能先充当这个项目里的队列传输层
- 评估 Agent 为什么要通过 `get_mianshi_info` 再回查 DB
- 查询接口为什么会有“异步没结果就同步补算”的降级逻辑

可以记成：

`面试结束 -> 保存对话 -> 发布 MQ -> 消费者收到 -> 评估 Agent 执行 -> 解析 JSON -> 保存评估表`

---

### 第 6 步：补持久化模型，形成业务闭环

优先阅读：

- `backend/internal/model/interview_record.go`
- `backend/internal/model/interview_dialogue.go`
- `backend/internal/model/interview_evaluation.go`
- `backend/internal/model/answer_report.go`
- `backend/internal/model/user_model.go`

要理解的点：

- 哪张表存面试主记录
- 哪张表存原始问答
- 哪张表存综合评估
- 哪张表存逐题报告
- 哪张表存用户模型配置

到这一步，你应该能把“运行时流程”和“最终数据落点”一一对上。

---

### 第一阶段推荐 7 天计划

#### 第 1 天

- 看启动、配置、DB、Redis、路由注册、IDL 生成机制
- 输出：一张简单架构图

#### 第 2 天

- 看流式面试 Handler、SessionManager、Engine
- 输出：`StartMianshiStream` 的时序图

#### 第 3 天

- 看 Eino 模型工厂和用户模型配置
- 输出：解释“用户模型配置如何变成 Eino ChatModel”

#### 第 4 天

- 看 Tool 和 Agent 定义
- 输出：解释“Go 函数如何变成 Tool，Prompt/Model/Tool 如何变成 Agent”

#### 第 5 天

- 看 Runner 和 AgentService 的执行链
- 输出：解释业务代码是怎么调用 Eino 的

#### 第 6 天

- 看 MQ 和评估服务
- 输出：解释同步链路、异步链路和降级逻辑

#### 第 7 天

- 看持久化模型并做一个小改动
- 输出：通过改代码验证自己真的理解了系统

---

### 第一阶段完成标准

如果你能不看代码，直接讲清楚下面这些，就说明你已经真正入门这个项目：

1. 用户配置的模型是怎么接到 Eino 上的
2. 一个 Hertz 请求是怎么触发面试 Agent 的
3. 面试循环是怎么等待用户答案的
4. 问答和评估结果分别落到哪里
5. 异步评估是怎么生成、消费和查询的

## 第二阶段：真正吃透项目

### 阶段目标

第二阶段不是再“看一遍主链路”，而是补全你对整个系统的理解，让你逐步能回答：

- 这个项目里到底有多少种 AI 调用范式
- 为什么不同链路选了不同技术方案
- 并发模型为什么这样设计
- 生成代码和手写代码边界在哪里
- 如果要扩展成多实例、内部 gRPC 化、多协议模型层，哪些地方会先变

---

### 第 1 步：补齐两条非主链路

#### 1. 简历上传与解析链路

阅读文件：

- `backend/api/handler/interview/interviews_service.go`
- `backend/chatApp/agent/service/resume_service.go`
- `backend/chatApp/tool/pdfParserTool.go`
- `backend/internal/model/resume.go`

要回答：

- 为什么上传简历不用 SSE
- 为什么 PDF 解析是 Go 直调 Tool
- 为什么简历解析直接 `chatModel.Generate(...)`
- 为什么这里不是典型的 Agent 驱动链路
- 文件最终怎么落库

#### 2. 押题链路

阅读文件：

- `backend/api/handler/interview/prediction_service.go`
- `backend/internal/service/prediction/impl/prediction_impl.go`
- `backend/chatApp/agent/prediction/prediction_agent.go`

要回答：

- 为什么押题用了 Agent + Runner，但不用 SSE
- 为什么这里最终是一次性返回 JSON
- follow_up 为什么要做兼容处理

这一步做完后，你会真正看到本项目里至少三种 AI 接入范式。

---

### 第 2 步：把接口生成机制吃透

重点看：

- `backend/idl/api.thrift`
- `backend/idl/interviews/interviews.thrift`
- `backend/idl/mianshi/mianshi.thrift`
- `backend/idl/prediction/prediction.thrift`
- `backend/api/router/interview/api.go`
- `backend/api/router/interview/middleware.go`

你要彻底搞懂：

- `api.thrift` 为什么只是聚合入口
- 具体路由注解在哪些子文件里
- `hz update --idl ./idl/api.thrift --enable_extends` 到底做了什么
- 哪些文件会被覆盖
- 哪些文件适合补业务逻辑
- Thrift 在这个项目里更多扮演“接口定义 + 代码生成输入”的角色，而不是运行时 RPC 协议

---

### 第 3 步：把并发模型真正讲明白

重点看：

- `backend/api/handler/interview/mianshi/types.go`
- `backend/api/handler/interview/mianshi/utils.go`
- `backend/api/handler/interview/mianshi_service.go`

要搞懂：

- `SessionManager` 为什么要做成全局单例
- `RWMutex` 保护的是什么
- `AnswerChan` 负责什么
- `CancelFunc` 负责什么
- 为什么既用了 channel 又用了 mutex
- 为什么这套设计单机可行，但多实例会有问题

如果你能把 `SessionManager + session_id + AnswerChan + SSE goroutine` 讲顺，这一块就算真的吃透了。

---

### 第 4 步：把 Agent 执行机制吃透

重点看：

- `backend/chatApp/agent_service/interview/interview_agent_service.go`
- `backend/chatApp/agent_service/interview/interview_agent_service_test.go`
- Eino ADK 源码：
  - `github.com/cloudwego/eino@v0.5.11/adk/chatmodel.go`
  - `github.com/cloudwego/eino@v0.5.11/adk/react.go`
  - `github.com/cloudwego/eino@v0.5.11/adk/interface.go`

要搞懂：

- `ChatModelAgent` 在项目里到底是什么原语
- 为什么说它底层更接近 ReAct Graph
- `MessageOutput` 是谁包装出来的
- assistant 输出和 tool 输出为什么都会进 `MessageOutput`
- callback 为什么不等于最终结果
- 为什么“最终结果用返回值解析，callback 只消费过程消息”更清晰

---

### 第 5 步：补足系统设计取舍

你要逼自己回答这些“为什么”：

- 为什么这里用 SSE，不用 WebSocket
- 为什么上传简历不用 Agent 决策 PDF 解析
- 为什么评估拆成 MQ 异步
- 为什么用户模型配置要放 DB，不写死配置
- 为什么当前模型层统一走 OpenAI-compatible
- 为什么对前端主接口继续保留 Hertz/HTTP，而不是直接整体换 gRPC

这一步的目标不是记代码，而是能讲清楚：

`这样设计的收益是什么，限制是什么，替代方案是什么。`

---

### 第 6 步：做 3 个真正有价值的小改动

建议做这 3 个：

1. 给面试自然结束路径补状态更新
2. 给某个 Agent 增加一个新 Tool
3. 给某条链路加完整 trace 日志并定位一次问题

这 3 个改动分别能让你真正掌握：

- 生命周期一致性
- Tool/Agent 集成
- 运行时排障

---

### 第二阶段推荐 7 天计划

#### 第 8 天

- 跑通简历上传与解析链路
- 输出：解释为什么这里不用 Agent 主导全流程

#### 第 9 天

- 跑通押题链路
- 输出：解释为什么这里是 Agent + Runner + 普通 JSON

#### 第 10 天

- 吃透 IDL 生成机制
- 输出：讲清 `api.thrift`、子 thrift、生成代码之间关系

#### 第 11 天

- 专门学习并发模型
- 输出：自己画出 `StartMianshiStream` 和 `SubmitMianshiAnswer` 的交互图

#### 第 12 天

- 深入 Eino ADK 的 `ChatModelAgent / react / MessageOutput`
- 输出：讲清消息是怎么一步步被包装到 `MessageOutput` 的

#### 第 13 天

- 复盘系统设计取舍
- 输出：列出至少 5 个“为什么这样设计”

#### 第 14 天

- 做 1~2 个中等复杂度小改动
- 输出：提交自己的总结文档或架构图

---

### 第二阶段完成标准

如果你能做到下面这些，就说明你已经非常接近“彻底理解项目”了：

1. 能同时讲清三条 AI 链路：
   - 面试流
   - 简历解析
   - 押题
2. 能说明项目里至少三种 AI 调用范式的区别
3. 能解释 `SessionManager + AnswerChan + SSE` 的协作机制
4. 能解释 `ChatModelAgent` 在项目里到底是什么组合原语
5. 能解释为什么 `MessageOutput` 是框架包装出来的
6. 能独立做一次中等复杂度修改而不改坏主链路

## 学习时的实践建议

- 先看手写代码，再看生成代码
- 一次只跟一条活链路
- 每学完一个阶段，就自己画一次时序图
- 对每个文件只回答 3 个问题：

1. 输入是什么
2. 输出是什么
3. 下一层是谁

## 当前实现里需要特别注意的点

- 面试自然结束时会发送 SSE `complete` 并发布 MQ，但不会自动把 `interview_record.status` 更新成 `completed`
- `SessionManager` 是进程内内存单例，多实例部署时会遇到粘性路由或会话共享问题
- 当前模型层更接近 OpenAI-compatible 适配，而不是完整的多协议抽象
- 当前 Agent 输出消费是消息级，不是 token 级
- `api.thrift` 只是聚合入口，不要把它当成所有接口的具体定义主文件

## 最终判断标准

你可以把自己的理解程度分成四档：

1. 看懂目录结构
2. 看懂主链路
3. 能改代码、修小问题
4. 能解释系统设计取舍，并能安全做中等复杂度改动

这份文档的目标，是带你从第 1 档走到第 3 档，并逐步冲击第 4 档。
