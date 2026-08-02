package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/wader/readline"
)

func TestShellPrompt(t *testing.T) {
	// Save the original namespace and restore it after the test
	originalNamespace := core.Namespace
	defer func() { core.Namespace = originalNamespace }()

	tests := []struct {
		name      string
		namespace string
		want      string
	}{
		{"Default namespace", "default", "\\033\\[32m\\(.*\\) default »\\033\\[0m "},
		{"Custom namespace", "custom-ns", "\\033\\[32m\\(.*\\) custom-ns »\\033\\[0m "},
		{"All namespaces", "", "\\033\\[31m\\(.*\\) ALL NAMESPACES »\\033\\[0m "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core.Namespace = tt.namespace
			got := shellPrompt()
			if !regexp.MustCompile(tt.want).MatchString(got) {
				t.Errorf("shellPrompt() = %v, does not match regex %v", got, tt.want)
			}
		})
	}
}

func TestShellPromptNoColor(t *testing.T) {
	// Save the original namespace and noColor options and restore it after the test
	originalNamespace := core.Namespace
	originalNoColor := core.NoColor
	defer func() {
		core.Namespace = originalNamespace
		core.NoColor = originalNoColor
	}()

	tests := []struct {
		name      string
		namespace string
		want      string
	}{
		{"Default namespace", "default", "\\(.*\\) default » "},
		{"Custom namespace", "custom-ns", "\\(.*\\) custom-ns »"},
		{"All namespaces", "", "\\(.*\\) ALL NAMESPACES » "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core.NoColor = true
			core.Namespace = tt.namespace
			got := shellPrompt()
			if !regexp.MustCompile(tt.want).MatchString(got) {
				t.Errorf("shellPrompt() = %v, does not match regex %v", got, tt.want)
			}
		})
	}
}

func TestGetCurrentContext(t *testing.T) {
	originalFunc := getCurrentContextFunc
	defer func() { getCurrentContextFunc = originalFunc }()

	getCurrentContextFunc = func() (string, string, error) {
		return "test-context", "test-namespace", nil
	}

	context, namespace, err := getCurrentContext()
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	if context != "test-context" {
		t.Errorf("Expected context 'test-context', got '%s'", context)
	}
	if namespace != "test-namespace" {
		t.Errorf("Expected namespace 'test-namespace', got '%s'", namespace)
	}

	getCurrentContextFunc = func() (string, string, error) {
		return "", "", fmt.Errorf("test error")
	}

	_, _, err = getCurrentContext()
	if err == nil {
		t.Error("Expected error, got nil")
	}
}

