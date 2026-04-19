package mianshi

import (
	"ai-eino-interview-agent/internal/mq"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"time"

	"ai-eino-interview-agent/chatApp/agent_service/interview"
	"ai-eino-interview-agent/internal/model"
	interviewservice "ai-eino-interview-agent/internal/service/interviews"
)

// InterviewDialogueData 对话数据结构
type InterviewDialogueData struct {
	Question string
	Answer   string
}

// HistoryItem 面试历史上下文中的问答对。
type HistoryItem struct {
	Question string
	Answer   string
}

// InterviewEngine 面试引擎 - 处理核心面试逻辑
type InterviewEngine struct {
	sessionManager *SessionManager
	interviewSvc   interviewservice.InterviewManager
	writer         io.Writer
}

// NewInterviewEngine 创建面试引擎
func NewInterviewEngine(sessionManager *SessionManager, interviewSvc interviewservice.InterviewManager, writer io.Writer) *InterviewEngine {
	return &InterviewEngine{
		sessionManager: sessionManager,
		interviewSvc:   interviewSvc,
		writer:         writer,
	}
}

// RunInterviewLoop 运行面试循环
// 新逻辑：逐个生成问题，每次生成一道，用户回答后再生成下一道
// 保留前5道题的历史作为上下文
func (e *InterviewEngine) RunInterviewLoop(ctx context.Context, session *InterviewSession) {
	const answerTimeout = 30 * time.Minute
	const heartbeatInterval = 15 * time.Second
	const maxQuestions = 3       // 最多生成3道问题
	const historyContextSize = 5 // 保留前5道题作为历史上下文

	// 创建智能体服务
	agentSvc := interview.NewInterviewAgentService(session.UserID)

	// 确定智能体类型
	agentType := e.selectAgentType(session)

	// 用于存储所有问题和回答
	var allDialogues []*InterviewDialogueData

	var recentHistory []HistoryItem

	// 循环生成面试问题
	for questionIndex := 1; questionIndex <= maxQuestions; questionIndex++ {
		if e.isInterviewCancelled(ctx, session, questionIndex) {
			return
		}

		prompt := buildQuestionPrompt(questionIndex, session, recentHistory)
		questionText, ok := e.generateQuestion(ctx, agentSvc, agentType, session, questionIndex, prompt)
		if !ok {
			break
		}

		if err := e.sendQuestion(questionIndex, maxQuestions, session.SessionID, questionText); err != nil {
			log.Printf("[Interview Engine] Failed to send question event: %v", err)
			return
		}

		answer, received := e.waitForAnswer(ctx, session, questionIndex, maxQuestions, answerTimeout, heartbeatInterval)
		if !received {
			break
		}

		allDialogues = append(allDialogues, &InterviewDialogueData{
			Question: questionText,
			Answer:   answer,
		})
		session.QuestionCount = int32(questionIndex)
		recentHistory = appendHistory(recentHistory, questionText, answer, historyContextSize)
		e.sendAnswerProgress(questionIndex, maxQuestions)

		log.Printf("[Interview Engine] Question %d answered, sessionID: %s", questionIndex, session.SessionID)
	}

	// 所有问题都已回答，保存到数据库
	log.Printf("[Interview Engine] All questions answered, saving %d questions to database, sessionID: %s", len(allDialogues), session.SessionID)
	err := e.saveAllDialogues(ctx, session, allDialogues)
	if err != nil {
		log.Printf("[Interview Engine] Failed to save dialogues: %v, sessionID: %s", err, session.SessionID)
		SendErrorEvent(e.writer, "Failed to save interview data: "+err.Error())
		SendCompleteEvent(e.writer)
		return
	}

	// 发送完成事件
	SendCompleteEvent(e.writer)

	// 发布评估报告生成消息
	if err := mq.PublishEvaluationReport(ctx, session.UserID, session.RecordID); err != nil {
		log.Printf("[Interview Loop] Failed to publish evaluation report message: %v, sessionID: %s", err, session.SessionID)
	}

	// 发布主题评估消息
	if err := mq.PublishTopicEvaluation(ctx, session.UserID, session.RecordID); err != nil {
		log.Printf("[Interview Loop] Failed to publish topic evaluation message: %v, sessionID: %s", err, session.SessionID)
	}
}

