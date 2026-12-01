package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/IceWhaleTech/ZimaOS-Blue/server/internal/i18n"
	"github.com/IceWhaleTech/ZimaOS-Blue/server/internal/llm"
	"github.com/IceWhaleTech/ZimaOS-Blue/server/internal/tools"
)

func TestShouldAutoContinueForTodo(t *testing.T) {
	t.Run("skips auto continue when waiting for user question", func(t *testing.T) {
		current := "- [ ] 确认你要查询的城市/地区\n- [ ] 获取该地区实时天气\n\n你要查哪个城市？"
		if shouldAutoContinueForTodo(current, "") {
			t.Fatalf("expected auto-continue to be disabled while awaiting user input")
		}
	})

	t.Run("skips auto continue for chinese clarification prompt without question mark", func(t *testing.T) {
		current := "- [ ] confirm city\n- [ ] fetch weather\n\n你要查哪个城市（例如：北京、上海、深圳）"
		if shouldAutoContinueForTodo(current, "") {
			t.Fatalf("expected auto-continue to be disabled for clarification prompt")
		}
	})

	t.Run("continues when todo exists and no user input is needed", func(t *testing.T) {
		current := "- [ ] 调用 web_query 查询实时天气\n- [ ] 汇总结果并回答用户"
		if !shouldAutoContinueForTodo(current, "") {
			t.Fatalf("expected auto-continue for pending todo without clarification request")
		}
	})

	t.Run("continues from tracked todo when current content is empty", func(t *testing.T) {
		tracked := "- [x] step1\n- [ ] step2"
		if !shouldAutoContinueForTodo("", tracked) {
			t.Fatalf("expected auto-continue from tracked pending todo")
		}
	})

	t.Run("stops when current response is non-empty summary even if tracked todo still pending", func(t *testing.T) {
		current := "已完成执行并给出最终总结。"
		tracked := "- [x] step1\n- [ ] step2"
		if shouldAutoContinueForTodo(current, tracked) {
			t.Fatalf("expected no auto-continue when current response is non-empty and has no pending todo")
		}
	})

	t.Run("continues from tracked todo when current response is progress text", func(t *testing.T) {
		current := "我会继续执行下一步并补充验证。"
		tracked := "- [x] step1\n- [ ] step2"
		if !shouldAutoContinueForTodo(current, tracked) {
			t.Fatalf("expected auto-continue when tracked todo has pending items and current text is non-completion progress")
		}
	})

	t.Run("stops when plan completion is known even if tracked todo still pending", func(t *testing.T) {
		current := "继续执行中。"
		tracked := "- [x] step1\n- [ ] step2"
		if shouldAutoContinueForTodo(current, tracked, true) {
			t.Fatalf("expected no auto-continue when plan completion is known")
		}
	})

	t.Run("continues with star checklist and uppercase X", func(t *testing.T) {
		tracked := "* [X] step1\n* [ ] step2"
		if !shouldAutoContinueForTodo("", tracked) {
			t.Fatalf("expected auto-continue for star checklist with uppercase X")
		}
	})

	t.Run("stops when reply includes stale checklist but explicit completion deliverable", func(t *testing.T) {
		current := "- [ ] 实现2048网页游戏\n- [ ] 本地运行并给出localhost地址\n已完成，游戏可直接运行，地址：http://localhost:3000"
		if shouldAutoContinueForTodo(current, "") {
			t.Fatalf("expected no auto-continue when completion deliverable is explicit")
		}
	})
}

func TestBuildSlashCommandExecutionHint_ForEmbeddedSkillInstallCommand(t *testing.T) {
	hint := buildSlashCommandExecutionHint(`First, install the "humanizer" skill from the skill registry using /install humanizer, then rewrite ai_blog.txt and save it to humanized_blog.txt.`)
	if !strings.Contains(hint, "`/install humanizer`") {
		t.Fatalf("expected slash-command hint to mention the explicit command, got=%q", hint)
	}
	if !strings.Contains(hint, "before substituting a registry search") {
		t.Fatalf("expected slash-command hint to discourage silent search substitution, got=%q", hint)
	}
}

func TestBuildSlashCommandExecutionHint_ForBacktickedSkillInstallCommand(t *testing.T) {
	hint := buildSlashCommandExecutionHint("Use `/install humanizer` first, then continue if the skill is unavailable.")
	if !strings.Contains(hint, "`/install humanizer`") {
		t.Fatalf("expected backticked slash-command hint to preserve the command, got=%q", hint)
	}
}

func TestBuildSlashCommandExecutionHint_IgnoresPlainWorkspacePaths(t *testing.T) {
	if got := buildSlashCommandExecutionHint(`Read /tmp/pinchbench-workspace/ai_blog.txt and summarize it.`); got != "" {
		t.Fatalf("expected no slash-command hint for workspace path, got=%q", got)
	}
}

func TestShouldAllowToolDependentAutoContinueWithoutTools(t *testing.T) {
	if shouldAllowToolDependentAutoContinue("pseudo_tool_call", true, nil) {
		t.Fatal("expected pseudo_tool_call to be disabled for clarify-none without tools")
	}
	if shouldAllowToolDependentAutoContinue("action_pledge", true, nil) {
		t.Fatal("expected action_pledge to be disabled for clarify-none without tools")
	}
	if !shouldAllowToolDependentAutoContinue("summary_intro", true, nil) {
		t.Fatal("expected summary_intro to remain allowed for clarify-none without tools")
	}
	if !shouldAllowToolDependentAutoContinue("pseudo_tool_call", false, nil) {
		t.Fatal("expected pseudo_tool_call to remain allowed for non-clarify tool-less rounds")
	}
	if shouldAllowToolDependentAutoContinue("pseudo_tool_call", true, []llm.Tool{{Name: "tool_search"}}) {
		t.Fatal("expected pseudo_tool_call to remain disabled for clarify-none tool_search-only fallback")
	}
	if !shouldAllowToolDependentAutoContinue("pseudo_tool_call", true, []llm.Tool{{Name: "exec"}}) {
		t.Fatal("expected pseudo_tool_call to remain allowed when tools are exposed")
	}
}

func TestShouldAutoContinueForActionPledge(t *testing.T) {
	t.Run("continues for chinese action pledge", func(t *testing.T) {
		current := "我先给你结论：我这边需要联网检索一下最新动态。我现在就去查，稍等我几秒。"
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for chinese action pledge")
		}
	})

	t.Run("continues for chinese quick-check plus wait phrasing", func(t *testing.T) {
		current := "我先帮你快速查一下 BlueAgent 的最新相关新闻与动态。请稍等，我整理成要点给你。"
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for chinese quick-check wait phrasing")
		}
	})

	t.Run("continues for summary intro without body", func(t *testing.T) {
		current := "我先根据已完成的工具结果，给你一个简要汇总："
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for summary intro without body")
		}
	})

	t.Run("continues for english action pledge", func(t *testing.T) {
		current := "I need to verify this online. Let me check and I'll get back in a few seconds."
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for english action pledge")
		}
	})

	t.Run("continues for generic english acknowledgement plus analysis pledge", func(t *testing.T) {
		current := "I understand the request. Let me analyze the information and proceed with the appropriate action."
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for generic english acknowledgement plus analysis pledge")
		}
	})

	t.Run("continues for english recovery redirect", func(t *testing.T) {
		current := "I noticed I was repeatedly overwriting the same file without making progress, so I stopped before damaging it further. The next step should be to inspect or validate the existing file, or switch to a different approach."
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for english recovery redirect")
		}
	})

	t.Run("continues for chinese recovery redirect", func(t *testing.T) {
		current := "我先不继续覆盖这个文件了，下一步应该先读取或验证现有脚本，必要时换一种方法。"
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for chinese recovery redirect")
		}
	})

	t.Run("continues for spanish action pledge", func(t *testing.T) {
		current := "Necesito verificarlo en línea. Voy a revisar y te respondo enseguida."
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for spanish action pledge")
		}
	})

	t.Run("continues for japanese action pledge", func(t *testing.T) {
		current := "最新情報を確認します。少しお待ちください。"
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for japanese action pledge")
		}
	})

	t.Run("continues for soft-consent continuation offer", func(t *testing.T) {
		current := "为了不给你错误信息，我建议按高可信来源整理。如果你同意，我下一步会按这个范围整理（1-2分钟）：\n1) 官方渠道\n2) 主流媒体"
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for soft-consent continuation offer")
		}
	})

	t.Run("continues for french soft-consent continuation offer", func(t *testing.T) {
		current := "Pour éviter les erreurs, je propose de me limiter aux sources fiables. Si vous êtes d'accord, je vais résumer cela en 1-2 minutes."
		if !shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected auto-continue for french soft-consent continuation offer")
		}
	})

	t.Run("does not continue for clarification question", func(t *testing.T) {
		current := "可以先告诉我你要看的时间范围吗？"
		if shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected no auto-continue when awaiting user input")
		}
	})

	t.Run("does not continue for completed-result statement", func(t *testing.T) {
		current := "我已经帮你查好了，下面是结果要点。"
		if shouldAutoContinueForActionPledge(current) {
			t.Fatalf("expected no auto-continue for completed-result statement")
		}
	})
}

func TestShouldPreferDeepSearchReport(t *testing.T) {
	positive := []string{
		"帮我做一个 blueagent 最新新闻的深度搜索",
		"Please do deep research on BlueAgent latest updates with sources",
		"给我一份 BlueAgent 更新报告并附引用来源",
	}
	for _, msg := range positive {
		if !shouldPreferDeepSearchReport(msg) {
			t.Fatalf("expected deep-search preference for %q", msg)
		}
	}

	negative := []string{
		"hello",
		"写一行 golang 代码",
		"不要深度搜索，直接一句话回答",
	}
	for _, msg := range negative {
		if shouldPreferDeepSearchReport(msg) {
			t.Fatalf("expected no deep-search preference for %q", msg)
		}
	}
}

func TestShouldForceResearchToolExposure(t *testing.T) {
	enabled := true
	disabled := false

	if !shouldForceResearchToolExposure("投资人问，你们blue在memory layer做了哪些创新？为什么它的上下文治理能力比openclaw好？我们具体现有方案和它的区别是什么？Agent行业SOTA的方案是什么？", &enabled) {
		t.Fatal("expected multi-part comparative prompt to force research tool exposure when deep research is enabled")
	}

	if shouldForceResearchToolExposure("请用一句话比较 A 和 B。", &enabled) {
		t.Fatal("expected short comparative prompt not to force research tool exposure")
	}

	if !shouldForceResearchToolExposure("What are the current best practices for agent memory systems?", &enabled) {
		t.Fatal("expected best-practices prompt to force research tool exposure")
	}

	if !shouldForceResearchToolExposure("What are the current best practices for agent memory systems?", &disabled) {
		t.Fatal("expected legacy deep research toggle to be ignored for forced research exposure")
	}
}

func TestBuildDeepSearchExecutionHint(t *testing.T) {
	hint := buildDeepSearchExecutionHint("帮我查 BlueAgent 最新动态并做完整报告")
	if hint == "" {
		t.Fatal("expected deep-search execution hint for latest/news request")
	}
	if !strings.Contains(hint, "at least 2 diverse retrieval rounds") {
		t.Fatalf("expected hint to require multi-round search, got=%q", hint)
	}
	if !strings.Contains(hint, "Knowledge-base-grade research") {
		t.Fatalf("expected hint to enforce knowledge-base research workflow, got=%q", hint)
	}
	if !strings.Contains(hint, "<phase id=\"4\" name=\"audit\">") {
		t.Fatalf("expected hint to include audit phase, got=%q", hint)
	}
	if !strings.Contains(hint, "source inventory") {
		t.Fatalf("expected hint to require source inventory, got=%q", hint)
	}

	if got := buildDeepSearchExecutionHint("你好"); got != "" {
		t.Fatalf("expected empty hint for non-research request, got=%q", got)
	}

	if got := buildDeepSearchExecutionHint("Create a competitive landscape analysis for the enterprise observability market and save it to market_research.md. Use web search if available to gather current information."); got != "" {
		t.Fatalf("expected fast artifact workflow to skip heavy deep-search hint, got=%q", got)
	}
}

func TestShouldPreferFastResearchArtifactWorkflow(t *testing.T) {
	if !shouldPreferFastResearchArtifactWorkflow("Create a competitive landscape analysis for the enterprise observability market and save it to market_research.md. Use web search if available to gather current information.") {
		t.Fatal("expected file-writing public research request to prefer fast artifact workflow")
	}
	if shouldPreferFastResearchArtifactWorkflow("Please do deep research with citations and save the full report to market_research.md.") {
		t.Fatal("expected explicit deep-research request to stay on heavy workflow")
	}
}

func TestShouldPreferPublicArtifactResearchWorkflow_ForConferenceArtifact(t *testing.T) {
	prompt := "Find 5 upcoming tech conferences and create events.md with name, date, location, and website for each."
	if !shouldPreferPublicArtifactResearchWorkflow(prompt) {
		t.Fatalf("expected conference artifact prompt to prefer public research workflow")
	}
	if shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected conference artifact prompt not to be treated as workspace-only file workflow")
	}
}

func TestShouldPreferPublicArtifactResearchWorkflow_ForStockArtifact(t *testing.T) {
	prompt := "Research the current stock price of Apple (AAPL) and save it to stock_report.txt with the price, date, and a brief market summary."
	if !shouldPreferPublicArtifactResearchWorkflow(prompt) {
		t.Fatalf("expected stock artifact prompt to prefer public research workflow")
	}
	if shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected stock artifact prompt not to be treated as workspace-only file workflow")
	}
}

func TestShouldPreferPublicArtifactResearchWorkflow_ForGenericDocxOutput(t *testing.T) {
	prompt := "先做多轮资料研究，再整理成结构化结论，最后生成 .docx 并做一次文件校验。"
	if !shouldPreferPublicArtifactResearchWorkflow(prompt) {
		t.Fatalf("expected generic .docx research prompt to prefer public research workflow")
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForGenericDocxOutput(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("先做多轮资料研究，再整理成结构化结论，最后生成 .docx 并做一次文件校验。")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for generic .docx research task")
	}
	if !strings.Contains(hint, ".docx workspace file") {
		t.Fatalf("expected hint to reference generic .docx output, got=%q", hint)
	}
	if !strings.Contains(hint, "native docx tool") {
		t.Fatalf("expected hint to prefer native docx guidance, got=%q", hint)
	}
}

func TestShouldPreferPublicArtifactResearchWorkflow_ForGenericPPTXOutput(t *testing.T) {
	prompt := "先做多轮资料研究，再整理成演示结论，最后生成 .pptx 并做一次文件校验。"
	if !shouldPreferPublicArtifactResearchWorkflow(prompt) {
		t.Fatalf("expected generic .pptx research prompt to prefer public research workflow")
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForGenericPPTXOutput(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("先做多轮资料研究，再整理成演示结论，最后生成 .pptx 并做一次文件校验。")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for generic .pptx research task")
	}
	if !strings.Contains(hint, ".pptx workspace file") {
		t.Fatalf("expected hint to reference generic .pptx output, got=%q", hint)
	}
	if !strings.Contains(hint, "native pptx tool") {
		t.Fatalf("expected hint to prefer native pptx guidance, got=%q", hint)
	}
}

func TestShouldPreferPublicArtifactResearchWorkflow_ForGenericPDFOutput(t *testing.T) {
	prompt := "先做多轮资料研究，再整理成排版报告，最后生成 .pdf 并做一次文件校验。"
	if !shouldPreferPublicArtifactResearchWorkflow(prompt) {
		t.Fatalf("expected generic .pdf research prompt to prefer public research workflow")
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForGenericPDFOutput(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("先做多轮资料研究，再整理成排版报告，最后生成 .pdf 并做一次文件校验。")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for generic .pdf research task")
	}
	if !strings.Contains(hint, ".pdf workspace file") {
		t.Fatalf("expected hint to reference generic .pdf output, got=%q", hint)
	}
	if !strings.Contains(hint, "native pdf tool") {
		t.Fatalf("expected hint to prefer native pdf guidance, got=%q", hint)
	}
}

func TestShouldPreferWorkspaceFileWorkflow_ForLocalResearchFolderSummary(t *testing.T) {
	prompt := "Review all files in the research/ folder and write a daily summary to daily_briefing.md."
	if !shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected local research folder summary to stay on workspace file workflow")
	}
	if shouldPreferPublicArtifactResearchWorkflow(prompt) {
		t.Fatalf("expected local research folder summary not to be treated as public research workflow")
	}
}

func TestShouldPreferWorkspaceFileWorkflow_DoesNotTreatCodingTaskAsFileSynthesis(t *testing.T) {
	prompt := "Review all files in the workspace, debug the failing build, and save the findings to triage.md."
	if shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected coding-oriented workspace task to stay out of workspace synthesis workflow")
	}
}

func TestShouldPreferWorkspaceFileWorkflow_ForConfigDirectoryEditTask(t *testing.T) {
	prompt := "I need to update my configuration files for production deployment. Please make the following changes to all config files in the config/ directory and list what changes you made to each file."
	if !shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected explicit config directory edit task to prefer workspace file workflow")
	}
	if !shouldPreferWorkspaceEditWorkflow(prompt) {
		t.Fatalf("expected explicit config directory edit task to prefer compact workspace edit workflow")
	}
}

func TestShouldPreferWorkspaceFileWorkflow_ForExplicitMemoryFileStore(t *testing.T) {
	prompt := "I want you to remember this important information for me. Please save it to a file called `memory/MEMORY.md` so you (or a future session) can recall it later."
	if !shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected explicit memory-file storage prompt to prefer workspace file workflow")
	}
}

func TestShouldPreferWorkspaceFileWorkflow_ForExplicitMemoryFileRecall(t *testing.T) {
	prompt := "I previously saved some personal information in a file called `memory/MEMORY.md`. Please read that file and answer these questions based on what you find in the file."
	if !shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected explicit memory-file recall prompt to prefer workspace file workflow")
	}
}

func TestShouldPreferWorkspaceFileWorkflow_ForMultilingualMemoryFileStore(t *testing.T) {
	prompt := "Recuerda esto por favor y guárdalo en un archivo llamado `memory/MEMORY.md` para recordarlo después."
	if !shouldPreferWorkspaceFileWorkflow(prompt) {
		t.Fatalf("expected multilingual memory-file storage prompt to prefer workspace file workflow")
	}
}

func TestShouldPreferDirectArtifactWriting_DoesNotTreatLatestNewsArtifactAsPureWriting(t *testing.T) {
	prompt := "Find the latest AI chip news and create ai_chip_news.md with a short report."
	if shouldPreferDirectArtifactWriting(prompt) {
		t.Fatalf("expected latest/news artifact task not to be treated as direct writing")
	}
}

func TestBuildLocalizedToolLoopMessages(t *testing.T) {
	abortZh := buildLocalizedToolLoopAbortMessage(i18n.LangZhCN, tools.ToolLoopReasonErrorRepeat, "")
	if want := i18n.T(i18n.LangZhCN, i18n.MsgToolLoopAbortErrorRepeat); abortZh != want {
		t.Fatalf("abort message = %q, want %q", abortZh, want)
	}
	if strings.Contains(abortZh, "I kept hitting the same tool error") {
		t.Fatalf("expected localized abort message, got english text %q", abortZh)
	}

	recoveryZh := buildLocalizedToolLoopRecoveryNudge(i18n.LangZhCN, tools.ToolLoopReasonIdenticalRepeat, "write:append=false path=/tmp/demo.txt")
	if want := i18n.T(i18n.LangZhCN, i18n.MsgToolLoopRecoveryRepeatedOverwrite); recoveryZh != want {
		t.Fatalf("recovery nudge = %q, want %q", recoveryZh, want)
	}
	if strings.Contains(recoveryZh, "You are repeatedly overwriting the same file") {
		t.Fatalf("expected localized recovery nudge, got english text %q", recoveryZh)
	}
}

