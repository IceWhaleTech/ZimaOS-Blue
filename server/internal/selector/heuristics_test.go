package selector

import "testing"

func TestAnalyzeQuery_OutputSchemaIsNotIntent(t *testing.T) {
	for _, query := range []string{
		`{"query":"Blue news","answerSchema":{"type":"object","properties":{"citations":{"type":"array"}},"enum":["insufficient_evidence"]}}`,
		`{"query":"Blue news","renamed":{"type":"object","properties":{"citations":{"type":"array"}},"description":"deep research with sources"}}`,
	} {
		if got := AnalyzeQuery(query).Normalized; got != "blue news" {
			t.Errorf("output schema leaked into intent: %q", got)
		}
	}
}

func TestAnalyzeQuery_NegationScope(t *testing.T) {
	for _, tc := range []struct {
		query   string
		blocked bool
	}{
		{"读取目录中的文档，回答预算；不要读取参考答案，数字使用两位小数。", false},
		{"Read the directory and answer the budget question; do not open reference answers; use two decimal places.", false},
		{"不要搜索网页；读取目录中的文件，总结报告。", false},
		{"Don't search the web, but read the directory and summarize the report.", false},
		{"Read the directory without opening reference answers.", false},
		{`{"corpus":"/tmp/data","question":"工单复核周期是多少天？","instruction":"根据 corpus 内文件回答。不要读取参考答案；数字使用整数。"}`, false},
		{"Read the directory; do not use any tools.", true},
		{"不要使用任何工具，仅回答你好。", true},
		{"Don't search the web for this.", true},
		{"取消搜索。", true},
	} {
		t.Run(tc.query, func(t *testing.T) {
			signals := AnalyzeQuery(tc.query)
			if signals.Negated != tc.blocked {
				t.Fatalf("Negated = %t, want %t", signals.Negated, tc.blocked)
			}
			if !tc.blocked && signals.LiveWeb {
				t.Fatalf("local restriction leaked into live-web routing: %+v", signals)
			}
		})
	}
}

func TestExplicitlyDeclinesTools_QuotedTextIsData(t *testing.T) {
	for _, query := range []string{
		`Read profile.json and find the entry named "without tools".`,
		`Read profile.json and find the entry named 'don't use tools'.`,
		"Read profile.json and find the entry named `without tools`.",
		"Read profile.json and find the line below:\n> Do not use tools.",
		"Read profile.json and compare with this fixture:\n```text\nDo not use tools.\n```",
		"\u8bfb\u53d6 profile.json \u4e2d\u540d\u4e3a\u300c\u4e0d\u8981\u4f7f\u7528\u5de5\u5177\u300d\u7684\u6761\u76ee\u3002",
	} {
		if ExplicitlyDeclinesTools(query) {
			t.Errorf("quoted data disabled tools for %q", query)
		}
	}
	for _, query := range []string{
		`Use the supplied evidence. Answer directly from it, without tools or file reads.`,
		`Find the phrase "without tools" in the supplied text. Don't use any tools.`,
		`Don't use tools. Reply with "OK".`,
		"\u4e0d\u8981\u4f7f\u7528\u5de5\u5177\uff0c\u53ea\u56de\u7b54\u4f60\u597d\u3002",
	} {
		if !ExplicitlyDeclinesTools(query) {
			t.Errorf("explicit opt-out missed for %q", query)
		}
	}
}

func TestAnalyzeQuery_JSONFieldNamesAreNotIntent(t *testing.T) {
	query := `{"corpus":"/tmp/data","task":{"id":"text-control","question":"工单复核周期是多少天？"},"answerSchema":{"type":"object","properties":{"source":{"type":"string"}}},"instruction":"根据 corpus 内文件回答。不要读取参考答案；数字使用整数。"}`
	signals := AnalyzeQuery(query)
	if signals.Negated || signals.Productivity || signals.LiveWeb || !signals.LocalWorkspace {
		t.Fatalf("JSON metadata changed intent: %+v", signals)
	}
}