// saveAllDialogues 保存所有问题到数据库
// 新逻辑：直接保存所有问题，不再区分主问题和追问
func (e *InterviewEngine) saveAllDialogues(ctx context.Context, session *InterviewSession, questions []*InterviewDialogueData) error {
	log.Printf("[Interview Engine] Saving %d questions to database, sessionID: %s", len(questions), session.SessionID)

	// 逐个保存每道问题
	for i, q := range questions {
		dialogue := &model.InterviewDialogue{
			UserID:    session.UserID,
			ReportID:  session.RecordID,
			Question:  q.Question,
			Answer:    q.Answer,
			CreatedAt: time.Now(),
		}

		if err := model.InterviewDialogueDao.Create(dialogue); err != nil {
			return fmt.Errorf("failed to save question %d: %w", i+1, err)
		}

		if (i+1)%10 == 0 {
			log.Printf("[Interview Engine] Saved %d/%d questions, sessionID: %s", i+1, len(questions), session.SessionID)
		}
	}

	log.Printf("[Interview Engine] Successfully saved all %d questions to database, sessionID: %s", len(questions), session.SessionID)
	return nil
}

// isInterviewCancelled 检查外层面试循环是否应提前结束。
func (e *InterviewEngine) isInterviewCancelled(ctx context.Context, session *InterviewSession, questionIndex int) bool {
	select {
	case <-ctx.Done():
		log.Printf("[Interview Engine] Context cancelled, sessionID: %s, questions generated: %d", session.SessionID, questionIndex-1)
		return true
	default:
		return false
	}
}

// buildQuestionPrompt 根据当前会话状态和最近问答历史构造下一题的提示词。
func buildQuestionPrompt(questionIndex int, session *InterviewSession, recentHistory []HistoryItem) string {
	if questionIndex == 1 {
		return fmt.Sprintf(`请根据简历ID和难度等级生成一道面试问题。

简历ID: %d
难度等级: %s

要求：
1. 生成一道技术面试问题
2. 返回JSON格式

返回格式：
{
  "question_text": "问题内容"
}`, session.ResumeId, session.Difficulty)
	}

	historyText := ""
	for i, h := range recentHistory {
		historyText += fmt.Sprintf("问题%d：%s\n回答%d：%s\n\n", i+1, h.Question, i+1, h.Answer)
	}

	return fmt.Sprintf(`根据简历ID、难度等级和最近的问答历史，生成下一道面试问题。

简历ID: %d
难度等级: %s

最近的问答历史（前%d道题）：
%s

要求：
1. 根据用户的回答情况，生成更有针对性的下一道问题
2. 避免重复之前问过的问题
3. 逐步深化问题难度
4. 返回JSON格式

返回格式：
{
  "question_text": "问题内容"
}`, session.ResumeId, session.Difficulty, len(recentHistory), historyText)
}

// generateQuestion 执行一次面试智能体调用，并将最终 JSON 结果解析为问题文本。
func (e *InterviewEngine) generateQuestion(
	ctx context.Context,
	agentSvc *interview.InterviewAgentService,
	agentType interview.InterviewAgentType,
	session *InterviewSession,
	questionIndex int,
	prompt string,
) (string, bool) {
	finalMessage, err := agentSvc.RunInterview(ctx, agentType, session.HasResume, prompt)
	if err != nil {
		e.handleQuestionError(session, questionIndex, "Failed to generate question %d", err, true)
		return "", false
	}

	var questionResult map[string]interface{}
	if err := json.Unmarshal([]byte(finalMessage), &questionResult); err != nil {
		e.handleQuestionError(session, questionIndex, "Failed to parse question %d", err, false)
		return "", false
	}

	if len(questionResult) == 0 {
		e.handleQuestionError(session, questionIndex, "Agent returned empty result for question %d", nil, false)
		return "", false
	}

	questionText, ok := questionResult["question_text"].(string)
	if !ok || questionText == "" {
		e.handleQuestionError(session, questionIndex, "Failed to extract question %d", nil, false)
		return "", false
	}

	return questionText, true
}