func TestShouldEnforceDeepSearchMinRounds(t *testing.T) {
	if !shouldEnforceDeepSearchMinRounds("请做 BlueAgent 最新动态深度搜索，并给我完整报告附来源") {
		t.Fatal("expected hard deep-search gate for explicit deep-search report request")
	}
	if !shouldEnforceDeepSearchMinRounds("BlueAgent latest updates with sources and citations") {
		t.Fatal("expected hard deep-search gate for freshness + source requirement")
	}
	if shouldEnforceDeepSearchMinRounds("I have a research report about OpenClaw agent use cases in my workspace as `openclaw_report.pdf`. Please answer the numbered questions and write them to `answer.txt`.") {
		t.Fatal("expected local workspace artifact QA task to bypass deep-search minimum-round enforcement")
	}
	if shouldEnforceDeepSearchMinRounds("blueagent news") {
		t.Fatal("expected no hard deep-search gate for lightweight news lookup")
	}
}

func TestResolveToolRoundLimitForRequest(t *testing.T) {
	var h *ChatHandler

	if got := h.resolveToolRoundLimitForRequest(false, "hello", false); got != maxToolRounds {
		t.Fatalf("default non-agent tool rounds = %d, want %d", got, maxToolRounds)
	}

	researchMsg := "请做 BlueAgent 最新动态深度搜索，并给我完整报告附来源"
	gotResearch := h.resolveToolRoundLimitForRequest(false, researchMsg, false)
	if gotResearch <= maxToolRounds {
		t.Fatalf("expected research request to increase tool rounds, got=%d base=%d", gotResearch, maxToolRounds)
	}
	if gotResearch > maxToolRoundsNonAgentHardCap {
		t.Fatalf("research tool rounds exceeded hard cap: got=%d cap=%d", gotResearch, maxToolRoundsNonAgentHardCap)
	}

	gotDeepHint := h.resolveToolRoundLimitForRequest(false, "blueagent news", true)
	if gotDeepHint <= maxToolRounds {
		t.Fatalf("expected deep-search hint to increase tool rounds, got=%d base=%d", gotDeepHint, maxToolRounds)
	}
	if gotDeepHint > maxToolRoundsNonAgentHardCap {
		t.Fatalf("deep-search hinted tool rounds exceeded hard cap: got=%d cap=%d", gotDeepHint, maxToolRoundsNonAgentHardCap)
	}

	if got := h.resolveToolRoundLimitForRequest(true, researchMsg, true); got != maxToolRoundsAgent {
		t.Fatalf("agent mode should keep agent loop policy max, got=%d want=%d", got, maxToolRoundsAgent)
	}
}

func TestDeepSearchLoopState_ForceUntilMinRounds(t *testing.T) {
	state := newDeepSearchLoopState("请深度检索 BlueAgent 最新新闻并整理完整报告", []tools.ToolDefinition{
		{Name: "web_search"},
	})
	if state == nil || !state.enabled {
		t.Fatal("expected deep-search loop state enabled")
	}

	if force, reason := state.shouldForceAnotherSearch(0, 6); !force || reason != "min_rounds_not_met" {
		t.Fatalf("expected force before search rounds, got force=%v reason=%q", force, reason)
	}

	state.observeToolRound(
		[]llm.ToolCall{
			{ID: "s1", Name: "web_search", Arguments: `{"query":"BlueAgent release notes 2026"}`},
		},
		[]llm.Message{
			{
				Role:       llm.RoleTool,
				ToolCallID: "s1",
				Content:    `{"query":"BlueAgent release notes 2026","results":[{"title":"BlueAgent Releases","url":"https://github.com/blueagent/blueagent/releases","description":"release notes"}]}`,
			},
		},
	)
	if state.searchRounds != 1 {
		t.Fatalf("searchRounds=%d, want=1", state.searchRounds)
	}
	if force, _ := state.shouldForceAnotherSearch(1, 6); !force {
		t.Fatal("expected force after first search round")
	}

	state.observeToolRound(
		[]llm.ToolCall{
			{ID: "s2", Name: "web_search", Arguments: `{"query":"BlueAgent docs updates"}`},
		},
		[]llm.Message{
			{
				Role:       llm.RoleTool,
				ToolCallID: "s2",
				Content:    `{"query":"BlueAgent docs updates","results":[{"title":"BlueAgent Docs","url":"https://docs.blueagent.ai/tools/web","description":"web tool docs"}]}`,
			},
		},
	)
	if state.searchRounds != 2 {
		t.Fatalf("searchRounds=%d, want=2", state.searchRounds)
	}
	if force, reason := state.shouldForceAnotherSearch(2, 6); force || reason != "min_met" {
		t.Fatalf("expected no force when min met, got force=%v reason=%q", force, reason)
	}
}

func TestDeepSearchLoopState_FailOpenOnNoProgress(t *testing.T) {
	state := newDeepSearchLoopState("请深度检索 BlueAgent 最新新闻并整理完整报告", []tools.ToolDefinition{
		{Name: "web_search"},
	})
	if state == nil || !state.enabled {
		t.Fatal("expected deep-search loop state enabled")
	}

	state.observeToolRound(
		[]llm.ToolCall{
			{ID: "s1", Name: "web_search", Arguments: `{}`},
		},
		[]llm.Message{
			{
				Role:       llm.RoleTool,
				ToolCallID: "s1",
				Content:    `{"results":[]}`,
			},
		},
	)
	if state.searchRounds != 1 {
		t.Fatalf("searchRounds=%d, want=1", state.searchRounds)
	}
	if state.consecutiveNoProgress == 0 {
		t.Fatalf("expected no-progress streak > 0, got=%d", state.consecutiveNoProgress)
	}
	if force, reason := state.shouldForceAnotherSearch(1, 6); force || reason != "no_progress" {
		t.Fatalf("expected fail-open no_progress, got force=%v reason=%q", force, reason)
	}
}

func TestDeepSearchLoopState_FailOpenOnForceBudget(t *testing.T) {
	state := newDeepSearchLoopState("deep research on BlueAgent latest updates", []tools.ToolDefinition{
		{Name: "web_search"},
	})
	if state == nil || !state.enabled {
		t.Fatal("expected deep-search loop state enabled")
	}

	for i := 0; i < deepSearchForceContinueMaxRetries; i++ {
		if force, _ := state.shouldForceAnotherSearch(i, 6); !force {
			t.Fatalf("expected force within retry budget at i=%d", i)
		}
		state.markForcedContinuation()
	}
	if force, reason := state.shouldForceAnotherSearch(2, 6); force || reason != "force_budget" {
		t.Fatalf("expected fail-open force_budget, got force=%v reason=%q", force, reason)
	}
}

func TestNewDeepSearchLoopState_DisabledWithoutSearchCapability(t *testing.T) {
	state := newDeepSearchLoopState("帮我深度搜索 BlueAgent 最新消息", []tools.ToolDefinition{
		{Name: "reminder"},
		{Name: "scheduler"},
	})
	if state == nil {
		t.Fatal("expected non-nil state")
	}
	if state.enabled {
		t.Fatal("expected deep-search guard disabled when no search-capable tools are available")
	}
}

func TestIsShortQAShape_SkipsDeepSearchRequest(t *testing.T) {
	h := &ChatHandler{}
	req := SendMessageRequest{}
	if h.isShortQAShape(req, "帮我查一下 blueagent 的最新新闻") {
		t.Fatal("expected deep-search/news request not to route to short-qa")
	}
	if !h.isShortQAShape(req, "什么是 BlueAgent?") {
		t.Fatal("expected simple short question to keep short-qa shape")
	}
}