func TestFilterInput(t *testing.T) {
	tests := []struct {
		name     string
		input    rune
		expected bool
	}{
		{"Normal character", 'a', true},
		{"CtrlZ", readline.CharCtrlZ, false},
		{"Other control character", readline.CharCtrlH, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := filterInput(tt.input)
			if got != tt.expected {
				t.Errorf("filterInput(%v) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}

func TestToggleVimMode(t *testing.T) {
	var out bytes.Buffer
	rl, err := readline.NewEx(&readline.Config{
		Stdin:          io.NopCloser(strings.NewReader("")),
		Stdout:         &out,
		Stderr:         &out,
		FuncIsTerminal: func() bool { return false },
		FuncMakeRaw:    func() error { return nil },
		FuncExitRaw:    func() error { return nil },
	})
	if err != nil {
		t.Fatalf("failed to create readline instance: %v", err)
	}
	defer rl.Close()

	if rl.IsVimMode() {
		t.Fatal("expected Vim mode to be disabled by default")
	}
	if enabled := toggleVimMode(rl); !enabled || !rl.IsVimMode() {
		t.Fatalf("expected first toggle to enable Vim mode, got enabled=%t IsVimMode=%t", enabled, rl.IsVimMode())
	}
	if enabled := toggleVimMode(rl); enabled || rl.IsVimMode() {
		t.Fatalf("expected second toggle to disable Vim mode, got enabled=%t IsVimMode=%t", enabled, rl.IsVimMode())
	}
}

func TestSyntaxHighlighterPaint(t *testing.T) {
	h := &syntaxHighlighter{}

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Keywords",
			input:    `MATCH (n:Node) WHERE n.property = "value" RETURN n`,
			expected: "\x1b[35mMATCH\x1b[0m \x1b[37m(\x1b[0m\x1b[33mn\x1b[0m:\x1b[94mNode\x1b[0m\x1b[37m)\x1b[0m \x1b[35mWHERE\x1b[0m \x1b[33mn\x1b[0m\x1b[35m.\x1b[0mproperty \x1b[90m=\x1b[0m \x1b[36m\"value\"\x1b[0m \x1b[35mRETURN\x1b[0m n",
		},
		{
			name:     "Properties",
			input:    `MATCH (n:Node {key: "value"})`,
			expected: "\x1b[35mMATCH\x1b[0m \x1b[37m(\x1b[0m\x1b[33mn\x1b[0m:\x1b[94mNode \x1b[37m{\x1b[0m\x1b[33mkey: \x1b[0m\x1b[36m\x1b[36m\"value\"\x1b[0m\x1b[0m\x1b[37m}\x1b[0m\x1b[0m\x1b[37m)\x1b[0m",
		},
		{
			name:     "Return with JSONPath",
			input:    "RETURN n.name, n.age",
			expected: "\x1b[35mRETURN\x1b[0m \x1b[33mn\x1b[0m\x1b[35m.\x1b[0mname, \x1b[33mn\x1b[0m\x1b[35m.\x1b[0mage",
		},
		{
			name:     "Multi return with JSONPaths and aliases",
			input:    "RETURN n.name, n.age as age, n.email",
			expected: "\x1b[35mRETURN\x1b[0m \x1b[33mn\x1b[0m\x1b[35m.\x1b[0mname, \x1b[33mn\x1b[0m\x1b[35m.\x1b[0mage \x1b[35mAS\x1b[0m age, \x1b[33mn\x1b[0m\x1b[35m.\x1b[0memail",
		},
		{
			name:     "Return with JSONPath and asterisk",
			input:    "RETURN n.*",
			expected: "\x1b[35mRETURN\x1b[0m n.*",
		},
		{
			name:     "Kindless node",
			input:    "MATCH (:Pod) RETURN n",
			expected: "\x1b[35mMATCH\x1b[0m \x1b[37m(\x1b[0m:\x1b[94mPod\x1b[0m\x1b[37m)\x1b[0m \x1b[35mRETURN\x1b[0m n",
		},
		{
			name:     "Anonymous node",
			input:    "MATCH (pod) RETURN pod",
			expected: "\x1b[35mMATCH\x1b[0m \x1b[37m(\x1b[0m\x1b[33mpod\x1b[0m\x1b[37m)\x1b[0m \x1b[35mRETURN\x1b[0m pod",
		},
		{
			name:     "Mixed nodes",
			input:    "MATCH (pod)-[:EXPOSED_BY]->(:Service) RETURN pod",
			expected: "\x1b[35mMATCH\x1b[0m \x1b[37m(\x1b[0m\x1b[33mpod\x1b[0m\x1b[37m)\x1b[0m-\x1b[37m[\x1b[0m\x1b[94m:EXPOSED_BY\x1b[0m\x1b[37m]\x1b[0m->\x1b[37m(\x1b[0m:\x1b[94mService\x1b[0m\x1b[37m)\x1b[0m \x1b[35mRETURN\x1b[0m pod",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := string(h.Paint([]rune(tt.input), 0))
			if result != tt.expected {
				t.Errorf("\nPaint() = %v\n   want = %v\n    raw = %#v\n   want = %#v", result, tt.expected, result, tt.expected)
			}
		})
	}
}

func TestSyntaxHighlighterComments(t *testing.T) {
	h := &syntaxHighlighter{}

	// Cases with a precisely known full output.
	exact := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "pure single-line comment",
			input:    "// hello world",
			expected: "\x1b[90m// hello world\x1b[0m",
		},
		{
			name:     "pure multi-line comment",
			input:    "/* a comment */",
			expected: "\x1b[90m/* a comment */\x1b[0m",
		},
		{
			name:     "code followed by single-line comment",
			input:    "RETURN n // get n",
			expected: "\x1b[35mRETURN\x1b[0m n \x1b[90m// get n\x1b[0m",
		},
	}
	for _, tt := range exact {
		t.Run(tt.name, func(t *testing.T) {
			result := string(h.Paint([]rune(tt.input), 0))
			if result != tt.expected {
				t.Errorf("\nPaint() = %#v\n   want = %#v", result, tt.expected)
			}
		})
	}

	// Cases where we assert key substrings (the full output is verbose).
	substr := []struct {
		name           string
		input          string
		mustContain    []string
		mustNotContain []string
	}{
		{
			name:        "inline multi-line comment between code",
			input:       "MATCH /* x */ (n) RETURN n",
			mustContain: []string{"\x1b[90m/* x */\x1b[0m", "\x1b[35mMATCH\x1b[0m", "\x1b[35mRETURN\x1b[0m"},
		},
		{
			name:        "unterminated multi-line comment colors to end of line",
			input:       "MATCH /* oops",
			mustContain: []string{"\x1b[90m/* oops\x1b[0m", "\x1b[35mMATCH\x1b[0m"},
		},
		{
			name:           "slashes inside a string are not treated as a comment",
			input:          `WHERE n.name = "http://x"`,
			mustContain:    []string{"\x1b[36m\"http://x\"\x1b[0m"},
			mustNotContain: []string{"\x1b[90m//"},
		},
	}
	for _, tt := range substr {
		t.Run(tt.name, func(t *testing.T) {
			result := string(h.Paint([]rune(tt.input), 0))
			for _, s := range tt.mustContain {
				if !strings.Contains(result, s) {
					t.Errorf("Paint() = %#v\n   missing %#v", result, s)
				}
			}
			for _, s := range tt.mustNotContain {
				if strings.Contains(result, s) {
					t.Errorf("Paint() = %#v\n   should not contain %#v", result, s)
				}
			}
		})
	}
}