// handleQuestionError 统一处理出题阶段的日志记录和 SSE 错误反馈。
func (e *InterviewEngine) handleQuestionError(session *InterviewSession, questionIndex int, userMessage string, err error, includeErrorDetail bool) {
	formattedMessage := fmt.Sprintf(userMessage, questionIndex)
	if err != nil {
		log.Printf("[Interview Engine] %s: %v, sessionID: %s", formattedMessage, err, session.SessionID)
		if includeErrorDetail {
			SendErrorEvent(e.writer, formattedMessage+": "+err.Error())
			return
		}
	} else {
		log.Printf("[Interview Engine] %s, sessionID: %s", formattedMessage, session.SessionID)
	}

	SendErrorEvent(e.writer, formattedMessage)
}

// sendQuestion 下发当前问题，并将会话重置为等待回答的状态。
func (e *InterviewEngine) sendQuestion(questionIndex, maxQuestions int, sessionID, questionText string) error {
	if err := SendSSEEvent(e.writer, map[string]interface{}{
		"type":  "question",
		"index": questionIndex,
		"total": maxQuestions,
		"data": map[string]interface{}{
			"question_text": questionText,
		},
	}); err != nil {
		return err
	}

	SendReadyEventWithSession(e.writer, questionIndex, sessionID)
	e.sessionManager.ClearAnswer(sessionID)
	return nil
}

// waitForAnswer 阻塞等待用户回答，直到收到答案或当前问题超时。
func (e *InterviewEngine) waitForAnswer(
	ctx context.Context,
	session *InterviewSession,
	questionIndex, maxQuestions int,
	answerTimeout, heartbeatInterval time.Duration,
) (string, bool) {
	log.Printf("[Interview Engine] Waiting for answer, sessionID: %s, question: %d/%d", session.SessionID, questionIndex, maxQuestions)
	answer, received := WaitForAnswerWithHeartbeat(ctx, e.sessionManager, session.SessionID, answerTimeout, heartbeatInterval, e.writer)
	if !received {
		log.Printf("[Interview Engine] Answer timeout, sessionID: %s, question: %d", session.SessionID, questionIndex)
		SendErrorEvent(e.writer, fmt.Sprintf("Question %d timeout", questionIndex))
		return "", false
	}

	return answer, true
}

// appendHistory 维护用于下一轮提示词的最近问答历史窗口。
func appendHistory(recentHistory []HistoryItem, questionText, answer string, historyContextSize int) []HistoryItem {
	recentHistory = append(recentHistory, HistoryItem{
		Question: questionText,
		Answer:   answer,
	})
	if len(recentHistory) > historyContextSize {
		recentHistory = recentHistory[len(recentHistory)-historyContextSize:]
	}
	return recentHistory
}

// sendAnswerProgress 通知前端当前轮次已完成，用于更新面试进度。
func (e *InterviewEngine) sendAnswerProgress(questionIndex, maxQuestions int) {
	if err := SendSSEEvent(e.writer, map[string]interface{}{
		"type":     "answer_received",
		"index":    questionIndex,
		"total":    maxQuestions,
		"progress": float64(questionIndex) / float64(maxQuestions) * 100,
	}); err != nil {
		log.Printf("[Interview Engine] Failed to send answer_received event: %v", err)
	}
}

// selectAgentType 根据面试类型和领域选择智能体类型
func (e *InterviewEngine) selectAgentType(session *InterviewSession) interview.InterviewAgentType {
	// 综合面试
	if session.Type == "综合面试" {
		switch session.Domain {
		case "校招简历面试":
			return interview.ComprehensiveSchool
		case "社招简历面试":
			return interview.ComprehensiveSocial
		default:
			// 社招简历面试为默认选项
			return interview.ComprehensiveSocial
		}
	}

	// 专项面试
	switch session.Domain {
	case "Java":
		return interview.SpecializedJava
	case "MQ":
		return interview.SpecializedMQ
	case "MySQL":
		return interview.SpecializedMySQL
	case "Redis":
		return interview.SpecializedRedis
	case "Go":
		fallthrough
	default:
		return interview.SpecializedGo
	}
}