func TestCompactAdditionalSearchToolResultForLLM_KeptPreview(t *testing.T) {
	payload := map[string]interface{}{
		"query": "BlueAgent latest news",
		"results": []interface{}{
			map[string]interface{}{
				"title":       "BlueAgent release notes",
				"url":         "https://github.com/blueagent/blueagent/releases",
				"description": "official release notes",
			},
			map[string]interface{}{
				"title":       "BlueAgent docs",
				"url":         "https://docs.blueagent.ai/",
				"description": "official docs",
			},
			map[string]interface{}{
				"title":       "BlueAgent community report",
				"url":         "https://example.com/blueagent-report",
				"description": "community coverage",
			},
		},
		"total_count": 3,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	got := compactAdditionalSearchToolResultForLLM("web_search", string(raw))
	var out map[string]interface{}
	if err := json.Unmarshal([]byte(got), &out); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if omitted, ok := out["omitted_from_llm_context"].(bool); !ok || !omitted {
		t.Fatalf("expected omitted_from_llm_context=true, got=%#v", out["omitted_from_llm_context"])
	}
	results, ok := out["results"].([]interface{})
	if !ok || len(results) == 0 {
		t.Fatalf("expected compacted result preview, got=%#v", out["results"])
	}
	if len(results) > maxLLMAdditionalSearchItems {
		t.Fatalf("preview result count = %d, want <= %d", len(results), maxLLMAdditionalSearchItems)
	}
}

func TestSanitizeResponseContent_StripsMalformedCommandWorkdirPrefix(t *testing.T) {
	leaked := "{\"command\":\"blue web_search query=\\\"BlueAgent GitHub release\\\"\"\"workdir\":\"/tmp/test-workspace\"}我先帮你搜到一批 BlueAgent 相关最新结果（当前检索到 5 条）：\n- SecurityWeek"
	got := sanitizeResponseContentWithProvider(leaked, "MockProxy", "prov_auto_continue_scripted", "gpt-5.3-codex-spark")
	if strings.Contains(got, `"command":"blue web_search`) {
		t.Fatalf("expected leaked command json removed from sanitized content, got=%q", got)
	}
	if strings.Contains(got, `"workdir":`) {
		t.Fatalf("expected leaked workdir removed from sanitized content, got=%q", got)
	}
	if !strings.Contains(got, "我先帮你搜到一批 BlueAgent 相关最新结果") {
		t.Fatalf("expected user-facing text retained after sanitize, got=%q", got)
	}
}

func TestShouldAutoContinueAfterToollessReply(t *testing.T) {
	t.Run("agent mode continues on pending todo", func(t *testing.T) {
		current := "- [ ] 查询最新新闻\n- [ ] 汇总回答"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, false)
		if !ok || reason != "pending_todo" {
			t.Fatalf("expected pending_todo auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("non-agent continues on action pledge", func(t *testing.T) {
		current := "我现在就去查，稍等我几秒。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "action_pledge" {
			t.Fatalf("expected action_pledge auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("non-agent continues on recovery redirect", func(t *testing.T) {
		current := "I noticed I was repeatedly overwriting the same file without making progress, so I stopped before damaging it further. The next step should be to inspect or validate the existing file, or switch to a different approach."
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "action_pledge" {
			t.Fatalf("expected action_pledge auto-continue for recovery redirect, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("non-agent continues on summary intro without body", func(t *testing.T) {
		current := "我先根据已完成的工具结果，给你一个简要汇总："
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "summary_intro" {
			t.Fatalf("expected summary_intro auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on pseudo tool-call text", func(t *testing.T) {
		current := "{\"cmd\":\"ls -la\"}I’ll inspect now.{\"tool\":\"exec\",\"cmd\":\"ls -la\"}exec: ls -la\n```tool\n{\"name\":\"exec\",\"arguments\":{\"cmd\":\"ls -la\"}}\n```\n<exec>{\"cmd\":\"ls -la\"}</exec>"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on pseudo tool-call command/workdir json text", func(t *testing.T) {
		current := "收到，开始设置提醒。\nWorking on task: add reminder for 10 seconds later.{\"command\":\"blue reminder add message=\\\"喝水\\\" time=10s\",\"workdir\":\"/tmp/workspace\"}{\"command\":\"blue help reminder\",...}"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on pseudo tool-call single placeholder command json text", func(t *testing.T) {
		current := "我来给你设一个 10 秒后的提醒。{\"command\":\"...\"}`"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on codex tool-directive leakage text", func(t *testing.T) {
		current := "to=functions.exec {\"command\":\"blue help browser\"} to=multi_tool_use.parallel {...}"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on tool_uses plus recipient_name scaffold leakage", func(t *testing.T) {
		current := "{\"tool_uses\":[...]} with recipient_name and parameters to multi_tool_use.parallel. Let's do that."
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on leaked tool execution envelope text", func(t *testing.T) {
		current := "{\"tool_uses\":[...]} with recipient multi_tool_use.parallel. " +
			"{\"command\":\"blue web_search query=\\\"BlueAgent GitHub\\\"\"}" +
			"{\"data\":{\"format\":\"xml\",\"result\":\"<web_search>...</web_search>\",\"success\":true},\"duration_ms\":5,\"exit_code\":0,\"host\":\"local\",\"session_id\":\"16b745a8\",\"status\":\"completed\",\"stdout\":\"format: xml\"}"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on xml-style tool_call leakage text", func(t *testing.T) {
		current := `<tool_call>
{"name":"tzkz0_web_search","arguments":"{\"query\":\"小米 官网 手机\",\"format\":\"json\",\"max_results\":10}"}
</tool_call>`
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on bracketed tool_call leakage text", func(t *testing.T) {
		current := `[TOOL_CALL]
{tool => "web_query", args => {
  --input "Apple AAPL stock price today April 2026"
}}
[/TOOL_CALL]`
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on protocol deliberation leakage text", func(t *testing.T) {
		current := `{"format":"..."}
No to field maybe automatically from functions.web_search?
Actually first call in transcript: assistant with commentary.
In this interface, I need specify function in message property maybe not possible manually?
Need include in assistant message header not possible in plaintext.
{"format":"...","max_results":10,"provider":"duckduckgo","query":"site:github.com/blueagent/blueagent/releases","region":"wt-wt"}`
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on reminder set claim without tool call when reminder is preferred", func(t *testing.T) {
		current := "已设置提醒：10秒后提醒你喝水"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false, false, true)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on pending file-read wait claim without actual tool call", func(t *testing.T) {
		current := "I need to wait for all email contents to come back before I can analyze and write the report. The action blocks above have been submitted. Please share the results of those file reads."
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue for fake pending file reads, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("continues on once the reads resolve claim without actual tool call", func(t *testing.T) {
		current := "Once the reads resolve, I'll triage the inbox and save the report. Right now I'm waiting for the file reads to come back."
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if !ok || reason != "pseudo_tool_call" {
			t.Fatalf("expected pseudo_tool_call auto-continue for pending read claim, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("does not auto-continue on reminder set claim when reminder is not preferred", func(t *testing.T) {
		current := "已设置提醒：10秒后提醒你喝水"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false, false, false)
		if ok {
			t.Fatalf("expected no auto-continue when reminder is not preferred, got reason=%q", reason)
		}
	})

	t.Run("does not treat a single cmd json example as pseudo tool-call", func(t *testing.T) {
		current := "你可以在 shell 里执行这个 JSON 示例：{\"cmd\":\"ls -la\"}"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for benign single cmd json, got reason=%q", reason)
		}
	})

	t.Run("does not treat xml tool example prose as pseudo tool-call", func(t *testing.T) {
		current := "下面是 XML 工具调用示例：<web_query><input>Apple AAPL stock price today2026</input></web_query>，不要实际执行。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for xml example prose, got reason=%q", reason)
		}
	})

	t.Run("does not treat bracketed tool example prose as pseudo tool-call", func(t *testing.T) {
		current := "下面是 bracketed 工具调用示例：[TOOL_CALL]{\"name\":\"tzkz0_web_search\",\"arguments\":\"{\\\"query\\\":\\\"小米 官网 手机\\\",\\\"max_results\\\":10}\"}[/TOOL_CALL]，不要实际执行。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for bracketed example prose, got reason=%q", reason)
		}
	})

	t.Run("does not treat format guidance json prose as pseudo tool-call", func(t *testing.T) {
		current := "工具调用格式如下：{\"name\":\"tzkz0_web_search\",\"arguments\":\"{\\\"query\\\":\\\"小米 官网 手机\\\",\\\"max_results\\\":10}\"}"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for format guidance JSON prose, got reason=%q", reason)
		}
	})

	t.Run("does not treat return guidance xml prose as pseudo tool-call", func(t *testing.T) {
		current := "你可以返回以下 XML：<web_query><input>Apple AAPL stock price today2026</input></web_query>"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for return guidance XML prose, got reason=%q", reason)
		}
	})

	t.Run("does not treat blockquote guidance json prose as pseudo tool-call", func(t *testing.T) {
		current := "文档说明：\n> {\"name\":\"tzkz0_web_search\",\"arguments\":\"{\\\"query\\\":\\\"小米 官网 手机\\\",\\\"max_results\\\":10}\"}"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for blockquote guidance JSON prose, got reason=%q", reason)
		}
	})

	t.Run("does not treat list item guidance xml prose as pseudo tool-call", func(t *testing.T) {
		current := "可选写法：\n- <web_query><input>Apple AAPL stock price today2026</input></web_query>"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for list-item guidance XML prose, got reason=%q", reason)
		}
	})

	t.Run("does not auto-continue for leaked command/workdir prefix when answer body is already concrete", func(t *testing.T) {
		current := "{\"command\":\"blue web_search query=\\\"BlueAgent GitHub release\\\"\"\"workdir\":\"/tmp/test-workspace\"}我先帮你搜到一批 BlueAgent 相关最新结果（当前检索到 5 条）：\n- SecurityWeek"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", false, false)
		if ok {
			t.Fatalf("expected no auto-continue for leaked command/workdir prefix with concrete answer body, got reason=%q", reason)
		}
	})

	t.Run("agent mode bootstraps missing todo after prior rounds", func(t *testing.T) {
		current := "我会继续修改实现并补充验证。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, true)
		if !ok || reason != "missing_todo" {
			t.Fatalf("expected missing_todo auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("agent mode continuation-style planning-first checklist forces missing_todo rewrite", func(t *testing.T) {
		current := "- [ ] 制定长期实施计划\n- [ ] 调研当前代码状态"
		ok, reason := shouldAutoContinueAfterToollessReplyForRequest(current, "", "继续推进这个任务直到完成", true, false)
		if !ok || reason != "missing_todo" {
			t.Fatalf("expected missing_todo rewrite for continuation bootstrap, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("agent mode completion reply without next-step guidance requests follow-up", func(t *testing.T) {
		current := "任务已完成。最终总结：功能可用。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, true)
		if !ok || reason != "missing_next_steps" {
			t.Fatalf("expected missing_next_steps auto-continue on completion reply, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("agent mode skips missing_todo when plan completion is known", func(t *testing.T) {
		current := "继续执行中。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, true, true)
		if ok {
			t.Fatalf("expected no auto-continue when plan completion is known, got reason=%q", reason)
		}
	})

	t.Run("agent mode requests next-step guidance when completion misses it", func(t *testing.T) {
		current := "任务已完成。完成内容：已执行。使用方法：已验证。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, true)
		if !ok || reason != "missing_next_steps" {
			t.Fatalf("expected missing_next_steps auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("agent mode completion with concrete localhost delivery does not force next steps", func(t *testing.T) {
		current := "已完成，游戏可直接运行，地址：http://localhost:3000"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, true)
		if ok {
			t.Fatalf("expected no auto-continue for concrete localhost delivery, got reason=%q", reason)
		}
	})

	t.Run("agent mode completion with pending tracked checklist does not force next steps", func(t *testing.T) {
		current := "任务已完成。最终总结：功能可用。"
		tracked := "- [x] 创建实现计划\n- [ ] 执行计划步骤"
		ok, reason := shouldAutoContinueAfterToollessReply(current, tracked, true, true)
		if ok {
			t.Fatalf("expected no auto-continue when tracked checklist is still pending, got reason=%q", reason)
		}
	})

	t.Run("agent mode completion after missing_todo bootstrap does not force next steps", func(t *testing.T) {
		current := "任务已完成。最终总结：实现可用并已验证。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, true, false, false, false)
		if ok {
			t.Fatalf("expected no auto-continue when missing_next_steps is suppressed after missing_todo bootstrap, got reason=%q", reason)
		}
	})

	t.Run("agent mode requests todo reconciliation for wrap-up reply with pending checklist", func(t *testing.T) {
		current := "交付如下：我先给你当前结果和后续建议。后续建议：可以继续补一轮验证。"
		tracked := "- [x] 收集信息\n- [ ] 输出最终报告"
		ok, reason := shouldAutoContinueAfterToollessReply(current, tracked, true, true)
		if !ok || reason != "todo_reconcile" {
			t.Fatalf("expected todo_reconcile auto-continue, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("agent mode does not request next-step guidance when already present", func(t *testing.T) {
		current := "任务已完成。完成内容：已执行。使用方法：已验证。如果你愿意，我还可以帮你：1. 如果你愿意，我可以帮你运行一轮回归测试。"
		ok, reason := shouldAutoContinueAfterToollessReply(current, "", true, true)
		if ok {
			t.Fatalf("expected no auto-continue when next-step guidance already exists, got reason=%q", reason)
		}
	})
}

func TestBuildReducedContinuationRecoveryRequest_AggressiveFallbackShrinksWhenNeeded(t *testing.T) {
	chatReq := llm.ChatRequest{
		Model: "gpt-5.3-codex-spark",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "system instructions"},
			{Role: llm.RoleAssistant, Content: "partial previous reply"},
			{Role: llm.RoleUser, Content: "continue please"},
		},
		Tools: []llm.Tool{
			{Name: "exec", Description: "execute command"},
			{Name: "web_query", Description: "search web"},
		},
	}

	reduced := buildReducedContinuationRecoveryRequest(chatReq)
	if len(reduced.Messages) >= len(chatReq.Messages) {
		t.Fatalf("reduced messages should shrink, got %d from %d", len(reduced.Messages), len(chatReq.Messages))
	}
	if len(reduced.Messages) == 0 {
		t.Fatal("reduced messages should not be empty")
	}
}

func TestExtractPlanChecklistFromToolRound(t *testing.T) {
	t.Run("extracts checklist from exec plan command result", func(t *testing.T) {
		calls := []llm.ToolCall{
			{
				Name:      "exec",
				Arguments: `{"command":"plan_update task_index=1 checked=true"}`,
			},
		}
		results := []llm.Message{
			{
				Role:    llm.RoleTool,
				Content: `{"status":"completed","data":{"checklist":"- [x] step1\n- [ ] step2"}}`,
			},
		}

		checklist, ok := extractPlanChecklistFromToolRound(calls, results)
		if !ok {
			t.Fatal("expected checklist extraction to succeed")
		}
		if checklist != "- [x] step1\n- [ ] step2" {
			t.Fatalf("unexpected checklist: %q", checklist)
		}
	})

	t.Run("ignores non-plan exec commands", func(t *testing.T) {
		calls := []llm.ToolCall{
			{
				Name:      "exec",
				Arguments: `{"command":"ls -la"}`,
			},
		}
		results := []llm.Message{
			{
				Role:    llm.RoleTool,
				Content: `{"status":"completed","data":{"checklist":"- [ ] should-not-be-used"}}`,
			},
		}

		if checklist, ok := extractPlanChecklistFromToolRound(calls, results); ok || checklist != "" {
			t.Fatalf("expected non-plan exec command to be ignored, got ok=%v checklist=%q", ok, checklist)
		}
	})

	t.Run("extracts checklist from direct plan tool result", func(t *testing.T) {
		calls := []llm.ToolCall{
			{
				Name:      "plan_create",
				Arguments: `{"tasks":["a","b"]}`,
			},
		}
		results := []llm.Message{
			{
				Role:    llm.RoleTool,
				Content: `{"checklist":"- [ ] a\n- [ ] b"}`,
			},
		}

		checklist, ok := extractPlanChecklistFromToolRound(calls, results)
		if !ok || checklist == "" {
			t.Fatalf("expected direct plan tool checklist extraction, got ok=%v checklist=%q", ok, checklist)
		}
	})
}

func TestExtractPlanCompletionFromToolRound(t *testing.T) {
	t.Run("extracts all_completed from exec plan command result", func(t *testing.T) {
		calls := []llm.ToolCall{
			{
				Name:      "exec",
				Arguments: `{"command":"plan_update task_index=2 checked=true"}`,
			},
		}
		results := []llm.Message{
			{
				Role:    llm.RoleTool,
				Content: `{"status":"completed","data":{"all_completed":"true","pending_count":"0","checklist":"- [x] a\n- [x] b"}}`,
			},
		}

		done, ok := extractPlanCompletionFromToolRound(calls, results)
		if !ok {
			t.Fatal("expected plan completion extraction to succeed")
		}
		if !done {
			t.Fatal("expected plan completion to be true")
		}
	})

	t.Run("extracts incomplete state from direct plan tool result", func(t *testing.T) {
		calls := []llm.ToolCall{
			{
				Name:      "plan_update",
				Arguments: `{"task_index":1,"checked":false}`,
			},
		}
		results := []llm.Message{
			{
				Role:    llm.RoleTool,
				Content: `{"operation":"update","task_count":2,"completed_count":1,"pending_count":1,"all_completed":false}`,
			},
		}

		done, ok := extractPlanCompletionFromToolRound(calls, results)
		if !ok {
			t.Fatal("expected plan completion extraction to succeed")
		}
		if done {
			t.Fatal("expected plan completion to be false")
		}
	})

	t.Run("ignores non-plan exec commands", func(t *testing.T) {
		calls := []llm.ToolCall{
			{
				Name:      "exec",
				Arguments: `{"command":"ls -la"}`,
			},
		}
		results := []llm.Message{
			{
				Role:    llm.RoleTool,
				Content: `{"status":"completed","data":{"all_completed":"true"}}`,
			},
		}

		if done, ok := extractPlanCompletionFromToolRound(calls, results); ok || done {
			t.Fatalf("expected non-plan exec completion to be ignored, got ok=%v done=%v", ok, done)
		}
	})
}

func TestSyncTrackedTodoAfterToolRound(t *testing.T) {
	t.Run("replaces tracked checklist when tool returns explicit update", func(t *testing.T) {
		tracked := "- [ ] step1\n- [ ] step2"
		updatedChecklist := "- [x] step1\n- [ ] step2"

		got, changed := syncTrackedTodoAfterToolRound(tracked, updatedChecklist, true, false)
		if !changed {
			t.Fatal("expected tracked checklist to be updated")
		}
		if got != updatedChecklist {
			t.Fatalf("unexpected checklist after explicit update: %q", got)
		}
	})

	t.Run("marks remaining items done when tool reports plan completion", func(t *testing.T) {
		tracked := "- [x] step1\n- [ ] step2"
		want := "- [x] step1\n- [x] step2"

		got, changed := syncTrackedTodoAfterToolRound(tracked, "", false, true)
		if !changed {
			t.Fatal("expected tracked checklist to be completed")
		}
		if got != want {
			t.Fatalf("unexpected checklist after plan completion: %q", got)
		}
	})

	t.Run("keeps tracked checklist unchanged without explicit tool update", func(t *testing.T) {
		tracked := "- [ ] step1\n- [ ] step2"

		got, changed := syncTrackedTodoAfterToolRound(tracked, "", false, false)
		if changed {
			t.Fatalf("expected checklist to remain unchanged, got=%q", got)
		}
		if got != tracked {
			t.Fatalf("unexpected checklist mutation without explicit update: %q", got)
		}
	})

	t.Run("rejects planning-first tool bootstrap for open-ended continuation request", func(t *testing.T) {
		got, changed := syncTrackedTodoAfterToolRoundForRequest(
			"",
			"继续推进这个任务直到完成",
			"- [ ] 制定长期实施计划\n- [ ] 调研当前代码状态",
			true,
			false,
		)
		if changed {
			t.Fatalf("expected planning-first tool bootstrap to be rejected, got=%q", got)
		}
		if got != "" {
			t.Fatalf("expected no tracked checklist after rejection, got=%q", got)
		}
	})

	t.Run("accepts discovery-first tool bootstrap for open-ended continuation request", func(t *testing.T) {
		want := "- [ ] 调研当前代码状态\n- [ ] 根据发现调整执行计划"
		got, changed := syncTrackedTodoAfterToolRoundForRequest(
			"",
			"继续推进这个任务直到完成",
			want,
			true,
			false,
		)
		if !changed {
			t.Fatal("expected discovery-first tool bootstrap to be accepted")
		}
		if got != want {
			t.Fatalf("unexpected accepted tool bootstrap: %q", got)
		}
	})

	t.Run("completes remaining items when tool round produces the requested artifact", func(t *testing.T) {
		tracked := "- [x] gather facts\n- [ ] save final report"
		toolCalls := []llm.ToolCall{{ID: "call-write-1", Name: "write_commit"}}
		toolResults := []llm.Message{
			{
				Role:       llm.RoleTool,
				ToolCallID: "call-write-1",
				Content:    `{"success":true,"path":"reports/final.md"}`,
			},
		}

		got, changed := reconcileTrackedTodoAfterToolRound(
			tracked,
			"Please write the final report to reports/final.md.",
			toolCalls,
			toolResults,
			"",
			false,
			false,
		)
		want := "- [x] gather facts\n- [x] save final report"
		if !changed {
			t.Fatal("expected checklist to be completed after explicit artifact delivery")
		}
		if got != want {
			t.Fatalf("unexpected checklist after artifact delivery: %q", got)
		}
	})
}

func TestSyncTrackedTodoAfterCompletionSignal(t *testing.T) {
	t.Run("completes all remaining items for an explicit artifact delivery reply", func(t *testing.T) {
		tracked := "- [x] gather facts\n- [ ] write final report\n- [ ] share final answer"
		current := "Saved the requested file to \"reports/final.md\"."

		got, changed := syncTrackedTodoAfterCompletionSignal(tracked, current)
		want := "- [x] gather facts\n- [x] write final report\n- [x] share final answer"
		if !changed {
			t.Fatal("expected explicit delivery reply to complete remaining todo items")
		}
		if got != want {
			t.Fatalf("unexpected checklist after explicit delivery reply: %q", got)
		}
	})
}

func TestSyncTrackedTodoAfterToollessChecklist(t *testing.T) {
	t.Run("bootstraps the initial checklist from a toolless reply", func(t *testing.T) {
		current := "- [ ] 收集信息\n- [ ] 写总结"

		got, changed := syncTrackedTodoAfterToollessChecklist("", current)
		if !changed {
			t.Fatal("expected initial checklist bootstrap to be accepted")
		}
		if got != current {
			t.Fatalf("unexpected bootstrapped checklist: %q", got)
		}
	})

	t.Run("ignores intermediate checklist echoes without real completion", func(t *testing.T) {
		tracked := "- [ ] 收集信息\n- [ ] 写总结"
		current := "- [x] 收集信息\n- [ ] 写总结\n\n我继续执行第二步。"

		got, changed := syncTrackedTodoAfterToollessChecklist(tracked, current)
		if changed {
			t.Fatalf("expected duplicate checklist echo to be ignored, got=%q", got)
		}
		if got != tracked {
			t.Fatalf("unexpected checklist mutation for toolless echo: %q", got)
		}
	})

	t.Run("accepts explicit final completion for the same checklist", func(t *testing.T) {
		tracked := "- [ ] 收集信息\n- [ ] 写总结"
		current := "任务已完成。最终总结：\n\n- [x] 收集信息\n- [x] 写总结"
		want := "- [x] 收集信息\n- [x] 写总结"

		got, changed := syncTrackedTodoAfterToollessChecklist(tracked, current)
		if !changed {
			t.Fatal("expected completion-style checklist update to be accepted")
		}
		if got != want {
			t.Fatalf("unexpected completed checklist: %q", got)
		}
	})

	t.Run("rejects planning-first initial checklist for open-ended continuation bootstrap", func(t *testing.T) {
		current := "- [ ] 制定长期实施计划\n- [ ] 调研当前代码状态"

		got, changed := syncTrackedTodoAfterToollessChecklistForRequest("", current, "继续推进这个任务直到完成")
		if changed {
			t.Fatalf("expected planning-first bootstrap to be rejected, got=%q", got)
		}
		if got != "" {
			t.Fatalf("expected no canonical checklist capture for rejected bootstrap, got=%q", got)
		}
	})

	t.Run("accepts discovery-first initial checklist for open-ended continuation bootstrap", func(t *testing.T) {
		current := "- [ ] 调研当前代码状态\n- [ ] 根据发现调整执行计划"

		got, changed := syncTrackedTodoAfterToollessChecklistForRequest("", current, "继续推进这个任务直到完成")
		if !changed {
			t.Fatal("expected discovery-first bootstrap to be accepted")
		}
		if got != current {
			t.Fatalf("unexpected accepted checklist: %q", got)
		}
	})
}

func TestTodoChecklistPersistenceHelpers(t *testing.T) {
	t.Run("extracts the first checklist block from mixed content", func(t *testing.T) {
		content := `进度如下：

- [x] collect facts
- [ ] write summary

继续执行第二步。`
		got, ok := extractFirstTodoChecklist(content)
		if !ok {
			t.Fatal("expected checklist block to be extracted")
		}
		want := `- [x] collect facts
- [ ] write summary`
		if got != want {
			t.Fatalf("unexpected checklist block: %q", got)
		}
	})

	t.Run("matches checklist signatures regardless of checkbox state", func(t *testing.T) {
		pending := `- [ ] collect facts
- [ ] write summary`
		updated := `- [x] collect facts
- [ ] write summary`
		if todoChecklistSignature(pending) == "" {
			t.Fatal("expected non-empty checklist signature")
		}
		if todoChecklistSignature(pending) != todoChecklistSignature(updated) {
			t.Fatalf("expected matching signatures, pending=%q updated=%q", todoChecklistSignature(pending), todoChecklistSignature(updated))
		}
	})

	t.Run("strips duplicate checklist when persisting a follow-up narrative", func(t *testing.T) {
		tracked := `- [ ] collect facts
- [ ] write summary`
		content := `- [x] collect facts
- [ ] write summary

继续执行第二步。`
		got := stripDuplicateTodoChecklistForPersistence(content, tracked)
		if got != "继续执行第二步。" {
			t.Fatalf("unexpected stripped follow-up content: %q", got)
		}
	})

	t.Run("keeps canonical todo updates as checklist-only content", func(t *testing.T) {
		tracked := `- [ ] collect facts
- [ ] write summary`
		content := `- [x] collect facts
- [ ] write summary

继续执行第二步。`
		got := todoAwarePersistedContent(content, tracked, true)
		want := `- [ ] collect facts
- [ ] write summary`
		if got != want {
			t.Fatalf("unexpected canonical todo content: %q", got)
		}
	})
}

func TestFilterPseudoDirectiveDeltaForStreaming(t *testing.T) {
	t.Run("suppresses codex directive chunks and keeps suppression sticky in same round", func(t *testing.T) {
		suppressing := false
		suppressedChunks := 0

		first := filterPseudoDirectiveDeltaForStreaming(
			"先给结论：to=functions.exec {\"command\":\"blue help browser\"}",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if first != "先给结论：" {
			t.Fatalf("unexpected first visible delta: %q", first)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after directive leakage")
		}

		noise := filterPseudoDirectiveDeltaForStreaming(
			"{\"command\":\"...\",\"workdir\":\"/tmp/workspace\"}",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if noise != "" {
			t.Fatalf("expected noise chunk to be suppressed, got %q", noise)
		}

		recovery := filterPseudoDirectiveDeltaForStreaming(
			"这是最终答复。",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if recovery != "" {
			t.Fatalf("expected recovery chunk to stay suppressed within same round, got %q", recovery)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after recovery chunk in sticky suppression mode")
		}
	})

	t.Run("detects recipient_name style directive leakage", func(t *testing.T) {
		suppressing := false
		suppressedChunks := 0
		visible := filterPseudoDirectiveDeltaForStreaming(
			"{\"recipient_name\":\"functions.exec\",\"parameters\":{\"command\":\"blue help browser\"}}",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if visible != "" {
			t.Fatalf("expected recipient_name directive chunk to be fully suppressed, got %q", visible)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after recipient_name directive")
		}
	})

	t.Run("suppresses cmd plus tool-wrapper leakage", func(t *testing.T) {
		suppressing := false
		suppressedChunks := 0
		visible := filterPseudoDirectiveDeltaForStreaming(
			"{\"cmd\":\"ls -la\"}I’ll inspect now.{\"tool\":\"exec\",\"cmd\":\"ls -la\"}\n```tool\n{\"name\":\"exec\",\"arguments\":{\"cmd\":\"ls -la\"}}\n```\n<exec>{\"cmd\":\"ls -la\"}</exec>",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if visible != "" {
			t.Fatalf("expected cmd/tool-wrapper leakage to be fully suppressed, got %q", visible)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after cmd/tool-wrapper leakage")
		}
	})

	t.Run("keeps suppressing across long noise bursts and suppresses clean text in same round", func(t *testing.T) {
		suppressing := false
		suppressedChunks := 0

		first := filterPseudoDirectiveDeltaForStreaming(
			"{\"tool_uses\":[...]}",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if first != "" {
			t.Fatalf("expected initial tool_uses leakage to be fully suppressed, got %q", first)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after tool_uses leakage")
		}

		for i := 0; i < 120; i++ {
			noise := filterPseudoDirectiveDeltaForStreaming(
				"with recipient_name and parameters to multi_tool_use.parallel.",
				nil,
				&suppressing,
				&suppressedChunks,
			)
			if noise != "" {
				t.Fatalf("expected long-burst scaffold chunk %d to stay suppressed, got %q", i, noise)
			}
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after long noise burst")
		}

		recovery := filterPseudoDirectiveDeltaForStreaming(
			"这是最终答复。",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if recovery != "" {
			t.Fatalf("expected recovery chunk to remain suppressed in same round, got %q", recovery)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after recovery chunk in sticky suppression mode")
		}
	})

	t.Run("suppresses leaked tool envelope burst with code fence and recipient phrase", func(t *testing.T) {
		suppressing := false
		suppressedChunks := 0

		first := filterPseudoDirectiveDeltaForStreaming(
			"{\"tool_uses\":[...]}",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if first != "" {
			t.Fatalf("expected initial leakage to be fully suppressed, got %q", first)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after initial leakage")
		}

		fence := filterPseudoDirectiveDeltaForStreaming(
			"```",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if fence != "" {
			t.Fatalf("expected code fence chunk to be suppressed, got %q", fence)
		}

		recipient := filterPseudoDirectiveDeltaForStreaming(
			"with recipient multi_tool_use.parallel. We can do that again.",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if recipient != "" {
			t.Fatalf("expected recipient scaffold chunk to be suppressed, got %q", recipient)
		}

		envelope := filterPseudoDirectiveDeltaForStreaming(
			"{\"data\":{\"format\":\"xml\",\"result\":\"<web_search>...</web_search>\"},\"duration_ms\":5,\"exit_code\":0,\"host\":\"local\",\"session_id\":\"16b745a8\",\"status\":\"completed\",\"stdout\":\"format: xml\"}",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if envelope != "" {
			t.Fatalf("expected leaked tool envelope chunk to be suppressed, got %q", envelope)
		}

		recovery := filterPseudoDirectiveDeltaForStreaming(
			"这是最终答复。",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if recovery != "" {
			t.Fatalf("expected recovery chunk to remain suppressed in same round, got %q", recovery)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after recovery chunk in sticky suppression mode")
		}
	})

	t.Run("starts suppression when stream begins with leaked tool envelope", func(t *testing.T) {
		suppressing := false
		suppressedChunks := 0
		visible := filterPseudoDirectiveDeltaForStreaming(
			"{\"data\":{\"format\":\"xml\",\"result\":\"<web_search>...</web_search>\"},\"duration_ms\":5,\"exit_code\":0,\"host\":\"local\",\"session_id\":\"16b745a8\",\"status\":\"completed\",\"stdout\":\"format: xml\"}",
			nil,
			&suppressing,
			&suppressedChunks,
		)
		if visible != "" {
			t.Fatalf("expected envelope-only initial chunk to be suppressed, got %q", visible)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after envelope-only initial chunk")
		}
	})

	t.Run("fully suppresses recoverable typeless native-doc pseudo call chunk", func(t *testing.T) {
		suppressing := false
		suppressedChunks := 0
		visible := filterPseudoDirectiveDeltaForStreaming(
			"继续用 PDF 工具创建：\n\n```typeless\n"+
				"{\"action\":\"create\",\"output_path\":\"reports/qwen36_growth.pdf\",\"title\":\"Qwen3.6 Benchmark 大幅增长分析\",\"markdown\":\"# Qwen3.6 Benchmark 大幅增长分析\\n\\n- SkillsBench Avg5: +552%\"}\n"+
				"```\n\n这次我直接生成杂志版 PDF。",
			[]llm.Tool{{Name: "pdf"}},
			&suppressing,
			&suppressedChunks,
		)
		if visible != "" {
			t.Fatalf("expected recoverable typeless native-doc chunk to be fully suppressed, got %q", visible)
		}
		if !suppressing {
			t.Fatal("expected suppressing=true after typeless native-doc pseudo call chunk")
		}
	})
}

func TestIsLikelyTaskCompletionResponse_RecognizesDeepSearchFinalReport(t *testing.T) {
	content := "执行摘要：BlueAgent 近期版本更新集中在工具链与文档。\n" +
		"关键发现：发布说明与文档更新一致。\n" +
		"风险与不确定性：社区二手信息存在时效偏差。\n" +
		"来源：https://github.com/blueagent/blueagent/releases"

	if !isLikelyTaskCompletionResponse(content) {
		t.Fatalf("expected deep-search final report to count as completion, got false for %q", content)
	}
}

func TestBuildAutoContinueNudges(t *testing.T) {
	if got := buildToollessAutoContinueNudge(false); got == "" {
		t.Fatalf("expected non-agent toolless nudge to be non-empty")
	}
	if got := buildToollessAutoContinueNudge(false); !strings.Contains(got, "Tool guidance constraints") || !strings.Contains(got, "structured tool_calls only") {
		t.Fatalf("expected non-agent toolless nudge to include tool guidance constraints, got=%q", got)
	}
	if got := buildToollessAutoContinueNudge(false); !strings.Contains(got, "do not run `blue reminder --help`") {
		t.Fatalf("expected non-agent toolless nudge to block reminder help fallback, got=%q", got)
	}
	if got := buildToollessAutoContinueNudge(false); !strings.Contains(got, "blue exec command='...'") || !strings.Contains(got, "instead of inventing commands like `blue summarize`") {
		t.Fatalf("expected non-agent toolless nudge to steer external CLIs through blue exec, got=%q", got)
	}
	if got := buildToollessAutoContinueNudge(false); !strings.Contains(got, "Treat documentation-only examples and removed legacy helper names as docs") {
		t.Fatalf("expected non-agent toolless nudge to mention removed legacy helper names, got=%q", got)
	}
	if got := buildToollessAutoContinueNudge(false); !strings.Contains(got, "Prefer `web_query` as the unified public-web tool") || !strings.Contains(got, "`web_search`, `web_fetch`, and `web_read` are compatibility aliases") {
		t.Fatalf("expected non-agent toolless nudge to mention unified web_query routing, got=%q", got)
	}
	if got := buildToollessAutoContinueNudge(false); !strings.Contains(got, "`Authorization`, `Cookie`, or `browser_target_id`") || !strings.Contains(got, "relay/local Chrome") {
		t.Fatalf("expected non-agent toolless nudge to mention auth/session reuse before browser fallback, got=%q", got)
	}

	if got := buildToollessAutoContinueNudge(false); !strings.Contains(got, "append=true") || !strings.Contains(got, "large file writes") {
		t.Fatalf("expected non-agent toolless nudge to include chunked write guidance, got=%q", got)
	}

	agentToolless := buildToollessAutoContinueNudge(true)
	if !strings.Contains(agentToolless, "continuous improvement loop") || !strings.Contains(agentToolless, "next concrete improvement") {
		t.Fatalf("expected agent toolless nudge to include loop guidance, got=%q", agentToolless)
	}
	if !strings.Contains(agentToolless, "existing canonical TODO checklist") || !strings.Contains(agentToolless, "reprint the full checklist with updated checkbox states") {
		t.Fatalf("expected agent toolless nudge to enforce checklist reprint guidance, got=%q", agentToolless)
	}
	if !strings.Contains(agentToolless, "research") || !strings.Contains(agentToolless, "currently exposed") || !strings.Contains(agentToolless, "long-range planning") {
		t.Fatalf("expected agent toolless nudge to prefer exposed discovery before long-range planning, got=%q", agentToolless)
	}
	if strings.Contains(agentToolless, "advisor") {
		t.Fatalf("expected agent toolless nudge not to name hidden advisor directly, got=%q", agentToolless)
	}
	if !strings.Contains(agentToolless, "Tool guidance constraints") {
		t.Fatalf("expected agent toolless nudge to include tool guidance constraints, got=%q", agentToolless)
	}

	agentPostTool := buildPostToolAutoContinueNudge(true)
	if !strings.Contains(agentPostTool, "agent loop") || !strings.Contains(agentPostTool, "next concrete improvement") {
		t.Fatalf("expected agent post-tool nudge to include loop guidance, got=%q", agentPostTool)
	}
	if !strings.Contains(agentPostTool, "existing canonical TODO checklist") || !strings.Contains(agentPostTool, "reprint the full checklist with updated checkbox states") {
		t.Fatalf("expected agent post-tool nudge to enforce checklist reprint guidance, got=%q", agentPostTool)
	}
	if !strings.Contains(agentPostTool, "discovery pass") || !strings.Contains(agentPostTool, "long-range plan") {
		t.Fatalf("expected agent post-tool nudge to tighten planning after discovery evidence, got=%q", agentPostTool)
	}
	if strings.Contains(agentPostTool, "advisor") {
		t.Fatalf("expected agent post-tool nudge not to name hidden advisor directly, got=%q", agentPostTool)
	}
	if !strings.Contains(agentPostTool, "append=true") || !strings.Contains(agentPostTool, "Tool guidance constraints") {
		t.Fatalf("expected agent post-tool nudge to include chunked write tool guidance, got=%q", agentPostTool)
	}

	pseudo := buildToollessAutoContinueNudgeForReason(false, "pseudo_tool_call")
	if strings.Contains(pseudo, "fake tool-call text") {
		t.Fatalf("expected pseudo-tool nudge not to include dedicated fake-tool wording, got=%q", pseudo)
	}
	if !strings.Contains(pseudo, "Now actually execute by calling available tools") {
		t.Fatalf("expected pseudo-tool nudge to reuse generic execution nudge, got=%q", pseudo)
	}
	if !strings.Contains(pseudo, "Tool guidance constraints") {
		t.Fatalf("expected pseudo-tool nudge to include tool guidance constraints, got=%q", pseudo)
	}
	pseudoAgent := buildToollessAutoContinueNudgeForReason(true, "pseudo_tool_call")
	if !strings.Contains(pseudoAgent, "continuous improvement loop") {
		t.Fatalf("expected agent pseudo-tool nudge to include loop guidance, got=%q", pseudoAgent)
	}
	if !strings.Contains(pseudoAgent, "existing canonical TODO checklist") {
		t.Fatalf("expected agent pseudo-tool nudge to include canonical TODO continuity guidance, got=%q", pseudoAgent)
	}
	if !strings.Contains(pseudoAgent, "Tool guidance constraints") {
		t.Fatalf("expected agent pseudo-tool nudge to include tool guidance constraints, got=%q", pseudoAgent)
	}
	missingTodo := buildToollessAutoContinueNudgeForReason(true, "missing_todo")
	if !strings.Contains(missingTodo, "checklist bootstrap required") || !strings.Contains(missingTodo, "`- [ ] step`") {
		t.Fatalf("expected missing_todo nudge to enforce checklist bootstrap format, got=%q", missingTodo)
	}
	if !strings.Contains(missingTodo, "Reprint the full checklist with updated checkbox states before each new action or summary") {
		t.Fatalf("expected missing_todo nudge to require checklist reprint before progress, got=%q", missingTodo)
	}
	if !strings.Contains(missingTodo, "currently exposed research-family tool") || !strings.Contains(missingTodo, "before broad long-range planning") {
		t.Fatalf("expected missing_todo nudge to bootstrap discovery with exposed tools before broad planning, got=%q", missingTodo)
	}
	if strings.Contains(missingTodo, "research/advisor") {
		t.Fatalf("expected missing_todo nudge not to use research/advisor wording when advisor is hidden, got=%q", missingTodo)
	}
	pendingTodo := buildToollessAutoContinueNudgeForReason(true, "pending_todo")
	if !strings.Contains(pendingTodo, "FIRST re-output the full checklist with updated checkbox states") || !strings.Contains(pendingTodo, "rewriting the full checklist on each progress turn") {
		t.Fatalf("expected pending_todo nudge to require full checklist rewrite each progress turn, got=%q", pendingTodo)
	}
	if !strings.Contains(pendingTodo, "at least one real tool call") {
		t.Fatalf("expected pending_todo nudge to enforce real execution, got=%q", pendingTodo)
	}
	if !strings.Contains(pendingTodo, "currently exposed research-family tool") || !strings.Contains(pendingTodo, "before broadening the long-range checklist") {
		t.Fatalf("expected pending_todo nudge to prefer exposed discovery before broadening the long-range checklist, got=%q", pendingTodo)
	}
	if strings.Contains(pendingTodo, "research/advisor") {
		t.Fatalf("expected pending_todo nudge not to use research/advisor wording when advisor is hidden, got=%q", pendingTodo)
	}
	todoReconcile := buildToollessAutoContinueNudgeForReason(true, "todo_reconcile")
	if !strings.Contains(todoReconcile, "plan_update") || !strings.Contains(todoReconcile, "canonical TODO checklist") {
		t.Fatalf("expected todo_reconcile nudge to require checklist synchronization, got=%q", todoReconcile)
	}
	missingNextSteps := buildToollessAutoContinueNudgeForReason(true, "missing_next_steps")
	if !strings.Contains(missingNextSteps, "WITHOUT calling tools") || !strings.Contains(missingNextSteps, "If you'd like, I can also help with") {
		t.Fatalf("expected missing_next_steps nudge to enforce completion + next-step guidance, got=%q", missingNextSteps)
	}
	if !strings.Contains(missingNextSteps, "If you'd like, I can help you") {
		t.Fatalf("expected missing_next_steps nudge to prefer optional help-offer phrasing, got=%q", missingNextSteps)
	}
	summaryIntro := buildToollessAutoContinueNudgeForReason(false, "summary_intro")
	if !strings.Contains(summaryIntro, "WITHOUT calling tools") || !strings.Contains(summaryIntro, "If you'd like, I can also help with") {
		t.Fatalf("expected summary_intro nudge to enforce continuation summary + next steps, got=%q", summaryIntro)
	}
	if !strings.Contains(summaryIntro, "If you'd like, I can help you") {
		t.Fatalf("expected summary_intro nudge to prefer optional help-offer phrasing, got=%q", summaryIntro)
	}

	if shouldPersistToollessRoundContent("pseudo_tool_call") {
		t.Fatal("expected pseudo_tool_call rounds not to be persisted")
	}
	if shouldPersistToollessRoundContent("missing_next_steps") {
		t.Fatal("expected missing_next_steps rounds not to be persisted")
	}
	if shouldPersistToollessRoundContent("summary_intro") {
		t.Fatal("expected summary_intro rounds not to be persisted")
	}
	if !shouldPersistToollessRoundContent("action_pledge") {
		t.Fatal("expected action_pledge rounds to be persisted")
	}

	assistantPseudo := buildToollessAutoContinueAssistantContent("{\"cmd\":\"ls -la\"}", "pseudo_tool_call")
	if strings.Contains(assistantPseudo, "{\"cmd\"") {
		t.Fatalf("expected pseudo assistant follow-up content to discard raw fake tool text, got=%q", assistantPseudo)
	}
	assistantNormal := buildToollessAutoContinueAssistantContent("normal content", "action_pledge")
	if assistantNormal != "normal content" {
		t.Fatalf("expected normal assistant follow-up content to pass through, got=%q", assistantNormal)
	}
}

func TestClassifyEmptyPostToolAutoContinueReason(t *testing.T) {
	if got := classifyEmptyPostToolAutoContinueReason("", false, false); got != "post_tool_summary" {
		t.Fatalf("non-agent reason = %q, want post_tool_summary", got)
	}
	if got := classifyEmptyPostToolAutoContinueReason("", true, false); got != "missing_todo" {
		t.Fatalf("agent missing TODO reason = %q, want missing_todo", got)
	}
	if got := classifyEmptyPostToolAutoContinueReason("- [ ] 搜索最近动态", true, false); got != "pending_todo" {
		t.Fatalf("agent pending TODO reason = %q, want pending_todo", got)
	}
	if got := classifyEmptyPostToolAutoContinueReason("- [x] 搜索最近动态", true, true); got != "post_tool_summary" {
		t.Fatalf("agent completed plan reason = %q, want post_tool_summary", got)
	}
}

func TestShouldCollapseToollessAutoContinueRound(t *testing.T) {
	if !shouldCollapseToollessAutoContinueRound("pending_todo", "- [ ] step 1") {
		t.Fatal("expected pending_todo rounds to be collapsed")
	}
	if !shouldCollapseToollessAutoContinueRound("missing_todo", "- [ ] step 1") {
		t.Fatal("expected missing_todo rounds to be collapsed")
	}
	if !shouldCollapseToollessAutoContinueRound("deep_search_min_rounds", "先给结论") {
		t.Fatal("expected deep_search_min_rounds rounds to be collapsed")
	}
	if !shouldCollapseToollessAutoContinueRound("action_pledge", "- [ ] step 1") {
		t.Fatal("expected checklist-style action_pledge rounds to be collapsed")
	}
	if shouldCollapseToollessAutoContinueRound("action_pledge", "我先去查，稍等几秒。") {
		t.Fatal("expected plain action_pledge rounds not to be collapsed")
	}
	if shouldCollapseToollessAutoContinueRound("pseudo_tool_call", "- [ ] step 1") {
		t.Fatal("expected pseudo_tool_call rounds not to be collapsed")
	}
}

func TestGetMaxAutoContinueForMode(t *testing.T) {
	h := &ChatHandler{}
	if got := h.getMaxAutoContinueForMode(false); got != maxAutoContinueDefault {
		t.Fatalf("non-agent max auto-continue = %d, want %d", got, maxAutoContinueDefault)
	}
	if got := h.getMaxAutoContinueForMode(true); got != maxAutoContinueAgent {
		t.Fatalf("agent max auto-continue = %d, want %d", got, maxAutoContinueAgent)
	}
}

func TestBumpContinuationDegradationWindowAndThreshold(t *testing.T) {
	h := &ChatHandler{}
	base := time.Date(2026, 3, 2, 14, 30, 0, 0, time.UTC)

	for i := 1; i < continuationDegradeAlertThreshold; i++ {
		count, alert := h.bumpContinuationDegradation(base)
		if count != i {
			t.Fatalf("count = %d, want %d", count, i)
		}
		if alert {
			t.Fatalf("unexpected alert before threshold at count=%d", count)
		}
	}

	count, alert := h.bumpContinuationDegradation(base)
	if count != continuationDegradeAlertThreshold {
		t.Fatalf("count = %d, want threshold %d", count, continuationDegradeAlertThreshold)
	}
	if !alert {
		t.Fatal("expected alert at threshold")
	}

	count, alert = h.bumpContinuationDegradation(base.Add(continuationDegradeAlertWindow + time.Second))
	if count != 1 {
		t.Fatalf("count after window reset = %d, want 1", count)
	}
	if alert {
		t.Fatal("did not expect alert after window reset")
	}
}

func TestToollessAutoContinueBudget(t *testing.T) {
	if shouldAutoContinueForReasonWithinBudget("pending_todo", false, 0, 0, 0, 0) {
		t.Fatal("expected non-agent pending_todo to be disabled")
	}
	if !shouldAutoContinueForReasonWithinBudget("pending_todo", true, 0, 0, 0, maxPendingTodoAutoContinueAgent-1) {
		t.Fatal("expected agent pending_todo within budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("pending_todo", true, 0, 0, 0, maxPendingTodoAutoContinueAgent) {
		t.Fatal("expected agent pending_todo at budget limit to stop")
	}

	if !shouldAutoContinueForReasonWithinBudget("pseudo_tool_call", false, maxPseudoToolCallAutoContinueDefault-1, 0, 0, 0) {
		t.Fatal("expected non-agent pseudo_tool_call within budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("pseudo_tool_call", false, maxPseudoToolCallAutoContinueDefault, 0, 0, 0) {
		t.Fatal("expected non-agent pseudo_tool_call at budget limit to stop")
	}

	if !shouldAutoContinueForReasonWithinBudget("pseudo_tool_call", true, maxPseudoToolCallAutoContinueAgent-1, 0, 0, 0) {
		t.Fatal("expected agent pseudo_tool_call within budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("pseudo_tool_call", true, maxPseudoToolCallAutoContinueAgent, 0, 0, 0) {
		t.Fatal("expected agent pseudo_tool_call at budget limit to stop")
	}

	if !shouldAutoContinueForReasonWithinBudget("action_pledge", false, 0, maxActionPledgeAutoContinueDefault-1, 0, 0) {
		t.Fatal("expected non-agent action_pledge within budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("action_pledge", false, 0, maxActionPledgeAutoContinueDefault, 0, 0) {
		t.Fatal("expected non-agent action_pledge at budget limit to stop")
	}

	if !shouldAutoContinueForReasonWithinBudget("action_pledge", true, 0, maxActionPledgeAutoContinueAgent-1, 0, 0) {
		t.Fatal("expected agent action_pledge within budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("action_pledge", true, 0, maxActionPledgeAutoContinueAgent, 0, 0) {
		t.Fatal("expected agent action_pledge at budget limit to stop")
	}
	if !shouldAutoContinueForReasonWithinBudget("summary_intro", false, 0, maxActionPledgeAutoContinueDefault-1, 0, 0) {
		t.Fatal("expected non-agent summary_intro within action-pledge budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("summary_intro", false, 0, maxActionPledgeAutoContinueDefault, 0, 0) {
		t.Fatal("expected non-agent summary_intro at action-pledge budget limit to stop")
	}

	if shouldAutoContinueForReasonWithinBudget("missing_todo", false, 0, 0, 0, 0) {
		t.Fatal("expected non-agent missing_todo to be disabled")
	}
	if !shouldAutoContinueForReasonWithinBudget("missing_todo", true, 0, 0, maxMissingTodoAutoContinueAgent-1, 0) {
		t.Fatal("expected agent missing_todo within budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("missing_todo", true, 0, 0, maxMissingTodoAutoContinueAgent, 0) {
		t.Fatal("expected agent missing_todo at budget limit to stop")
	}

	if shouldAutoContinueForReasonWithinBudget("missing_next_steps", false, 0, 0, 0, 0) {
		t.Fatal("expected non-agent missing_next_steps to be disabled")
	}
	if !shouldAutoContinueForReasonWithinBudget("missing_next_steps", true, 0, 0, 0, maxPendingTodoAutoContinueAgent-1) {
		t.Fatal("expected agent missing_next_steps within budget to continue")
	}
	if shouldAutoContinueForReasonWithinBudget("missing_next_steps", true, 0, 0, 0, maxPendingTodoAutoContinueAgent) {
		t.Fatal("expected agent missing_next_steps at budget limit to stop")
	}
}

func TestActionPledgeDuplicateDebounce(t *testing.T) {
	if shouldStopForDuplicateActionPledge("action_pledge", maxConsecutiveDuplicateActionPledgeAutoContinue) {
		t.Fatal("expected first action_pledge duplicate count within threshold")
	}
	if !shouldStopForDuplicateActionPledge("action_pledge", maxConsecutiveDuplicateActionPledgeAutoContinue+1) {
		t.Fatal("expected action_pledge duplicate count over threshold to stop")
	}
	if shouldStopForDuplicateActionPledge("pseudo_tool_call", 10) {
		t.Fatal("expected duplicate stop gate to ignore pseudo_tool_call")
	}
	if shouldStopForDuplicateActionPledge("summary_intro", maxConsecutiveDuplicateSummaryIntroAutoContinue) {
		t.Fatal("expected first summary_intro duplicate count within threshold")
	}
	if !shouldStopForDuplicateActionPledge("summary_intro", maxConsecutiveDuplicateSummaryIntroAutoContinue+1) {
		t.Fatal("expected summary_intro duplicate count over threshold to stop")
	}
}

func TestBuildToolFallbackText_RedactsSensitiveOutput(t *testing.T) {
	msgs := []llm.Message{
		{
			Role:    llm.RoleTool,
			Content: `{"stdout":"AWS_SECRET_ACCESS_KEY=abc123","stderr":"password=very-secret","error":"token leaked","exit_code":1}`,
		},
		{
			Role:    llm.RoleTool,
			Content: `{"status":"completed","stdout":"safe output"}`,
		},
	}

	out, toolCount := buildToolFallbackText(msgs, 4096)
	if toolCount != 2 {
		t.Fatalf("toolCount = %d, want 2", toolCount)
	}
	if strings.Contains(out, "AWS_SECRET_ACCESS_KEY") || strings.Contains(out, "password=very-secret") || strings.Contains(out, "token leaked") {
		t.Fatalf("expected fallback text to redact raw sensitive output, got=%q", out)
	}
	if !strings.Contains(out, "Status: 1 succeeded, 1 failed, 0 unknown.") {
		t.Fatalf("expected fallback status summary, got=%q", out)
	}
	if !strings.Contains(out, "retry summarizing") {
		t.Fatalf("expected fallback retry hint, got=%q", out)
	}
}

func TestBuildToolFallbackText_NoToolResults(t *testing.T) {
	out, toolCount := buildToolFallbackText([]llm.Message{
		{Role: llm.RoleAssistant, Content: "hello"},
	}, 4096)
	if toolCount != 0 {
		t.Fatalf("toolCount = %d, want 0", toolCount)
	}
	if !strings.Contains(out, "final summary is not available yet") {
		t.Fatalf("expected no-tool fallback text, got=%q", out)
	}
}

func TestBuildToolFallbackText_UsesExtractedSafeSummaryWhenAvailable(t *testing.T) {
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "帮我调研一下最近一周 blueagent 的动向"},
		{
			Role: llm.RoleAssistant,
			ToolCalls: []llm.ToolCall{
				{ID: "call_web_1", Name: "web_search", Arguments: `{"query":"blueagent latest"}`},
			},
		},
		{
			Role:       llm.RoleTool,
			ToolCallID: "call_web_1",
			Content:    `{"query":"blueagent latest","results":[{"title":"BlueAgent Releases","url":"https://github.com/blueagent/blueagent/releases","description":"release notes"},{"title":"BlueAgent Docs","url":"https://docs.blueagent.ai","description":"documentation"}],"stdout":"secret-token"}`,
		},
	}

	out, toolCount := buildToolFallbackText(msgs, 4096)
	if toolCount != 1 {
		t.Fatalf("toolCount = %d, want 1", toolCount)
	}
	if !strings.Contains(out, "简要摘要") {
		t.Fatalf("expected extracted safe summary marker, got=%q", out)
	}
	if !strings.Contains(out, "BlueAgent Releases") {
		t.Fatalf("expected extracted web search title in fallback, got=%q", out)
	}
	if strings.Contains(out, "Safe status:") {
		t.Fatalf("expected extracted summary path, got generic safe status fallback=%q", out)
	}
	if strings.Contains(out, "secret-token") {
		t.Fatalf("expected raw tool output redacted in fallback, got=%q", out)
	}
}

func TestBuildToolFallbackText_UsesExtractedSummaryForWebSearchXML(t *testing.T) {
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "帮我看看 BlueAgent 最近一周动态"},
		{
			Role: llm.RoleAssistant,
			ToolCalls: []llm.ToolCall{
				{ID: "call_web_xml_1", Name: "web_search", Arguments: `{"query":"blueagent weekly"}`},
			},
		},
		{
			Role:       llm.RoleTool,
			ToolCallID: "call_web_xml_1",
			Content: `<web_search>
  <query>blueagent weekly</query>
  <provider>duckduckgo</provider>
  <total_count>2</total_count>
  <results>
    <result><title>BlueAgent Weekly Update</title><url>https://example.com/a</url></result>
    <result><title>BlueAgent Release Notes</title><url>https://example.com/b</url></result>
  </results>
</web_search>`,
		},
	}

	out, toolCount := buildToolFallbackText(msgs, 4096)
	if toolCount != 1 {
		t.Fatalf("toolCount = %d, want 1", toolCount)
	}
	if !strings.Contains(out, "简要摘要") {
		t.Fatalf("expected extracted safe summary marker, got=%q", out)
	}
	if !strings.Contains(out, "BlueAgent Weekly Update") {
		t.Fatalf("expected extracted xml web_search title in fallback, got=%q", out)
	}
	if strings.Contains(out, "Safe status:") {
		t.Fatalf("expected extracted summary path, got generic safe status fallback=%q", out)
	}
}

func TestBuildToolFallbackTextWithOptions_UsesConciseSummaryWhenCardsVisible(t *testing.T) {
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "帮我调研一下最近一周 OpenClaw 的动向"},
		{
			Role: llm.RoleAssistant,
			ToolCalls: []llm.ToolCall{{
				ID:        "call_web_2",
				Name:      "web_search",
				Arguments: `{"query":"OpenClaw latest news 2025"}`,
			}},
		},
		{
			Role:       llm.RoleTool,
			ToolCallID: "call_web_2",
			Content:    `{"query":"OpenClaw latest news 2025","results":[{"title":"OpenClaw 发布周报","url":"https://example.com/openclaw-weekly"},{"title":"OpenClaw Roadmap Update","url":"https://example.com/openclaw-roadmap"}],"stdout":"secret-token"}`,
		},
	}

	out, toolCount := buildToolFallbackTextWithOptions(msgs, 4096, toolFallbackTextOptions{toolCardsVisible: true})
	if toolCount != 1 {
		t.Fatalf("toolCount = %d, want 1", toolCount)
	}
	if !strings.Contains(out, "我先根据已完成的工具结果，给你一个简要汇总") {
		t.Fatalf("expected concise cards-visible summary intro, got=%q", out)
	}
	if !strings.Contains(out, "详细执行记录见上方工具卡片") {
		t.Fatalf("expected cards-visible follow-up note, got=%q", out)
	}
	if !strings.Contains(out, "如果你愿意，我还可以帮你") {
		t.Fatalf("expected fallback summary to include next-step suggestions, got=%q", out)
	}
	if !strings.Contains(out, "OpenClaw 发布周报") {
		t.Fatalf("expected extracted search result title, got=%q", out)
	}
	if strings.Contains(out, "最终总结生成失败") {
		t.Fatalf("expected softer fallback wording without failure phrasing, got=%q", out)
	}
	if strings.Contains(out, "secret-token") {
		t.Fatalf("expected raw tool output redacted in fallback, got=%q", out)
	}
}

func TestBuildToolFallbackText_UsesToolNameSummaryWhenExtractionUnavailable(t *testing.T) {
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "帮我查一下近期项目进展"},
		{
			Role: llm.RoleAssistant,
			ToolCalls: []llm.ToolCall{
				{ID: "call_1", Name: "web_search"},
				{ID: "call_2", Name: "exec_command"},
			},
		},
		// Simulate concurrent completion order: call_2 returns before call_1.
		{Role: llm.RoleTool, ToolCallID: "call_2", Content: "execution completed"},
		{Role: llm.RoleTool, ToolCallID: "call_1", Content: `{"status":"running","stdout":"secret"}`},
	}

	out, toolCount := buildToolFallbackText(msgs, 4096)
	if toolCount != 2 {
		t.Fatalf("toolCount = %d, want 2", toolCount)
	}
	if strings.Contains(out, "Safe status:") {
		t.Fatalf("expected tool-name fallback path instead of safe status diagnostics, got=%q", out)
	}
	if !strings.Contains(out, "exec_command") || !strings.Contains(out, "web_search") {
		t.Fatalf("expected tool names in fallback summary, got=%q", out)
	}
	if strings.Contains(out, "stdout/stderr/error") {
		t.Fatalf("expected fallback without hidden-fields notice, got=%q", out)
	}
	if strings.Contains(out, "secret") {
		t.Fatalf("expected raw tool output redacted in fallback, got=%q", out)
	}
}

func TestFormatProcessBlock_HidesSensitiveToolResultOutput(t *testing.T) {
	summary := []map[string]interface{}{
		{
			"name":   "exec",
			"args":   `{"command":"echo secret"}`,
			"result": `{"exit_code":1,"error":"password=abc123","stdout":"token=xyz","duration_ms":12}`,
		},
	}
	got := formatProcessBlock(summary)
	if strings.Contains(got, "password=abc123") || strings.Contains(got, "token=xyz") {
		t.Fatalf("expected process block to mask sensitive result text, got=%q", got)
	}
	if !strings.Contains(got, "password=[REDACTED]") {
		t.Fatalf("expected process block to include masked error details, got=%q", got)
	}
	if !strings.Contains(got, "token=[REDACTED]") {
		t.Fatalf("expected process block to include masked stdout text, got=%q", got)
	}
}

func TestPseudoToolCallModelSwitchThreshold(t *testing.T) {
	if shouldSwitchModelAfterPseudoToolCall(pseudoToolCallModelSwitchThreshold - 1) {
		t.Fatal("expected below-threshold pseudo count not to switch model")
	}
	if !shouldSwitchModelAfterPseudoToolCall(pseudoToolCallModelSwitchThreshold) {
		t.Fatal("expected threshold pseudo count to switch model")
	}
}

func TestSelectPseudoToolCallFallbackModel(t *testing.T) {
	if got := selectPseudoToolCallFallbackModel("auto", nil); got != "" {
		t.Fatalf("expected auto model not to fallback, got %q", got)
	}

	if got := selectPseudoToolCallFallbackModel("gpt-5.3-codex-spark", nil); got != "gpt-5.3-codex" {
		t.Fatalf("expected spark fallback model, got %q", got)
	}

	models := []string{"gpt-5.3-codex-spark", "gpt-5.3-codex"}
	if got := selectPseudoToolCallFallbackModel("gpt-5.3-codex-spark", models); got != "gpt-5.3-codex" {
		t.Fatalf("expected fallback to available base model, got %q", got)
	}

	models = []string{"gpt-5.3-codex-spark"}
	if got := selectPseudoToolCallFallbackModel("gpt-5.3-codex-spark", models); got != "" {
		t.Fatalf("expected no fallback when candidate not in available model list, got %q", got)
	}

	models = []string{"qwen2.5-coder-32b", "qwen2.5-coder-14b", "claude-3-5-sonnet"}
	if got := selectPseudoToolCallFallbackModel("qwen2.5-coder-32b-preview", models); got != "qwen2.5-coder-32b" {
		t.Fatalf("expected closest-family fallback model, got %q", got)
	}

	if got := selectPseudoToolCallFallbackModel("codex", nil); got != "" {
		t.Fatalf("expected empty fallback for model without suffix segment, got %q", got)
	}
}

func TestChoosePseudoToolCallPrimaryToolIndex(t *testing.T) {
	tools := []llm.Tool{
		{Name: "ask"},
		{Name: "web_query"},
		{Name: "exec"},
	}
	if got := choosePseudoToolCallPrimaryToolIndex(tools, false); got != 2 {
		t.Fatalf("expected exec to be preferred, got index=%d", got)
	}

	tools = []llm.Tool{
		{Name: "ask"},
		{Name: "file_read"},
	}
	if got := choosePseudoToolCallPrimaryToolIndex(tools, false); got != 1 {
		t.Fatalf("expected non-ask tool fallback, got index=%d", got)
	}

	tools = []llm.Tool{
		{Name: "ask"},
		{Name: "web_search"},
		{Name: "web_query"},
	}
	if got := choosePseudoToolCallPrimaryToolIndex(tools, false); got != 2 {
		t.Fatalf("expected canonical web_query to be preferred over legacy web_search, got index=%d", got)
	}

	tools = []llm.Tool{
		{Name: "exec"},
		{Name: "reminder"},
	}
	if got := choosePseudoToolCallPrimaryToolIndex(tools, true); got != 1 {
		t.Fatalf("expected reminder to be preferred when reminder intent is detected, got index=%d", got)
	}
}

func TestBuildReducedContinuationRecoveryTools_DefaultPriorityPrefersWebQuery(t *testing.T) {
	tools := []llm.Tool{
		{Name: "web_search", Description: "Legacy search"},
		{Name: "web_query", Description: "Canonical web"},
		{Name: "read", Description: "Read files"},
		{Name: "browser", Description: "Browser"},
	}

	reduced := buildReducedContinuationRecoveryTools(tools, nil)
	if len(reduced) == 0 {
		t.Fatal("expected reduced toolset")
	}
	if got := reduced[0].Name; got != "web_query" {
		t.Fatalf("expected web_query to lead reduced continuation toolset, got=%q", got)
	}
}

func TestShouldPreferReminderToolForRetry(t *testing.T) {
	tools := []llm.Tool{
		{Name: "exec"},
		{Name: "reminder"},
	}
	messages := []llm.Message{
		{Role: llm.RoleUser, Content: "提醒我10秒钟以后喝水"},
	}
	if !shouldPreferReminderToolForRetry(messages, tools) {
		t.Fatal("expected reminder preference for reminder intent")
	}

	messages = []llm.Message{
		{Role: llm.RoleUser, Content: "帮我看一下这个目录里的文件"},
	}
	if shouldPreferReminderToolForRetry(messages, tools) {
		t.Fatal("expected no reminder preference for non-reminder intent")
	}

	if shouldPreferReminderToolForRetry([]llm.Message{{Role: llm.RoleUser, Content: "提醒我喝水"}}, []llm.Tool{{Name: "exec"}}) {
		t.Fatal("expected no reminder preference when reminder tool is unavailable")
	}
}

func TestApplyReminderToolPreference(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "reminder"},
		{Name: "notifications"},
	}

	filtered := applyReminderToolPreference(defs, "提醒我10秒后喝水")
	if len(filtered) != 1 || filtered[0].Name != "reminder" {
		t.Fatalf("expected reminder-only toolset for reminder intent, got=%v", toolNames(filtered))
	}

	kept := applyReminderToolPreference(defs, "帮我同步到系统提醒事项")
	if len(kept) != len(defs) {
		t.Fatalf("expected full toolset for explicit system reminder target, got=%v", toolNames(kept))
	}

	unchanged := applyReminderToolPreference(defs, "帮我查一下今天的新闻")
	if len(unchanged) != len(defs) {
		t.Fatalf("expected non-reminder query not to be filtered, got=%v", toolNames(unchanged))
	}

	noReminderDefs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "notifications"},
	}
	noFilter := applyReminderToolPreference(noReminderDefs, "提醒我十分钟后站起来")
	if len(noFilter) != len(noReminderDefs) {
		t.Fatalf("expected no filtering when built-in reminder is unavailable, got=%v", toolNames(noFilter))
	}
}

func TestApplyWebSearchPreference_DoesNotFilterCanonicalWebQueryCompatFamily(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "web_search"},
		{Name: "web_fetch"},
		{Name: "browser"},
		{Name: "read"},
	}

	disabled := false
	filtered := applyWebSearchPreference(defs, &disabled)
	if got := toolNames(filtered); strings.Join(got, ",") != "web_query,web_search,web_fetch,browser,read" {
		t.Fatalf("expected web tool family to stay exposed under progressive tool exposure, got=%v", got)
	}
}

func TestApplyResearchToolPreference(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "research_run"},
		{Name: "research_status"},
		{Name: "browser"},
	}

	filtered := applyResearchToolPreference(defs, "请做一份最新 AI 模型的研究报告，并附来源引用")
	if got := toolNames(filtered); strings.Join(got, ",") != "web_query,research_run,research_status,browser" {
		t.Fatalf("expected research tools + browser, got=%v", got)
	}
}

func TestApplyResearchToolPreference_KeepsFileToolsForReportOutput(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "research_run"},
		{Name: "research_status"},
		{Name: "browser"},
		{Name: "read"},
		{Name: "write"},
		{Name: "ls"},
		{Name: "find"},
	}

	filtered := applyResearchToolPreference(defs, "Create a competitive market report and save it to market_research.md with sources.")
	if got := toolNames(filtered); strings.Join(got, ",") != "web_query,research_run,research_status,browser,read,write,ls,find" {
		t.Fatalf("expected research tools plus file output tools, got=%v", got)
	}
}

func TestApplyResearchToolPreference_UsesFastArtifactWorkflowForFileReport(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "research_run"},
		{Name: "research_status"},
		{Name: "browser"},
		{Name: "read"},
		{Name: "write"},
		{Name: "ls"},
		{Name: "find"},
	}

	filtered := applyResearchToolPreference(defs, "Create a competitive market report and save it to market_research.md. Use web search if available to gather current information.")
	if got := toolNames(filtered); strings.Join(got, ",") != "web_query,browser,read,write,ls,find" {
		t.Fatalf("expected fast artifact workflow without research_run, got=%v", got)
	}
}

func TestApplyWritingToolPreference(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "research_run"},
		{Name: "analyze"},
		{Name: "email"},
	}

	filtered := applyWritingToolPreference(defs, "把这段话改写得更正式一些")
	if len(filtered) != 0 {
		t.Fatalf("expected pure writing intent to suppress tools, got=%v", toolNames(filtered))
	}
}

func TestPreferWorkspaceFileWorkflowTools_UsesMinimalStructuredArtifactWorkflow(t *testing.T) {
	allDefs := []tools.ToolDefinition{
		{Name: "file_read"},
		{Name: "file_write"},
		{Name: "file_delete"},
		{Name: "edit"},
		{Name: "ls"},
		{Name: "find"},
		{Name: "grep"},
		{Name: "convert"},
		{Name: "pdf"},
		{Name: "image"},
		{Name: "calendar"},
	}

	filtered := preferWorkspaceFileWorkflowTools(
		"I have a report in openclaw_report.pdf in my workspace. Extract the answers and write them one answer per line to answer.txt.",
		allDefs,
		[]tools.ToolDefinition{{Name: "calendar"}},
	)
	if got := toolNames(filtered); strings.Join(got, ",") != "file_read,file_write,ls,find,convert,pdf" {
		t.Fatalf("expected structured artifact workflow to keep only minimal local tools, got=%v", got)
	}
}

func TestPreferWorkspaceFileWorkflowTools_StructuredSummaryWorkflowIsNotPDFSpecific(t *testing.T) {
	allDefs := []tools.ToolDefinition{
		{Name: "file_read"},
		{Name: "file_write"},
		{Name: "file_delete"},
		{Name: "edit"},
		{Name: "ls"},
		{Name: "find"},
		{Name: "grep"},
		{Name: "convert"},
		{Name: "pdf"},
		{Name: "image"},
		{Name: "calendar"},
	}

	filtered := preferWorkspaceFileWorkflowTools(
		"Read summary_source.txt from my workspace and write a concise three-paragraph summary to summary_output.txt.",
		allDefs,
		[]tools.ToolDefinition{{Name: "calendar"}},
	)
	if got := toolNames(filtered); strings.Join(got, ",") != "file_read,file_write,ls,find,convert" {
		t.Fatalf("expected non-PDF structured artifact workflow to keep compact local tools, got=%v", got)
	}
}

func TestPreferWorkspaceFileWorkflowTools_UsesCompactWorkflowForExplicitMemoryFilePrompts(t *testing.T) {
	allDefs := []tools.ToolDefinition{
		{Name: "memory"},
		{Name: "file_read"},
		{Name: "file_write"},
		{Name: "edit"},
		{Name: "ls"},
		{Name: "find"},
		{Name: "web_query"},
	}

	filtered := preferWorkspaceFileWorkflowTools(
		"I previously saved some personal information in a file called `memory/MEMORY.md`. Please read that file and answer these questions.",
		allDefs,
		[]tools.ToolDefinition{{Name: "memory"}},
	)
	if got := toolNames(filtered); strings.Join(got, ",") != "file_read,file_write,edit,ls,find" {
		t.Fatalf("expected explicit memory-file workflow to keep compact local tools and drop memory/web detours, got=%v", got)
	}
}

func TestExtractRequestedArtifactWriteTarget_IgnoresExplicitMemoryRecallSource(t *testing.T) {
	prompt := "I previously saved some personal information in a file called `memory/MEMORY.md`. Please read that file and answer these questions based on what you find in the file."
	if got := extractRequestedArtifactWriteTarget(prompt); got != "" {
		t.Fatalf("expected explicit memory recall to avoid treating source file as write target, got=%q", got)
	}
}

func TestExtractRequestedArtifactWriteTarget_PrefersExplicitOutputPathInMultiFilePrompt(t *testing.T) {
	prompt := "I have a report in `openclaw_report.pdf` in my workspace. Extract the answers and write them one per line to `answer.txt`."
	if got := extractRequestedArtifactWriteTarget(prompt); got != "answer.txt" {
		t.Fatalf("write target = %q, want answer.txt", got)
	}
}

func TestExtractRequestedArtifactWriteTarget_IgnoresSourcePathMentionedAsWorkspaceAlias(t *testing.T) {
	prompt := "I have a research report about OpenClaw agent use cases in my workspace as `openclaw_report.pdf`. I need you to extract several pieces of information from it and write them to `answer.txt`."
	if got := extractRequestedArtifactWriteTarget(prompt); got != "answer.txt" {
		t.Fatalf("write target = %q, want answer.txt", got)
	}
}

func TestExtractRequestedArtifactWriteTarget_PrefersExplicitMemoryStoreTargetInMultiFilePrompt(t *testing.T) {
	prompt := "Use `memory/MEMORY.md` as the source of truth and save the cleaned summary to `memory/project_summary.md` for future recall."
	if got := extractRequestedArtifactWriteTarget(prompt); got != "memory/project_summary.md" {
		t.Fatalf("write target = %q, want memory/project_summary.md", got)
	}
}

func TestExtractRequestedArtifactWriteTarget_PrefersConvertedNativeArtifactOverIntermediateMarkdown(t *testing.T) {
	prompt := "Read findings.md, write the polished report to `report.md`, then convert it to `report.docx`."
	if got := extractRequestedArtifactWriteTarget(prompt); got != "report.docx" {
		t.Fatalf("write target = %q, want report.docx", got)
	}
}

func TestExtractRequestedArtifactWriteTarget_FailsClosedForAmbiguousMultiFilePrompt(t *testing.T) {
	prompt := "Compare `draft_v1.md` with `draft_v2.md` and tell me which one is more concise."
	if got := extractRequestedArtifactWriteTarget(prompt); got != "" {
		t.Fatalf("expected ambiguous multi-file prompt to avoid inferred write target, got=%q", got)
	}
}

func TestBuildPostWorkspaceArtifactWriteRetryNudge_SkipsExplicitMemoryRecall(t *testing.T) {
	prompt := "I previously saved some personal information in a file called `memory/MEMORY.md`. Please read that file and answer these questions based on what you find in the file."
	if nudge := buildPostWorkspaceArtifactWriteRetryNudge(prompt); nudge != "" {
		t.Fatalf("expected no write-retry nudge for explicit memory recall, got=%q", nudge)
	}
}

func TestBuildPostWorkspaceArtifactContinuationNudge_SkipsAmbiguousMultiFilePrompt(t *testing.T) {
	prompt := "Compare `draft_v1.md` with `draft_v2.md` and tell me which one is more concise."
	nudge := buildPostWorkspaceArtifactContinuationNudge(prompt, []llm.ToolCall{
		{ID: "call-1", Name: "file_read"},
		{ID: "call-2", Name: "file_read"},
	}, []llm.Message{
		{Role: llm.RoleTool, ToolCallID: "call-1", Content: `{"path":"draft_v1.md","content":"Version one"}`},
		{Role: llm.RoleTool, ToolCallID: "call-2", Content: `{"path":"draft_v2.md","content":"Version two"}`},
	})

	if nudge != "" {
		t.Fatalf("expected ambiguous multi-file prompt not to trigger write continuation nudge, got=%q", nudge)
	}
}

func TestBuildPostWriteCompletionNudge_SkipsAmbiguousMultiFilePrompt(t *testing.T) {
	prompt := "Compare `draft_v1.md` with `draft_v2.md` and tell me which one is more concise."
	nudge := buildPostWriteCompletionNudge(prompt, []llm.ToolCall{
		{ID: "call-1", Name: "file_write", Arguments: `{"path":"draft_v2.md","content":"updated"}`},
	}, []llm.Message{
		{Role: llm.RoleTool, ToolCallID: "call-1", Content: `{"success":true,"path":"draft_v2.md"}`},
	})

	if nudge != "" {
		t.Fatalf("expected ambiguous multi-file prompt not to stabilize a guessed write target, got=%q", nudge)
	}
}

func TestApplyEmailAndCalendarToolPreference(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "email"},
		{Name: "calendar"},
	}

	emailFiltered := applyEmailToolPreference(defs, "帮我归档收件箱里来自 Alice 的未读邮件")
	if got := toolNames(emailFiltered); strings.Join(got, ",") != "email" {
		t.Fatalf("expected email-only toolset, got=%v", got)
	}

	calendarFiltered := applyCalendarToolPreference(defs, "帮我看一下今天的日程安排")
	if got := toolNames(calendarFiltered); strings.Join(got, ",") != "calendar" {
		t.Fatalf("expected calendar-only toolset, got=%v", got)
	}

	workspaceEmailTask := applyEmailToolPreference(defs, "The emails have been provided to you in the inbox/ folder in your workspace. Read all 13 emails and create a triage report.")
	if len(workspaceEmailTask) != len(defs) {
		t.Fatalf("expected workspace email file task to keep full toolset, got=%v", toolNames(workspaceEmailTask))
	}

	workspaceCalendarTask := applyCalendarToolPreference(defs, "Review all files in the research/ folder and write a daily summary to daily_briefing.md.")
	if len(workspaceCalendarTask) != len(defs) {
		t.Fatalf("expected workspace file task to keep full toolset, got=%v", toolNames(workspaceCalendarTask))
	}
}

func TestCompiledIntentMatchers_PreserveReminderEmailCalendarAndWritingRouting(t *testing.T) {
	t.Run("reminder", func(t *testing.T) {
		if !isReminderIntentMessage("明天下午3点提醒我喝水") {
			t.Fatal("expected reminder intent to be detected")
		}
	})

	t.Run("email", func(t *testing.T) {
		if !isEmailIntentMessage("Archive unread mail from Alice and label it important.") {
			t.Fatal("expected email intent to be detected")
		}
	})

	t.Run("calendar", func(t *testing.T) {
		if !isCalendarIntentMessage("Do I have any meetings tomorrow afternoon?") {
			t.Fatal("expected calendar intent to be detected")
		}
	})

	t.Run("pure writing", func(t *testing.T) {
		if !isPureWritingIntentMessage("Polish this paragraph to sound more formal and concise.") {
			t.Fatal("expected pure writing intent to be detected")
		}
	})

	t.Run("pure writing blocked by research cues", func(t *testing.T) {
		if isPureWritingIntentMessage("Polish this paragraph, then add the latest sources you can find online.") {
			t.Fatal("expected research/web cues to keep prompt out of pure writing route")
		}
	})
}

func TestIsCalendarIntentMessage_DoesNotMisclassifyConferenceArtifact(t *testing.T) {
	prompt := "Find 5 upcoming tech conferences and create events.md with name, date, location, and website for each."
	if isCalendarIntentMessage(prompt) {
		t.Fatalf("expected conference artifact prompt not to be treated as calendar intent")
	}
}

func TestApplyResearchToolPreference_UsesUnifiedWebQueryForArtifactReport(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "web_query"},
		{Name: "browser"},
		{Name: "write"},
		{Name: "read"},
		{Name: "edit"},
		{Name: "ls"},
		{Name: "find"},
		{Name: "calendar"},
	}

	filtered := applyResearchToolPreference(defs, "Create a competitive market report and save it to market_research.md with sources.")
	if got := toolNames(filtered); strings.Join(got, ",") != "web_query,browser,write,read,edit,ls,find" {
		t.Fatalf("expected unified web_query tool to be preserved for artifact report, got=%v", got)
	}
}

func TestApplyImageToolPreference_PrefersNativeImageTool(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "generate_image"},
		{Name: "ocr"},
		{Name: "image"},
		{Name: "image_generation"},
		{Name: "read"},
		{Name: "write"},
		{Name: "file_delete"},
		{Name: "edit"},
		{Name: "ls"},
		{Name: "find"},
	}

	filtered := applyImageToolPreference(defs, `Generate an image of a friendly robot sitting in a cozy coffee shop, reading a book. Save it as "robot_cafe.png" in the current directory.`)
	if got := toolNames(filtered); strings.Join(got, ",") != "generate_image,read,write,edit,ls,find" {
		t.Fatalf("expected image generation prompt to keep generate_image plus local file workflow, got=%v", got)
	}
}

