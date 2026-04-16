package interview

import (
	"ai-eino-interview-agent/chatApp/agent/interview/comprehensive"
	"ai-eino-interview-agent/chatApp/agent/interview/specialized"
	"context"
	"fmt"
	"log"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
)

// InterviewAgentType 面试智能体类型
type InterviewAgentType string

const (
	// Comprehensive 综合面试类型
	ComprehensiveSchool InterviewAgentType = "comprehensive_school" // 综合校招
	ComprehensiveSocial InterviewAgentType = "comprehensive_social" // 综合社招

	// Specialized 专项面试类型
	SpecializedGo    InterviewAgentType = "specialized_go"    // Go 专项
	SpecializedJava  InterviewAgentType = "specialized_java"  // Java 专项
	SpecializedMQ    InterviewAgentType = "specialized_mq"    // MQ 专项
	SpecializedMySQL InterviewAgentType = "specialized_mysql" // MySQL 专项
	SpecializedRedis InterviewAgentType = "specialized_redis" // Redis 专项
)

// InterviewAgentService 面试智能体服务
type InterviewAgentService struct {
	userId uint
}

// NewInterviewAgentService 创建面试智能体服务
func NewInterviewAgentService(userId uint) *InterviewAgentService {
	return &InterviewAgentService{
		userId: userId,
	}
}

// GetInterviewAgent 根据类型获取对应的面试智能体
// 参数:
//   - agentType: 智能体类型
//   - needResumeTool: 是否需要简历工具
//
// 返回:
//   - adk.Agent: 面试智能体
//   - error: 错误信息
func (s *InterviewAgentService) GetInterviewAgent(agentType InterviewAgentType, needResumeTool bool) (adk.Agent, error) {
	switch agentType {
	// Comprehensive 综合面试智能体
	case ComprehensiveSchool:
		return comprehensive.NewSchoolComprehensiveAgent(s.userId, needResumeTool)
	case ComprehensiveSocial:
		return comprehensive.NewSocialComprehensiveAgent(s.userId, needResumeTool)

	// Specialized 专项面试智能体
	case SpecializedGo:
		return specialized.NewGoSpecializedAgent(s.userId, needResumeTool)
	case SpecializedJava:
		return specialized.NewJavaSpecializedAgent(s.userId, needResumeTool)
	case SpecializedMQ:
		return specialized.NewMQSpecializedAgent(s.userId, needResumeTool)
	case SpecializedMySQL:
		return specialized.NewMySQLSpecializedAgent(s.userId, needResumeTool)
	case SpecializedRedis:
		return specialized.NewRedisSpecializedAgent(s.userId, needResumeTool)

	default:
		return nil, fmt.Errorf("unknown interview agent type: %s", agentType)
	}
}

// RunInterviewWithCallback 运行面试并返回最终结果。
// callback 仅用于消费过程消息，最终消息通过返回值返回。
// 参数:
//   - ctx: 上下文
//   - agentType: 智能体类型
//   - needResumeTool: 是否需要简历工具
//   - prompt: 提示词/问题
//   - callback: 回调函数，每次接收到“过程消息”时调用，不会收到最终消息
//
// 返回:
//   - string: 最终消息内容
//   - error: 错误信息
func (s *InterviewAgentService) RunInterviewWithCallback(ctx context.Context, agentType InterviewAgentType, needResumeTool bool, prompt string, callback func(message string) error) (string, error) {
	// 获取对应的智能体
	agent, err := s.GetInterviewAgent(agentType, needResumeTool)
	if err != nil {
		log.Printf("[RunInterviewWithCallback] 获取智能体失败: %v", err)
		return "", err
	}

	// 运行智能体
	finalMessage, err := runAgentWithIterator(ctx, agent, prompt, callback)
	if err != nil {
		log.Printf("[RunInterviewWithCallback] 智能体执行出错: %v", err)
		return "", err
	}

	return finalMessage, nil
}

// runAgentWithIterator 运行智能体的通用方法
// 参数:
//   - ctx: 上下文
//   - agent: 智能体
//   - prompt: 提示词/问题
//   - callback: 可选的回调函数，为 nil 时只收集最后一条消息；非 nil 时仅消费过程消息
//
// 返回:
//   - string: 最后一条非空消息
//   - error: 错误信息
func runAgentWithIterator(ctx context.Context, agent adk.Agent, prompt string, callback func(string) error) (string, error) {
	// 创建 Runner
	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent: agent,
	})

	// 构建消息
	messages := []adk.Message{
		schema.UserMessage(prompt),
	}

	// 运行智能体
	iter := runner.Run(ctx, messages)

	var lastMessage string
	var hasLastMessage bool
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}

		if event.Err != nil {
			return "", event.Err
		}

		// 处理消息事件
		if event.Output != nil && event.Output.MessageOutput != nil {
			message := event.Output.MessageOutput.Message.Content
			if message != "" {
				// 只有在拿到下一条消息时，上一条消息才可以被确认是“过程消息”。
				if hasLastMessage && callback != nil {
					if err := callback(lastMessage); err != nil {
						return "", err
					}
				}
				lastMessage = message
				hasLastMessage = true
			}
		}
	}

	return lastMessage, nil
}