// TestHighlightLineBlockCommentState mirrors how multi-line input mode paints
// each entered line separately: a /* */ comment whose body spans several lines
// must stay dimmed on every line, not just the opening one.
func TestHighlightLineBlockCommentState(t *testing.T) {
	// Line 1 opens a block comment that does not close on this line.
	line1, in1 := highlightLineState("/* open", false)
	if !in1 {
		t.Fatalf("expected to remain inside a block comment after %q", "/* open")
	}
	if line1 != "\x1b[90m/* open\x1b[0m" {
		t.Errorf("line1 = %#v, want the whole line dimmed", line1)
	}

	// Line 2 continues the comment, closes it, then has real code that should
	// be colorized as code (not dimmed).
	line2, in2 := highlightLineState("still in comment */ RETURN n", in1)
	if in2 {
		t.Errorf("expected the block comment to close on line2, but it stayed open")
	}
	if !strings.Contains(line2, "\x1b[90mstill in comment */\x1b[0m") {
		t.Errorf("line2 = %#v\n   missing dimmed comment body up to the closing */", line2)
	}
	if !strings.Contains(line2, "\x1b[35mRETURN\x1b[0m") {
		t.Errorf("line2 = %#v\n   missing colorized RETURN after the comment closed", line2)
	}

	// A line fully inside an unterminated comment stays dimmed and keeps the
	// state open.
	line3, in3 := highlightLineState("entirely inside", true)
	if !in3 {
		t.Errorf("expected state to stay open for a line with no closing */")
	}
	if line3 != "\x1b[90mentirely inside\x1b[0m" {
		t.Errorf("line3 = %#v, want the whole line dimmed", line3)
	}
}