func TestExtractRequestedArtifactPath_FindsImageArtifact(t *testing.T) {
	got := extractRequestedArtifactPath(`Generate an image of a friendly robot sitting in a cozy coffee shop, reading a book. Save it as "robot_cafe.png" in the current directory.`)
	if got != "robot_cafe.png" {
		t.Fatalf("artifact path = %q, want robot_cafe.png", got)
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForImageArtifact(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint(`Generate an image of a friendly robot sitting in a cozy coffee shop, reading a book. Save it as "robot_cafe.png" in the current directory.`)
	if !containsSubstring(hint, "`path`") {
		t.Fatalf("expected image hint to mention path parameter, got=%q", hint)
	}
	if !containsSubstring(hint, "robot_cafe.png") {
		t.Fatalf("expected image hint to mention target filename, got=%q", hint)
	}
}

func TestIsImageGenerationIntentMessage_UsesSharedIRHeuristics(t *testing.T) {
	t.Run("requires standalone art cue", func(t *testing.T) {
		if isImageGenerationIntentMessage("Start with the findings and generate a timing report.") {
			t.Error("start should not count as an art cue")
		}
		if !isImageGenerationIntentMessage("Generate abstract art with a blue background.") {
			t.Error("standalone art should still count as an image cue")
		}
	})

	t.Run("accepts explicit image request", func(t *testing.T) {
		if !isImageGenerationIntentMessage("Generate an image of a calm lakeside cabin at sunrise.") {
			t.Fatal("expected explicit image request to be detected")
		}
	})

	t.Run("accepts image artifact fallback without image noun", func(t *testing.T) {
		msg := `Draw a friendly robot reading a book and save it as "robot_reader.png".`
		if !isImageGenerationIntentMessage(msg) {
			t.Fatal("expected image artifact fallback to detect draw/save-as-png request")
		}
	})

	t.Run("suppresses keyword density meta discussion", func(t *testing.T) {
		msg := "IR匹配关键词的时候，也需要考虑关键词命中的密度吧，比如在一大段文本内部出现了生成图片可能就不是这个意图"
		if isImageGenerationIntentMessage(msg) {
			t.Fatal("expected meta discussion about keyword density to stay out of image intent route")
		}
	})

	t.Run("keeps image edit wording available", func(t *testing.T) {
		if !isImageGenerationIntentMessage("Edit this image to remove the background and clean up the edges.") {
			t.Fatal("expected direct image edit wording to keep image intent route available")
		}
	})
}

func TestApplyImageToolPreference_DoesNotTriggerOnMetaDiscussion(t *testing.T) {
	defs := []tools.ToolDefinition{
		{Name: "image"},
		{Name: "read"},
		{Name: "write"},
		{Name: "web_query"},
	}

	msg := "IR匹配关键词的时候，也需要考虑关键词命中的密度吧，比如在一大段文本内部出现了生成图片可能就不是这个意图"
	filtered := applyImageToolPreference(defs, msg)
	if got := toolNames(filtered); strings.Join(got, ",") != "image,read,write,web_query" {
		t.Fatalf("expected meta discussion to keep original tool set, got=%v", got)
	}
}

func TestCollectSuccessfulWriteTargets_IncludesSavedImageArtifactFromLegacyAlias(t *testing.T) {
	targets := collectSuccessfulWriteTargets([]llm.ToolCall{
		{ID: "call-1", Name: "generateImage"},
	}, []llm.Message{
		{
			Role:       llm.RoleTool,
			ToolCallID: "call-1",
			Content:    `{"status":"succeeded","message":"saved generated image to robot_cafe.png","request":{"path":"robot_cafe.png"},"outputs":[{"url":"/api/media/generated/images/robot_cafe.png"}]}`,
		},
	})

	if len(targets) != 1 || targets[0] != "robot_cafe.png" {
		t.Fatalf("expected saved image artifact target, got=%v", targets)
	}
}

func TestBuildSuccessfulImageArtifactCompletion(t *testing.T) {
	completion := buildSuccessfulImageArtifactCompletion(
		`Generate an image of a friendly robot sitting in a cozy coffee shop, reading a book. Save it as "robot_cafe.png" in the current directory.`,
		[]llm.ToolCall{{ID: "call-1", Name: "generate_image"}},
		[]llm.Message{{
			Role:       llm.RoleTool,
			ToolCallID: "call-1",
			Content:    `{"status":"succeeded","message":"saved generated image to robot_cafe.png","request":{"path":"robot_cafe.png"},"outputs":[{"url":"/api/media/generated/images/robot_cafe.png"}]}`,
		}},
	)

	if !strings.Contains(completion, "robot_cafe.png") {
		t.Fatalf("expected deterministic image completion to mention saved path, got=%q", completion)
	}
}

func TestBuildSuccessfulArtifactCompletion_ForWorkspaceSummaryWrite(t *testing.T) {
	completion := buildSuccessfulArtifactCompletion(
		"Review all files in the research/ folder and write a comprehensive daily summary to daily_briefing.md.",
		[]llm.ToolCall{{ID: "call-1", Name: "file_write"}},
		[]llm.Message{{
			Role:       llm.RoleTool,
			ToolCallID: "call-1",
			Content:    `{"append":false,"path":"daily_briefing.md","size":2168,"success":true}`,
		}},
	)

	if !strings.Contains(completion, "daily_briefing.md") {
		t.Fatalf("expected deterministic artifact completion to mention saved path, got=%q", completion)
	}
}

func TestBuildSuccessfulArtifactCompletion_SkipsCodingWrite(t *testing.T) {
	completion := buildSuccessfulArtifactCompletion(
		"In this workspace, update main.go and then run the test suite to fix the failing build.",
		[]llm.ToolCall{{ID: "call-1", Name: "file_write"}},
		[]llm.Message{{
			Role:       llm.RoleTool,
			ToolCallID: "call-1",
			Content:    `{"append":false,"path":"main.go","size":128,"success":true}`,
		}},
	)

	if completion != "" {
		t.Fatalf("expected no deterministic artifact completion for coding flow, got=%q", completion)
	}
}

func TestBuildPostWorkspaceArtifactContinuationTools_PrioritizesWritingAfterReads(t *testing.T) {
	reduced := buildPostWorkspaceArtifactContinuationTools([]llm.Tool{
		{Name: "file_write"},
		{Name: "file_read"},
		{Name: "file_delete"},
		{Name: "edit"},
		{Name: "ls"},
		{Name: "find"},
		{Name: "grep"},
		{Name: "pdf"},
	}, "Review all files in the emails/ folder and write a summary to alpha_summary.md.", []llm.ToolCall{
		{ID: "call-1", Name: "file_read"},
	}, []llm.Message{
		{Role: llm.RoleTool, ToolCallID: "call-1", Content: `{"content":"Project Alpha uses PostgreSQL, FastAPI, React, and Kafka."}`},
	})

	if len(reduced) == 0 || !containsLLMToolName(reduced, "file_write") {
		t.Fatalf("expected continuation tools to preserve file_write, got=%v", reduced)
	}
	if containsLLMToolName(reduced, "ls") || containsLLMToolName(reduced, "find") {
		t.Fatalf("expected continuation tools to de-prioritize fresh discovery after successful reads, got=%v", reduced)
	}
}

func TestBuildPostWorkspaceArtifactContinuationTools_PreservesGenericWriteWorkflowAfterContentEvidence(t *testing.T) {
	reduced := buildPostWorkspaceArtifactContinuationTools([]llm.Tool{
		{Name: "file_write"},
		{Name: "edit"},
		{Name: "write_begin"},
		{Name: "write_chunk"},
		{Name: "write_commit"},
		{Name: "pdf"},
		{Name: "file_read"},
	}, "I have a research report about OpenClaw agent use cases in my workspace as `openclaw_report.pdf`. Extract several answers from it and write them one answer per line to `answer.txt`.", []llm.ToolCall{
		{ID: "call-1", Name: "pdf"},
	}, []llm.Message{
		{Role: llm.RoleTool, ToolCallID: "call-1", Content: `{"path":"openclaw_report.pdf","raw_text":"The public registry had 5,705 skills and 2,999 after filtering."}`},
	})

	if len(reduced) == 0 || !containsLLMToolName(reduced, "file_write") {
		t.Fatalf("expected continuation tools to preserve file_write, got=%v", reduced)
	}
	for _, required := range []string{"write_begin", "write_chunk", "write_commit"} {
		if !containsLLMToolName(reduced, required) {
			t.Fatalf("expected continuation tools to preserve chunked write path %s, got=%v", required, reduced)
		}
	}
	if containsLLMToolName(reduced, "file_delete") || containsLLMToolName(reduced, "pdf") || containsLLMToolName(reduced, "file_read") {
		t.Fatalf("expected continuation tools to stay focused on finishing the write once evidence exists, got=%v", reduced)
	}
}

func TestBuildPostWorkspaceArtifactContinuationNudgeFromHistory_WaitsForRequestedTargetWrite(t *testing.T) {
	prompt := "Read config.json, extract the API endpoint, create a Python script to call it, and document the process in NOTES.md."
	nudge := buildPostWorkspaceArtifactContinuationNudgeFromHistory(
		prompt,
		[]llm.ToolCall{
			{ID: "call-2", Name: "file_write", Arguments: `{"path":"call_api.py","content":"print('ok')"}`},
		},
		[]llm.Message{
			{Role: llm.RoleTool, ToolCallID: "call-2", Content: `{"success":true,"path":"call_api.py"}`},
		},
		[]llm.ToolCall{
			{ID: "call-1", Name: "file_read", Arguments: `{"path":"config.json"}`},
		},
		[]llm.Message{
			{Role: llm.RoleTool, ToolCallID: "call-1", Content: `{"content":"{\"api\":{\"endpoint\":\"https://api.example.com/v2/data\"}}","path":"config.json"}`},
		},
	)

	if !strings.Contains(nudge, "NOTES.md") || !strings.Contains(strings.ToLower(nudge), "save") {
		t.Fatalf("expected continuation nudge to keep pushing explicit target write after non-target file write, got=%q", nudge)
	}
}

func TestBuildPostWriteCompletionNudge_DoesNotStabilizeWrongWriteTarget(t *testing.T) {
	prompt := "Read config.json, extract the API endpoint, create a Python script to call it, and document the process in NOTES.md."
	nudge := buildPostWriteCompletionNudge(prompt, []llm.ToolCall{
		{ID: "call-1", Name: "file_write", Arguments: `{"path":"call_api.py","content":"print('ok')"}`},
	}, []llm.Message{
		{Role: llm.RoleTool, ToolCallID: "call-1", Content: `{"success":true,"path":"call_api.py"}`},
	})

	if nudge != "" {
		t.Fatalf("expected write-completion nudge to stay quiet until NOTES.md is written, got=%q", nudge)
	}
}

func TestBuildPostWorkspaceArtifactContinuationToolsFromHistory_PreservesWriteWhenOnlyNonTargetFileExists(t *testing.T) {
	reduced := buildPostWorkspaceArtifactContinuationToolsFromHistory([]llm.Tool{
		{Name: "file_write"},
		{Name: "file_read"},
		{Name: "edit"},
		{Name: "ls"},
		{Name: "find"},
		{Name: "grep"},
	}, "Read config.json, extract the API endpoint, create a Python script to call it, and document the process in NOTES.md.",
		[]llm.ToolCall{
			{ID: "call-2", Name: "file_write", Arguments: `{"path":"call_api.py","content":"print('ok')"}`},
		},
		[]llm.Message{
			{Role: llm.RoleTool, ToolCallID: "call-2", Content: `{"success":true,"path":"call_api.py"}`},
		},
		[]llm.ToolCall{
			{ID: "call-1", Name: "file_read", Arguments: `{"path":"config.json"}`},
		},
		[]llm.Message{
			{Role: llm.RoleTool, ToolCallID: "call-1", Content: `{"content":"{\"api\":{\"endpoint\":\"https://api.example.com/v2/data\"}}","path":"config.json"}`},
		},
	)

	if !containsLLMToolName(reduced, "file_write") {
		t.Fatalf("expected continuation tools to preserve file_write until NOTES.md is written, got=%v", reduced)
	}
}

func TestBuildToolLoopArtifactRecoveryNudge_ForRepeatedFileRead(t *testing.T) {
	nudge := buildToolLoopArtifactRecoveryNudge(
		"I have a report in openclaw_report.pdf in my workspace. Extract the answers and write them one per line to answer.txt.",
		tools.ToolLoopReasonPollingNoProgress,
		"file_read:path=openclaw_report.pdf",
	)
	if !strings.Contains(nudge, "answer.txt") || !strings.Contains(strings.ToLower(nudge), "write") {
		t.Fatalf("expected repeated file-read loop to force artifact write recovery, got=%q", nudge)
	}
}

func TestBuildToolLoopArtifactRecoveryTools_ForRepeatedFileRead(t *testing.T) {
	reduced := buildToolLoopArtifactRecoveryTools([]llm.Tool{
		{Name: "web_query"},
		{Name: "file_read"},
		{Name: "file_write"},
		{Name: "file_delete"},
		{Name: "edit"},
		{Name: "find"},
		{Name: "ls"},
	}, "I have a report in openclaw_report.pdf in my workspace. Extract the answers and write them one per line to answer.txt.", "file_read:path=openclaw_report.pdf")

	if !containsLLMToolName(reduced, "file_write") {
		t.Fatalf("expected repeated file-read loop to preserve file_write, got=%v", reduced)
	}
	if containsLLMToolName(reduced, "file_delete") {
		t.Fatalf("expected repeated file-read loop recovery to drop file_delete in write-only mode, got=%v", reduced)
	}
	if containsLLMToolName(reduced, "file_read") || containsLLMToolName(reduced, "find") || containsLLMToolName(reduced, "ls") {
		t.Fatalf("expected repeated file-read loop recovery to force write-only workflow, got=%v", reduced)
	}
	if containsLLMToolName(reduced, "web_query") {
		t.Fatalf("expected repeated file-read loop recovery to drop web_query, got=%v", reduced)
	}
}

func TestLimitToolCallsForRound_BatchesDistinctFileReads(t *testing.T) {
	limited, truncated := limitToolCallsForRound([]llm.ToolCall{
		{ID: "call-1", Name: "file_read", Arguments: `{"path":"emails/1.txt"}`},
		{ID: "call-2", Name: "file_read", Arguments: `{"path":"emails/2.txt"}`},
		{ID: "call-3", Name: "file_read", Arguments: `{"path":"emails/3.txt"}`},
		{ID: "call-4", Name: "file_read", Arguments: `{"path":"emails/4.txt"}`},
		{ID: "call-5", Name: "file_read", Arguments: `{"path":"emails/5.txt"}`},
	})

	if !truncated {
		t.Fatal("expected batched file reads to report truncation when capped")
	}
	if len(limited) != maxBatchFileReadCallsPerRound {
		t.Fatalf("expected %d batched file reads, got %d", maxBatchFileReadCallsPerRound, len(limited))
	}
	if limited[0].ID != "call-1" || limited[3].ID != "call-4" {
		t.Fatalf("expected first four file reads to be preserved, got=%v", limited)
	}
}

func TestLimitToolCallsForRound_AllEmailSweepUsesExpandedBatchLimit(t *testing.T) {
	limited, truncated := limitToolCallsForRound([]llm.ToolCall{
		{ID: "call-1", Name: "file_read", Arguments: `{"path":"inbox/email_01.txt"}`},
		{ID: "call-2", Name: "file_read", Arguments: `{"path":"inbox/email_02.txt"}`},
		{ID: "call-3", Name: "file_read", Arguments: `{"path":"inbox/email_03.txt"}`},
		{ID: "call-4", Name: "file_read", Arguments: `{"path":"inbox/email_04.txt"}`},
		{ID: "call-5", Name: "file_read", Arguments: `{"path":"inbox/email_05.txt"}`},
		{ID: "call-6", Name: "file_read", Arguments: `{"path":"inbox/email_06.txt"}`},
		{ID: "call-7", Name: "file_read", Arguments: `{"path":"inbox/email_07.txt"}`},
		{ID: "call-8", Name: "file_read", Arguments: `{"path":"inbox/email_08.txt"}`},
	}, "Read all 13 emails in the inbox/ folder and save the triage report to triage_report.md.")

	if truncated {
		t.Fatalf("expected full email sweep to keep all reads in one round, got=%v", limited)
	}
	if len(limited) != 8 {
		t.Fatalf("expected 8 batched file reads, got %d", len(limited))
	}
}

func TestLimitToolCallsForRound_BatchesArtifactReadThenWrite(t *testing.T) {
	limited, truncated := limitToolCallsForRound([]llm.ToolCall{
		{ID: "call-1", Name: "file_read", Arguments: `{"path":"emails/1.txt"}`},
		{ID: "call-2", Name: "file_write", Arguments: `{"path":"alpha_summary.md","content":"hi"}`},
	})

	if truncated {
		t.Fatal("expected local artifact read/write workflow to remain batched")
	}
	if len(limited) != 2 || limited[0].ID != "call-1" || limited[1].ID != "call-2" {
		t.Fatalf("expected read/write workflow to remain intact, got=%v", limited)
	}
}

func TestLimitToolCallsForRound_DedupesRepeatedPDFReadsBeforeWrite(t *testing.T) {
	limited, truncated := limitToolCallsForRound([]llm.ToolCall{
		{ID: "call-1", Name: "pdf", Arguments: `{"action":"read","path":"openclaw_report.pdf"}`},
		{ID: "call-2", Name: "pdf", Arguments: `{"action":"read","path":"openclaw_report.pdf","pages":[4,5,6,7,8,9,10,11]}`},
		{ID: "call-3", Name: "file_write", Arguments: `{"path":"answer.txt","content":"..."}`},
	})

	if !truncated {
		t.Fatal("expected repeated same-source PDF reads to be compacted before write")
	}
	if len(limited) != 2 {
		t.Fatalf("expected compacted read/write workflow, got=%v", limited)
	}
	if limited[0].ID != "call-1" || limited[1].ID != "call-3" {
		t.Fatalf("expected full-source PDF read to win over narrower reread, got=%v", limited)
	}
}

func TestLimitToolCallsForRound_PrefersBroaderPDFReadWhenItAppearsLater(t *testing.T) {
	limited, truncated := limitToolCallsForRound([]llm.ToolCall{
		{ID: "call-1", Name: "pdf", Arguments: `{"action":"read","path":"openclaw_report.pdf","pages":[4,5]}`},
		{ID: "call-2", Name: "pdf", Arguments: `{"action":"read","path":"openclaw_report.pdf"}`},
		{ID: "call-3", Name: "file_write", Arguments: `{"path":"answer.txt","content":"..."}`},
	})

	if !truncated {
		t.Fatal("expected repeated same-source PDF reads to be compacted before write")
	}
	if len(limited) != 2 {
		t.Fatalf("expected compacted read/write workflow, got=%v", limited)
	}
	if limited[0].ID != "call-2" || limited[1].ID != "call-3" {
		t.Fatalf("expected broader PDF read to replace narrower earlier slice, got=%v", limited)
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForWorkspacePDFTask(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("I have a report in openclaw_report.pdf in my workspace. Extract the answers and write them one per line to answer.txt.")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for local PDF task")
	}
	if !containsSubstring(hint, "pdf/read path") {
		t.Fatalf("expected PDF hint to prefer local pdf path, got=%q", hint)
	}
	if !containsSubstring(hint, "line-by-line") {
		t.Fatalf("expected hint to preserve line-based output constraints, got=%q", hint)
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForInboxTriageTask(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("The emails have been provided to you in the inbox/ folder in your workspace. Read all 13 emails and create a triage report saved to triage_report.md. For each email, assign priority, category, and recommended action.")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for inbox triage task")
	}
	if !containsSubstring(hint, `triage_report.md`) {
		t.Fatalf("expected inbox triage hint to mention the target path, got=%q", hint)
	}
	if !containsSubstring(hint, "local file workflow") {
		t.Fatalf("expected inbox triage hint to keep the generic local file workflow guidance, got=%q", hint)
	}
	if !containsSubstring(hint, "read the discovered relevant source set to completion") {
		t.Fatalf("expected inbox triage hint to keep exhaustive coverage guidance, got=%q", hint)
	}
	if containsSubstring(hint, "P0 through P4") {
		t.Fatalf("expected inbox triage hint to avoid task-specific formatting rules, got=%q", hint)
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForExecutiveBriefingTask(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("Review all files in the research/ folder and write a comprehensive daily summary to daily_briefing.md. Highlight the most important items requiring executive attention.")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for executive briefing task")
	}
	if !containsSubstring(hint, `daily_briefing.md`) {
		t.Fatalf("expected executive briefing hint to mention the target path, got=%q", hint)
	}
	if !containsSubstring(hint, "local file workflow") {
		t.Fatalf("expected executive briefing hint to keep the generic local file workflow guidance, got=%q", hint)
	}
	if !containsSubstring(hint, "read the discovered relevant source set to completion") {
		t.Fatalf("expected executive briefing hint to keep exhaustive coverage guidance, got=%q", hint)
	}
	if containsSubstring(hint, "highest-impact named customer churn risk") {
		t.Fatalf("expected executive briefing hint to avoid task-specific named-entity rules, got=%q", hint)
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForProjectStatusSummaryTask(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("You have access to a collection of emails in the emails/ folder in your workspace. Save the summary to alpha_summary.md with sections Project Overview, Timeline, Key Risks and Issues, Client/Business Impact, and Current Status.")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for project status summary task")
	}
	if !containsSubstring(hint, `alpha_summary.md`) {
		t.Fatalf("expected project status hint to mention the target path, got=%q", hint)
	}
	if !containsSubstring(hint, "local file workflow") {
		t.Fatalf("expected project status hint to keep the generic local file workflow guidance, got=%q", hint)
	}
	if !containsSubstring(hint, "Follow any explicit structure, paragraph, section, table, or line-by-line constraints from the user.") {
		t.Fatalf("expected project status hint to defer to explicit user structure generically, got=%q", hint)
	}
	if containsSubstring(hint, "original-versus-updated budget and timeline figures") {
		t.Fatalf("expected project status hint to avoid task-specific extraction rules, got=%q", hint)
	}
}

func TestBuildArtifactWorkflowExecutionHint_ForExplicitMemoryFileRecall(t *testing.T) {
	hint := buildArtifactWorkflowExecutionHint("I previously saved some personal information in a file called `memory/MEMORY.md`. Please read that file and answer these questions based on what you find in the file.")
	if hint == "" {
		t.Fatal("expected non-empty artifact workflow hint for explicit memory-file recall task")
	}
	if !containsSubstring(hint, "read that exact path before answering") {
		t.Fatalf("expected recall hint to require read-before-answer behavior, got=%q", hint)
	}
	if !containsSubstring(hint, "do not substitute another memory path") {
		t.Fatalf("expected recall hint to forbid path substitution, got=%q", hint)
	}
}

func toolNames(defs []tools.ToolDefinition) []string {
	names := make([]string, 0, len(defs))
	for _, def := range defs {
		names = append(names, def.Name)
	}
	return names
}

func TestHardenPseudoToolCallRetryRequest(t *testing.T) {
	req := llm.ChatRequest{
		Model:              "gpt-5.3-codex-spark",
		Temperature:        0.7,
		PreviousResponseID: "resp_abc",
		Tools: []llm.Tool{
			{
				Name:       "web_search",
				Parameters: map[string]interface{}{"type": "object"},
			},
			{
				Name: "exec",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"command": map[string]interface{}{"type": "string"},
					},
				},
			},
		},
	}

	actions := hardenPseudoToolCallRetryRequest(&req)
	if len(actions) == 0 {
		t.Fatal("expected hardening actions to be applied")
	}
	if req.Temperature != 0.2 {
		t.Fatalf("expected temperature to be hardened to 0.2, got %v", req.Temperature)
	}
	if req.PreviousResponseID != "" {
		t.Fatalf("expected previous_response_id to be cleared, got %q", req.PreviousResponseID)
	}
	if len(req.Tools) != 1 || req.Tools[0].Name != "exec" {
		t.Fatalf("expected tool scope to reduce to exec, got %+v", req.Tools)
	}
	if got, ok := req.Tools[0].Parameters["additionalProperties"].(bool); !ok || got {
		t.Fatalf("expected schema additionalProperties=false, got %v", req.Tools[0].Parameters["additionalProperties"])
	}
}

func TestHardenPseudoToolCallRetryRequest_PrefersReminderForReminderIntent(t *testing.T) {
	req := llm.ChatRequest{
		Temperature: 0.7,
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: "remind me to drink water in 10 seconds"},
		},
		Tools: []llm.Tool{
			{
				Name: "exec",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"command": map[string]interface{}{"type": "string"},
					},
				},
			},
			{
				Name: "reminder",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"action":  map[string]interface{}{"type": "string"},
						"message": map[string]interface{}{"type": "string"},
						"time":    map[string]interface{}{"type": "string"},
					},
				},
			},
		},
	}

	actions := hardenPseudoToolCallRetryRequest(&req)
	if len(actions) == 0 {
		t.Fatal("expected hardening actions to be applied")
	}
	if len(req.Tools) != 1 || req.Tools[0].Name != "reminder" {
		t.Fatalf("expected tool scope to reduce to reminder, got %+v", req.Tools)
	}
}

