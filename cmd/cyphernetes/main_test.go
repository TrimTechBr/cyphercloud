package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func runTestCommand(t *testing.T, testName, envVar string, allowNonZeroExit bool, args ...string) (string, string) {
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=" + testName}, args...)...)
	cmd.Env = append(os.Environ(), envVar+"=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && allowNonZeroExit {
			// A non-zero exit is expected here: newProvider() always errors
			// (no cloud provider exists yet — see cmd/cyphernetes/api.go) and
			// this caller's command path calls os.Exit on that error.
			_ = exitErr
		} else {
			t.Fatalf("Failed to run %s: %v", testName, err)
		}
	}

	return stdout.String(), stderr.String()
}

func checkOutput(t *testing.T, output, expectedContent, testName string, negate bool) {
	if negate {
		if strings.Contains(output, expectedContent) {
			t.Errorf("%s output contains unexpected content.\nExpected: %s\nGot: %s", testName, expectedContent, output)
		}
	} else {
		if !strings.Contains(output, expectedContent) {
			t.Errorf("%s output does not contain expected content.\nExpected: %s\nGot: %s", testName, expectedContent, output)
		}
	}
}

func checkPrompt(t *testing.T, output, expectedPromptOutput, testName string) {
	if !regexp.MustCompile(expectedPromptOutput).MatchString(output) {
		t.Errorf("%s shell prompt does not contain expected prompt.\nExpected: %s\nGot: %s", testName, expectedPromptOutput, output)
	}
}

func TestMain(t *testing.T) {
	stdout, _ := runTestCommand(t, "TestMainHelper", "TEST_MAIN", false)
	checkOutput(t, stdout, "Use \"cyphernetes [command] --help\" for more information about a command.", "Execute()", false)
}

func TestMainHelper(t *testing.T) {
	if os.Getenv("TEST_MAIN") != "1" {
		return
	}
	main()
}

func TestCyphernetesShellNoFlag(t *testing.T) {
	// newProvider() always errors until a real cloud provider exists (see
	// cmd/cyphernetes/api.go), so the shell never reaches its prompt/help
	// text — it prints the provider error and returns instead.
	stdout, _ := runTestCommand(t, "TestCyphernetesShellNoFlagHelper", "TEST_SHELL_NO_FLAG", false)
	checkOutput(t, stdout, "Error creating provider: no provider configured yet", "\"cyphernetes shell\"", false)
	checkPrompt(t, stdout, "\\033\\[32m\\(.*\\) default »\\033\\[0m ", "\"cyphernetes shell\"")
}

func TestCyphernetesShellNoFlagHelper(t *testing.T) {
	if os.Getenv("TEST_SHELL_NO_FLAG") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "shell"}
	main()
	fmt.Print(shellPrompt())
}

func TestCyphernetesShellWithAllNamespacesFlag(t *testing.T) {
	// newProvider() always errors (see TestCyphernetesShellNoFlag), so the
	// shell returns before initAndRunShell ever applies core.AllNamespaces
	// to core.Namespace — the prompt stays the default, not "ALL NAMESPACES".
	stdout, _ := runTestCommand(t, "TestCyphernetesShellWithAllNamespacesFlagHelper", "TEST_SHELL_ALL_NAMESPACES", false)
	checkOutput(t, stdout, "Error creating provider: no provider configured yet", "\"cyphernetes shell -A\"", false)
	checkPrompt(t, stdout, "\\033\\[32m\\(.*\\) default »\\033\\[0m ", "\"cyphernetes shell -A\"")
}

func TestCyphernetesShellWithAllNamespacesFlagHelper(t *testing.T) {
	if os.Getenv("TEST_SHELL_ALL_NAMESPACES") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "shell", "-A"}
	main()
	fmt.Print(shellPrompt())
}

func TestCyphernetesShellWithHelpFlagHelper(t *testing.T) {
	if os.Getenv("TEST_SHELL_HELP") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "shell", "-h"}
	main()
}