// TestSyntaxHighlighterPaintHonorsBlockCommentState verifies that Paint (the
// method readline calls on every keystroke to render the line being edited)
// uses the highlighter's carry-over state. This is what dims a continuation
// line live, while typing, rather than only after it is submitted.
func TestSyntaxHighlighterPaintHonorsBlockCommentState(t *testing.T) {
	h := &syntaxHighlighter{}

	// Not inside a comment: a bare line paints as code.
	if got := string(h.Paint([]rune("RETURN n"), 0)); !strings.Contains(got, "\x1b[35mRETURN\x1b[0m") {
		t.Errorf("Paint(%q) = %#v, want RETURN colorized as a keyword", "RETURN n", got)
	}

	// Inside an open block comment (as the shell sets after an unterminated
	// opening line): the same line is dimmed as comment body, not code.
	h.inBlockComment = true
	got := string(h.Paint([]rune("RETURN n"), 0))
	if !strings.Contains(got, "\x1b[90mRETURN n\x1b[0m") {
		t.Errorf("Paint(%q) with open block comment = %#v, want the line dimmed", "RETURN n", got)
	}
	if strings.Contains(got, "\x1b[35mRETURN\x1b[0m") {
		t.Errorf("Paint(%q) with open block comment = %#v, should not colorize RETURN as code", "RETURN n", got)
	}
}

func TestExecuteMacro(t *testing.T) {
	// Create a new MacroManager
	mm := NewMacroManager()

	// Add a test macro
	testMacro := &Macro{
		Name:        "testMacro",
		Args:        []string{"arg1"},
		Statements:  []string{"MATCH (n:$arg1) RETURN n"},
		Description: "Test macro",
	}
	mm.AddMacro(testMacro, false)

	// Set the global macroManager to our test instance
	macroManager = mm

	tests := []struct {
		name           string
		macroName      string
		args           []string
		expectedResult string
		expectError    bool
	}{
		{
			name:           "Macro not found",
			macroName:      "nonExistentMacro",
			args:           []string{},
			expectedResult: "",
			expectError:    true,
		},
		{
			name:           "Incorrect argument count",
			macroName:      "testMacro",
			args:           []string{},
			expectedResult: "",
			expectError:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := executeMacro(":" + tt.macroName + " " + strings.Join(tt.args, " "))

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected an error, but got none")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if result != tt.expectedResult {
					t.Errorf("Expected result %q, but got %q", tt.expectedResult, result)
				}
			}
		})
	}
}

// listRelationshipRules and describeRelationshipRule are stubs (relationship
// rules were part of the deleted Kubernetes-specific Tier 1 execution
// engine) — both now always return an error until a real provider exists.
func Test_listRelationshipRules(t *testing.T) {
	if _, err := listRelationshipRules(); err == nil {
		t.Error("listRelationshipRules() expected an error (no provider configured), got nil")
	}
}

func Test_describeRelationshipRule(t *testing.T) {
	if _, err := describeRelationshipRule("anything"); err == nil {
		t.Error("describeRelationshipRule() expected an error (no provider configured), got nil")
	}
}

// getCurrentContextFromConfig no longer reads kubeconfig (the Kubernetes
// provider is gone) — it's a stub that always returns empty values so the
// shell still starts and renders its prompt.
func TestGetCurrentContextFromConfigStub(t *testing.T) {
	gotContext, gotNs, err := getCurrentContextFromConfig()
	if err != nil {
		t.Fatalf("getCurrentContextFromConfig() returned error: %v", err)
	}
	if gotContext != "" || gotNs != "" {
		t.Errorf("getCurrentContextFromConfig() = (%q, %q), want (\"\", \"\")", gotContext, gotNs)
	}
}