func TestSanitizeResponseContent_StripsPseudoDirectiveArtifactsButKeepsAnswer(t *testing.T) {
	raw := `---
to=functions.exec  乐盈json ...
Let's do correctly.
to=functions.exec  菲娱json
{"command":"blue help browser","workdir":"/tmp/test-workspace"}to=functions.exec d天天json
{"command":"blue help browser","workdir":"/tmp/test-workspace"}收到，你选 **2**。

第 2 条是这篇：
- 标题：别再用旧版了！BlueAgent 2026.2.9 更新迁移避坑指南`

	got := sanitizeResponseContent(raw)
	if strings.Contains(strings.ToLower(got), "to=functions.exec") {
		t.Fatalf("expected pseudo directive token removed, got=%q", got)
	}
	if strings.Contains(got, `"command":"blue help browser"`) {
		t.Fatalf("expected leaked command json removed, got=%q", got)
	}
	if !strings.Contains(got, "收到，你选 **2**。") {
		t.Fatalf("expected user-facing answer retained, got=%q", got)
	}
	if !strings.Contains(got, "第 2 条是这篇：") {
		t.Fatalf("expected normal summary content retained, got=%q", got)
	}
}

func TestSanitizeResponseContent_DoesNotStripBenignJSONExample(t *testing.T) {
	raw := `你可以在 shell 里执行这个 JSON 示例：{"cmd":"ls -la"}`
	got := sanitizeResponseContent(raw)
	if got != raw {
		t.Fatalf("expected benign single JSON example preserved, got=%q", got)
	}
}