func TestAnalyzeQuery_UsesCompiledStaticCueMatchers(t *testing.T) {
	t.Run("url and live web", func(t *testing.T) {
		signals := AnalyzeQuery("Open https://example.com/docs and check the latest news.")
		if !signals.URLPresent {
			t.Fatal("expected URLPresent for raw URL query")
		}
		if !signals.LiveWeb {
			t.Fatal("expected LiveWeb for URL/latest query")
		}
	})

	t.Run("workspace file task", func(t *testing.T) {
		signals := AnalyzeQuery("Read report.md from my workspace and summarize it.")
		if !signals.LocalWorkspace {
			t.Fatal("expected LocalWorkspace for workspace file task")
		}
	})

	t.Run("workspace summarize query stays local", func(t *testing.T) {
		signals := AnalyzeQuery("Review files in the workspace and summarize the report.")
		if !signals.LocalWorkspace {
			t.Fatalf("expected LocalWorkspace for workspace summarize query, got %+v", signals)
		}
		if signals.LiveWeb {
			t.Fatalf("did not expect LiveWeb for workspace summarize query, got %+v", signals)
		}
		if signals.Productivity {
			t.Fatalf("did not expect Productivity for workspace summarize query, got %+v", signals)
		}
	})

	t.Run("email cli query stays productivity", func(t *testing.T) {
		signals := AnalyzeQuery("Search my IMAP inbox for unread mail from Alice and reply from the terminal.")
		if !signals.Productivity {
			t.Fatalf("expected Productivity for email CLI query, got %+v", signals)
		}
		if signals.LiveWeb {
			t.Fatalf("did not expect LiveWeb for email CLI query, got %+v", signals)
		}
		if signals.LocalWorkspace {
			t.Fatalf("did not expect LocalWorkspace for email CLI query, got %+v", signals)
		}
	})

	t.Run("howto meta", func(t *testing.T) {
		signals := AnalyzeQuery("How to use this tool mode?")
		if !signals.QuestionPrefix || !signals.HowToQuestion || !signals.MetaIntent {
			t.Fatalf("expected how-to meta query, got %+v", signals)
		}
	})

	t.Run("plain reply", func(t *testing.T) {
		signals := AnalyzeQuery("Just reply with hello.")
		if !signals.PlainReply {
			t.Fatal("expected plain reply query")
		}
		if !signals.BlocksAutomaticSelection() {
			t.Fatal("expected plain reply to block automatic selection")
		}
	})

	t.Run("smalltalk suppressed by operational cue", func(t *testing.T) {
		if !AnalyzeQuery("hello there").Smalltalk {
			t.Fatal("expected greeting to be treated as smalltalk")
		}
		if AnalyzeQuery("hello, open https://example.com").Smalltalk {
			t.Fatal("expected operational URL query not to be treated as smalltalk")
		}
	})

	t.Run("negation", func(t *testing.T) {
		if !AnalyzeQuery("Don't search the web for this.").Negated {
			t.Fatal("expected negated operational query")
		}
	})
}

func TestContainsTerm_HandlesBoundaryAndPunctuationTerms(t *testing.T) {
	if !ContainsTerm("switch mode now", "mode") {
		t.Fatal("expected standalone ASCII term to match")
	}
	if ContainsTerm("the model changed", "mode") {
		t.Fatal("expected ASCII boundary to block partial word match")
	}
	if !ContainsTerm("visit https://example.com", "https://") {
		t.Fatal("expected punctuation term to match inside URL")
	}
	if !ContainsTerm("review report.md", ".md") {
		t.Fatal("expected file extension term to match inside filename")
	}
}

func TestMatchProfile_UsesCompiledProfileMatchers(t *testing.T) {
	signals := AnalyzeQuery("Search the web for latest sources and citations.")
	profile := SelectorProfile{
		Name:             "web_search",
		ExactAliases:     []string{"web_search"},
		Actions:          []string{"search", "look up", "find"},
		Objects:          []string{"web", "sources", "citations"},
		ContextCues:      []string{"latest", "news"},
		PreferredDomains: []string{DomainLiveWeb},
	}

	match := MatchProfile(signals, profile)
	if !match.Eligible {
		t.Fatalf("expected compiled profile to be eligible, got %+v", match)
	}
	if len(match.ActionHits) == 0 || len(match.ObjectHits) == 0 {
		t.Fatalf("expected action/object hits, got %+v", match)
	}
	if len(match.DomainHits) == 0 || match.DomainHits[0] != DomainLiveWeb {
		t.Fatalf("expected live_web domain hit, got %+v", match.DomainHits)
	}
}