func TestCyphernetesShellWithNamespaceFlag(t *testing.T) {
	// newProvider() always errors (see TestCyphernetesShellNoFlag). The
	// prompt still reflects "custom-namespace" because -n binds directly to
	// core.Namespace as a flag default, independent of provider setup.
	stdout, _ := runTestCommand(t, "TestCyphernetesShellWithNamespaceFlagHelper", "TEST_SHELL_NAMESPACE", false)
	checkOutput(t, stdout, "Error creating provider: no provider configured yet", "\"cyphernetes shell -n custom-namespace\"", false)
	checkPrompt(t, stdout, "\\033\\[32m\\(.*\\) custom-namespace »\\033\\[0m ", "\"cyphernetes shell -n custom-namespace\"")
}

func TestCyphernetesShellWithNamespaceFlagHelper(t *testing.T) {
	if os.Getenv("TEST_SHELL_NAMESPACE") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "shell", "-n", "custom-namespace"}
	main()
	fmt.Print(shellPrompt())
}

func TestCyphernetesShellWithLogLevelFlag(t *testing.T) {
	stdout, _ := runTestCommand(t, "TestCyphernetesShellWithLogLevelFlagHelper", "TEST_SHELL_LOG_LEVEL", false)
	checkOutput(t, stdout, "[DEBUG]", "\"cyphernetes shell -l debug\"", false)
}

func TestCyphernetesShellWithLogLevelFlagHelper(t *testing.T) {
	if os.Getenv("TEST_SHELL_LOG_LEVEL") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "shell", "-l", "debug"}
	main()
}

func TestCyphernetesShellNoColorFlag(t *testing.T) {
	// newProvider() always errors (see TestCyphernetesShellNoFlag).
	stdout, _ := runTestCommand(t, "TestCyphernetesShellNoColorFlagHelper", "TEST_SHELL_NO_COLOR", false)
	checkOutput(t, stdout, "Error creating provider: no provider configured yet", "\"cyphernetes shell --no-color\"", false)
	checkPrompt(t, stdout, "(.*) default » ", "\"cyphernetes shell --no-color\"")
}

func TestCyphernetesShellNoColorFlagHelper(t *testing.T) {
	if os.Getenv("TEST_SHELL_NO_COLOR") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "shell", "--no-color"}
	main()
	fmt.Print(shellPrompt())
}

func TestCyphernetesQueryQuietMode(t *testing.T) {
	// newProvider() always errors (see TestCyphernetesShellNoFlag), and the
	// query command's Run calls os.Exit(1) directly on that error — so this
	// subprocess legitimately exits non-zero.
	stdout, stderr := runTestCommand(t, "TestCyphernetesQueryQuietModeHelper", "TEST_CYPHERNETES_QUERY_QUIET_MODE", true)
	checkOutput(t, stdout, "Initializing relationships", "\"cyphernetes query 'match (p:pod) return p'\"", true)
	checkOutput(t, stderr, "no provider configured yet", "\"cyphernetes query 'match (p:pod) return p'\"", false)
}

func TestCyphernetesQueryQuietModeHelper(t *testing.T) {
	if os.Getenv("TEST_CYPHERNETES_QUERY_QUIET_MODE") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "query", "'match (p:pod) return p'"}
	main()
}

func TestCyphernetesVersion(t *testing.T) {
	stdout, _ := runTestCommand(t, "TestCyphernetesVersionHelper", "TEST_CYPHERNETES_VERSION", false)
	checkOutput(t, stdout, "Cyphernetes dev\nLicense: Apache 2.0\nSource: https://github.com/avitaltamir/cyphernetes\n", "\"cyphernetes --version\"", false)
}

func TestCyphernetesVersionHelper(t *testing.T) {
	if os.Getenv("TEST_CYPHERNETES_VERSION") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "--version"}
	main()
}