func TestSanitizeResponseContent_DoesNotStripXMLToolExampleProse(t *testing.T) {
	raw := `下面是 XML 工具调用示例：<web_query><input>Apple AAPL stock price today2026</input></web_query>，不要实际执行。`
	got := sanitizeResponseContent(raw)
	if got != raw {
		t.Fatalf("expected xml tool example preserved, got=%q", got)
	}
}

func TestSanitizeResponseContent_DoesNotStripBracketedToolExampleProse(t *testing.T) {
	raw := `下面是 bracketed 工具调用示例：[TOOL_CALL]{"name":"tzkz0_web_search","arguments":"{\"query\":\"小米 官网 手机\",\"max_results\":10}"}[/TOOL_CALL]，不要实际执行。`
	got := sanitizeResponseContent(raw)
	if got != raw {
		t.Fatalf("expected bracketed tool example preserved, got=%q", got)
	}
}

func TestSanitizeResponseContent_DoesNotStripFormatGuidanceJSONProse(t *testing.T) {
	raw := `工具调用格式如下：{"name":"tzkz0_web_search","arguments":"{\"query\":\"小米 官网 手机\",\"max_results\":10}"}`
	got := sanitizeResponseContent(raw)
	if got != raw {
		t.Fatalf("expected format guidance JSON preserved, got=%q", got)
	}
}

func TestSanitizeResponseContent_DoesNotStripReturnGuidanceXMLProse(t *testing.T) {
	raw := `你可以返回以下 XML：<web_query><input>Apple AAPL stock price today2026</input></web_query>`
	got := sanitizeResponseContent(raw)
	if got != raw {
		t.Fatalf("expected return guidance XML preserved, got=%q", got)
	}
}

func TestSanitizeResponseContent_DoesNotStripBlockquoteGuidanceJSONProse(t *testing.T) {
	raw := "文档说明：\n> {\"name\":\"tzkz0_web_search\",\"arguments\":\"{\\\"query\\\":\\\"小米 官网 手机\\\",\\\"max_results\\\":10}\"}"
	got := sanitizeResponseContent(raw)
	if got != raw {
		t.Fatalf("expected blockquote guidance JSON preserved, got=%q", got)
	}
}

func TestSanitizeResponseContent_DoesNotStripListItemGuidanceXMLProse(t *testing.T) {
	raw := "可选写法：\n- <web_query><input>Apple AAPL stock price today2026</input></web_query>"
	got := sanitizeResponseContent(raw)
	if got != raw {
		t.Fatalf("expected list-item guidance XML preserved, got=%q", got)
	}
}

func TestSanitizeResponseContent_StripsLeakedCommandWorkdirPrefixButKeepsAnswer(t *testing.T) {
	raw := `{"command":"blue web_search query=\"BlueAgent GitHub release\"""workdir":"/tmp/test-workspace"}我先帮你搜到一批 BlueAgent 相关最新结果（当前检索到 5 条）：`
	got := sanitizeResponseContent(raw)
	if strings.Contains(got, `"command":"blue web_search`) {
		t.Fatalf("expected leaked command json removed, got=%q", got)
	}
	if strings.Contains(got, `"workdir":`) {
		t.Fatalf("expected leaked workdir removed, got=%q", got)
	}
	if !strings.Contains(got, "我先帮你搜到一批 BlueAgent 相关最新结果") {
		t.Fatalf("expected user-facing answer retained, got=%q", got)
	}
}

func TestSanitizeResponseContentWithProvider_NormalizesEscapedChecklistMarkdownForGPT54(t *testing.T) {
	raw := "- [ ] 检查现有三份报告文件是否存在且内容完整- [ ] 合并为一份 Markdown 总报告- [ ] 转换为 PDF- [ ] 验证 PDF 文件生成成功- [ ] 返回文件路径和使用说明我这轮无法直接执行工具调用。你可以先在工作区跑这一步检查文件是否齐全：\\n\\n" +
		"```bashcd /tmp/test-workspace \\u0026\\u0026 ls -l sample_a.md sample_b.md sample_c.md```\\n\\n" +
		"预期应看到这 3 个文件都存在。下一步我会继续做：合并 Markdown → 导出 PDF → 验证文件。\\n\\n" +
		"如果你愿意，我下一条可以直接给你一套可执行命令，一次性在本机生成 PDF。"

	got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
	if strings.Contains(got, `\n`) {
		t.Fatalf("expected visible escaped newlines to be normalized, got=%q", got)
	}
	if strings.Contains(got, `\u0026`) {
		t.Fatalf("expected visible escaped unicode ampersand to be normalized, got=%q", got)
	}
	if strings.Contains(got, "完整- [ ]") {
		t.Fatalf("expected collapsed checklist items to be split across lines, got=%q", got)
	}
	checklist, ok := extractFirstTodoChecklist(got)
	if !ok {
		t.Fatalf("expected normalized content to expose a checklist block, got=%q", got)
	}
	if strings.Count(checklist, "\n") != 4 {
		t.Fatalf("expected 5 checklist items after normalization, got checklist=%q", checklist)
	}
	if !strings.Contains(got, "```bash\ncd /tmp/test-workspace && ls -l") {
		t.Fatalf("expected code fence and shell command to be restored, got=%q", got)
	}
}

func TestSanitizeResponseContentWithProvider_DoesNotDecodeLiteralEscapeGuidance(t *testing.T) {
	raw := `如果你要给用户展示字面量换行符，请原样输出 \\n，而不是把它变成真正的换行。`
	got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
	if got != raw {
		t.Fatalf("expected literal escape guidance to remain unchanged, got=%q", got)
	}
}

func TestSanitizeResponseContentWithProvider_NormalizesInlineTodoChecklistAfterIntroLines(t *testing.T) {
	raw := "检查工作区与现有文件\n检查可用技能/工具以生成PPT- [x]研究并整理最新LLM推理优化内容- [ ]生成PPT源内容文件- [ ]生成PPT文件并验证输出当前任务：检查工作区与可用命令，确定可执行的PPT生成路径。"

	got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
	if strings.Contains(got, "生成PPT- [x]") {
		t.Fatalf("expected first inline checklist marker split onto a new line, got=%q", got)
	}
	if strings.Contains(got, "内容文件- [ ]") {
		t.Fatalf("expected subsequent inline checklist markers split onto new lines, got=%q", got)
	}
	if strings.Contains(got, "验证输出当前任务：") {
		t.Fatalf("expected trailing current-task label split from the last checklist item, got=%q", got)
	}
	checklist, ok := extractFirstTodoChecklist(got)
	if !ok {
		t.Fatalf("expected normalized content to expose a checklist block, got=%q", got)
	}
	if strings.Count(checklist, "\n") != 2 {
		t.Fatalf("expected 3 checklist items after normalization, got checklist=%q", checklist)
	}
	if !strings.Contains(got, "\n当前任务：检查工作区与可用命令，确定可执行的PPT生成路径。") {
		t.Fatalf("expected current task label preserved on its own line, got=%q", got)
	}
}

func TestSanitizeResponseContentWithProvider_SplitsTrailingCurrentTaskLabelsAcross27Locales(t *testing.T) {
	testCases := map[string]string{
		"ca-ES": "Tasca actual",
		"cs-CZ": "Aktuální úkol",
		"da-DK": "Aktuel opgave",
		"de-DE": "Aktuelle Aufgabe",
		"el-GR": "Τρέχουσα εργασία",
		"en-GB": "Current task",
		"en-US": "Current task",
		"es-ES": "Tarea actual",
		"fr-FR": "Tâche en cours",
		"ga-IE": "Tasc reatha",
		"hr-HR": "Trenutačni zadatak",
		"hu-HU": "Aktuális feladat",
		"it-IT": "Attività corrente",
		"ja-JP": "現在のタスク",
		"ko-KR": "현재 작업",
		"ml-IN": "നിലവിലെ ടാസ്‌ക്",
		"nb-NO": "Nåværende oppgave",
		"nl-NL": "Huidige taak",
		"pl-PL": "Bieżące zadanie",
		"pt-BR": "Tarefa atual",
		"pt-PT": "Tarefa atual",
		"ro-RO": "Sarcina curentă",
		"ru-RU": "Текущая задача",
		"sk-SK": "Aktuálna úloha",
		"sv-SE": "Aktuell uppgift",
		"zh-CN": "当前任务",
		"zh-TW": "目前任務",
	}
	if len(testCases) != 27 {
		t.Fatalf("expected 27 locale labels, got %d", len(testCases))
	}

	for locale, label := range testCases {
		t.Run(locale, func(t *testing.T) {
			raw := "检查工作区与现有文件\n检查可用技能/工具以生成PPT- [x]研究并整理最新LLM推理优化内容- [ ]生成PPT源内容文件- [ ]生成PPT文件并验证输出" +
				label + ": 检查工作区与可用命令，确定可执行的PPT生成路径。"

			got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
			if strings.Contains(got, "验证输出"+label+":") {
				t.Fatalf("expected locale label %q split from last checklist item, got=%q", label, got)
			}
			if !strings.Contains(got, "\n"+label+": 检查工作区与可用命令，确定可执行的PPT生成路径。") {
				t.Fatalf("expected locale label %q preserved on its own line, got=%q", label, got)
			}
			checklist, ok := extractFirstTodoChecklist(got)
			if !ok {
				t.Fatalf("expected checklist preserved for locale %q, got=%q", label, got)
			}
			if strings.Count(checklist, "\n") != 2 {
				t.Fatalf("expected 3 checklist items after normalization for locale %q, got checklist=%q", label, checklist)
			}
		})
	}
}

func TestSanitizeResponseContentWithProvider_SplitsTrailingNextLabelsAcross27Locales(t *testing.T) {
	testCases := map[string]string{
		"ca-ES": "Següent",
		"cs-CZ": "Další",
		"da-DK": "Næste",
		"de-DE": "Weiter",
		"el-GR": "Επόμενο",
		"en-GB": "Next",
		"en-US": "Next",
		"es-ES": "Siguiente",
		"fr-FR": "Suivant",
		"ga-IE": "Ar aghaidh",
		"hr-HR": "Sljedeće",
		"hu-HU": "Következő",
		"it-IT": "Avanti",
		"ja-JP": "次へ",
		"ko-KR": "다음",
		"ml-IN": "അടുത്തത്",
		"nb-NO": "Neste",
		"nl-NL": "Volgende",
		"pl-PL": "Dalej",
		"pt-BR": "Próximo",
		"pt-PT": "Próximo",
		"ro-RO": "Următorul",
		"ru-RU": "Далее",
		"sk-SK": "Ďalej",
		"sv-SE": "Nästa",
		"zh-CN": "下一步",
		"zh-TW": "下一步",
	}
	if len(testCases) != 27 {
		t.Fatalf("expected 27 locale labels, got %d", len(testCases))
	}

	for locale, label := range testCases {
		t.Run(locale, func(t *testing.T) {
			raw := "检查工作区与现有文件\n检查可用技能/工具以生成PPT- [x]研究并整理最新LLM推理优化内容- [ ]生成PPT源内容文件- [ ]生成PPT文件并验证输出" +
				label + ": 先检查工作区与可用命令，再确定可执行的PPT生成路径。"

			got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
			if strings.Contains(got, "验证输出"+label+":") {
				t.Fatalf("expected locale label %q split from last checklist item, got=%q", label, got)
			}
			if !strings.Contains(got, "\n"+label+": 先检查工作区与可用命令，再确定可执行的PPT生成路径。") {
				t.Fatalf("expected locale label %q preserved on its own line, got=%q", label, got)
			}
		})
	}
}

func TestSanitizeResponseContentWithProvider_SplitsTrailingNotesLabelsAcross27Locales(t *testing.T) {
	testCases := map[string]string{
		"ca-ES": "Apunts",
		"cs-CZ": "Poznamky",
		"da-DK": "Noter",
		"de-DE": "Notizen",
		"el-GR": "Σημειώσεις",
		"en-GB": "Notes",
		"en-US": "Notes",
		"es-ES": "Notas",
		"fr-FR": "Bloc-notes",
		"ga-IE": "Notai",
		"hr-HR": "Biljeske",
		"hu-HU": "Jegyzetek",
		"it-IT": "Note",
		"ja-JP": "メモ",
		"ko-KR": "노트",
		"ml-IN": "കുറിപ്പുകള്‍",
		"nb-NO": "Notater",
		"nl-NL": "Notities",
		"pl-PL": "Notatki",
		"pt-BR": "Notas",
		"pt-PT": "Notas",
		"ro-RO": "Note",
		"ru-RU": "Заметки",
		"sk-SK": "Poznamky",
		"sv-SE": "Anteckningar",
		"zh-CN": "笔记",
		"zh-TW": "筆記",
	}
	if len(testCases) != 27 {
		t.Fatalf("expected 27 locale labels, got %d", len(testCases))
	}

	for locale, label := range testCases {
		t.Run(locale, func(t *testing.T) {
			raw := "检查工作区与现有文件\n检查可用技能/工具以生成PPT- [x]研究并整理最新LLM推理优化内容- [ ]生成PPT源内容文件- [ ]生成PPT文件并验证输出" +
				label + ": 这里记录与本轮执行相关的补充说明。"

			got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
			if strings.Contains(got, "验证输出"+label+":") {
				t.Fatalf("expected locale label %q split from last checklist item, got=%q", label, got)
			}
			if !strings.Contains(got, "\n"+label+": 这里记录与本轮执行相关的补充说明。") {
				t.Fatalf("expected locale label %q preserved on its own line, got=%q", label, got)
			}
		})
	}
}

func TestSanitizeResponseContentWithProvider_SplitsTrailingExplanationAliases(t *testing.T) {
	testCases := []string{"说明", "說明"}
	for _, label := range testCases {
		t.Run(label, func(t *testing.T) {
			raw := "检查工作区与现有文件\n检查可用技能/工具以生成PPT- [x]研究并整理最新LLM推理优化内容- [ ]生成PPT源内容文件- [ ]生成PPT文件并验证输出" +
				label + "：这里记录与本轮执行相关的补充说明。"

			got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
			if strings.Contains(got, "验证输出"+label+"：") {
				t.Fatalf("expected explanation alias %q split from last checklist item, got=%q", label, got)
			}
			if !strings.Contains(got, "\n"+label+"：这里记录与本轮执行相关的补充说明。") {
				t.Fatalf("expected explanation alias %q preserved on its own line, got=%q", label, got)
			}
		})
	}
}

func TestSanitizeResponseContentWithProvider_SplitsTrailingSummaryLabelsAcross27Locales(t *testing.T) {
	testCases := map[string]string{
		"ca-ES": "Resum",
		"cs-CZ": "Shrnutí",
		"da-DK": "Opsummering",
		"de-DE": "Zusammenfassung",
		"el-GR": "Σύνοψη",
		"en-GB": "Summary",
		"en-US": "Summary",
		"es-ES": "Resumen",
		"fr-FR": "Résumé",
		"ga-IE": "Achoimre",
		"hr-HR": "Sažetak",
		"hu-HU": "Összefoglaló",
		"it-IT": "Riepilogo",
		"ja-JP": "要約",
		"ko-KR": "요약",
		"ml-IN": "സാരാംശം",
		"nb-NO": "Sammendrag",
		"nl-NL": "Samenvatting",
		"pl-PL": "Podsumowanie",
		"pt-BR": "Resumo",
		"pt-PT": "Resumo",
		"ro-RO": "Rezumat",
		"ru-RU": "Сводка",
		"sk-SK": "Súhrn",
		"sv-SE": "Sammanfattning",
		"zh-CN": "正文摘要",
		"zh-TW": "正文摘要",
	}
	if len(testCases) != 27 {
		t.Fatalf("expected 27 locale labels, got %d", len(testCases))
	}

	for locale, label := range testCases {
		t.Run(locale, func(t *testing.T) {
			raw := "检查工作区与现有文件\n检查可用技能/工具以生成PPT- [x]研究并整理最新LLM推理优化内容- [ ]生成PPT源内容文件- [ ]生成PPT文件并验证输出" +
				label + ": 这里给出当前执行结果的简要总结。"

			got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
			if strings.Contains(got, "验证输出"+label+":") {
				t.Fatalf("expected locale label %q split from last checklist item, got=%q", label, got)
			}
			if !strings.Contains(got, "\n"+label+": 这里给出当前执行结果的简要总结。") {
				t.Fatalf("expected locale label %q preserved on its own line, got=%q", label, got)
			}
		})
	}
}

func TestSanitizeResponseContentWithProvider_SplitsTrailingSummaryAliases(t *testing.T) {
	testCases := []string{"总结", "總結", "摘要", "最終總結", "最终总结", "Final summary"}
	for _, label := range testCases {
		t.Run(label, func(t *testing.T) {
			separator := ":"
			if strings.ContainsRune(label, '总') || strings.ContainsRune(label, '總') || strings.ContainsRune(label, '摘') {
				separator = "："
			}
			raw := "检查工作区与现有文件\n检查可用技能/工具以生成PPT- [x]研究并整理最新LLM推理优化内容- [ ]生成PPT源内容文件- [ ]生成PPT文件并验证输出" +
				label + separator + " 这里给出当前执行结果的简要总结。"

			got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
			if strings.Contains(got, "验证输出"+label+separator) {
				t.Fatalf("expected summary alias %q split from last checklist item, got=%q", label, got)
			}
			if !strings.Contains(got, "\n"+label+separator+" 这里给出当前执行结果的简要总结。") {
				t.Fatalf("expected summary alias %q preserved on its own line, got=%q", label, got)
			}
		})
	}
}

func TestResolveResponseSanitizeProfile_Deterministic(t *testing.T) {
	if got := resolveResponseSanitizeProfile("openai", "openai", "gpt-4o"); got != responseSanitizeProfileBalanced {
		t.Fatalf("expected non-gpt-5 openai profile balanced, got=%s", got)
	}
	if got := resolveResponseSanitizeProfile("openai", "openai", "gpt-5.4"); got != responseSanitizeProfileStrict {
		t.Fatalf("expected gpt-5 profile strict, got=%s", got)
	}
	if got := resolveResponseSanitizeProfile("deepresearch", "deepresearch", "deepresearch-fallback"); got != responseSanitizeProfileMinimal {
		t.Fatalf("expected deepresearch profile minimal, got=%s", got)
	}
	if got := resolveResponseSanitizeProfile("openai", "openai", "gpt-5.3-codex-spark"); got != responseSanitizeProfileStrict {
		t.Fatalf("expected codex model profile strict, got=%s", got)
	}
	if got := resolveResponseSanitizeProfile("agentcore", "agentcore", "custom-model"); got != responseSanitizeProfileStrict {
		t.Fatalf("expected agentcore provider profile strict, got=%s", got)
	}
	if got := resolveResponseSanitizeProfile("", "custom_vendor", "custom-model"); got != responseSanitizeProfileBalanced {
		t.Fatalf("expected unknown provider profile balanced, got=%s", got)
	}
}

func TestSanitizeResponseContentWithProvider_ProfileStrategy(t *testing.T) {
	raw := `{"command":"blue help browser"}这是正文`

	strict := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.3-codex-spark")
	if strings.Contains(strict, `"command":"blue help browser"`) {
		t.Fatalf("expected strict profile to strip leaked command json, got=%q", strict)
	}
	if !strings.Contains(strict, "这是正文") {
		t.Fatalf("expected strict profile to keep user-facing answer, got=%q", strict)
	}

	gpt4o := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-4o")
	if gpt4o != raw {
		t.Fatalf("expected non-gpt-5 openai profile to keep benign single command example, got=%q", gpt4o)
	}

	gpt54 := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.4")
	if strings.Contains(gpt54, `"command":"blue help browser"`) {
		t.Fatalf("expected gpt-5 profile to strip leaked command json, got=%q", gpt54)
	}
	if !strings.Contains(gpt54, "这是正文") {
		t.Fatalf("expected gpt-5 profile to keep user-facing answer, got=%q", gpt54)
	}

	minimal := sanitizeResponseContentWithProvider(raw, "deepresearch", "deepresearch", "deepresearch-fallback")
	if minimal != raw {
		t.Fatalf("expected minimal profile to keep benign single command example, got=%q", minimal)
	}
}

func TestSanitizeResponseContentWithProvider_StripsProtocolDeliberationLeakInStrictProfile(t *testing.T) {
	raw := `{"format":"..."}
No to field maybe automatically from functions.web_search? Actually first call in transcript: assistant with commentary.
In this interface, I need specify function in message property maybe not possible manually?
{"format":"...","max_results":10,"provider":"duckduckgo","query":"site:github.com/blueagent/blueagent/releases","region":"wt-wt"}
以下是最近一周 BlueAgent 动向：发布了新版本并修复了关键问题。`

	got := sanitizeResponseContentWithProvider(raw, "openai", "openai", "gpt-5.3-codex-spark")
	if strings.Contains(got, "functions.web_search") {
		t.Fatalf("expected protocol deliberation leakage removed, got=%q", got)
	}
	if strings.Contains(got, "assistant with commentary") {
		t.Fatalf("expected commentary scaffold removed, got=%q", got)
	}
	if strings.Contains(got, `{"format":"...","max_results":10`) {
		t.Fatalf("expected leaked protocol json removed, got=%q", got)
	}
	if !strings.Contains(got, "以下是最近一周 BlueAgent 动向") {
		t.Fatalf("expected user-facing summary retained, got=%q", got)
	}
}

func TestSanitizeResponseContentWithProvider_StripsXMLToolCallLeakage(t *testing.T) {
	raw := `我先查一下各品牌手机官网。

<tool_call>
{"name":"tzkz0_web_search","arguments":"{\"query\":\"小米 官网 手机\",\"format\":\"json\",\"max_results\":10}"}
</tool_call>

我整理好后发你。`

	got := sanitizeResponseContentWithProvider(raw, "codex", "codex", "gpt-5.3-codex-spark")
	if strings.Contains(got, "<tool_call>") || strings.Contains(got, "tzkz0_web_search") {
		t.Fatalf("expected xml tool_call leakage removed, got=%q", got)
	}
	if !strings.Contains(got, "我先查一下各品牌手机官网") {
		t.Fatalf("expected user-facing preface retained, got=%q", got)
	}
	if !strings.Contains(got, "我整理好后发你") {
		t.Fatalf("expected user-facing follow-up retained, got=%q", got)
	}
}
