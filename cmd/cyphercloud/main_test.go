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
	homeDir := t.TempDir()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=" + testName}, args...)...)
	cmd.Env = append(os.Environ(), envVar+"=1", "HOME="+homeDir, "USERPROFILE="+homeDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && allowNonZeroExit {
			// A non-zero exit is expected here: newExecutor() always errors
			// (no cloud provider exists yet — see cmd/cyphercloud/api.go) and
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
	checkOutput(t, stdout, "Use \"cyphercloud [command] --help\" for more information about a command.", "Execute()", false)
}

func TestMainHelper(t *testing.T) {
	if os.Getenv("TEST_MAIN") != "1" {
		return
	}
	main()
}

func TestCyphernetesShellNoFlag(t *testing.T) {
	// newExecutor() always errors until a cloud is configured (see
	// cmd/cyphercloud/api.go), so the shell never reaches initAndRunShell —
	// it prints the executor error and returns instead. The helper still
	// prints shellPrompt() itself afterward, independent of what Run did.
	stdout, _ := runTestCommand(t, "TestCyphernetesShellNoFlagHelper", "TEST_SHELL_NO_FLAG", false)
	checkOutput(t, stdout, "Error creating executor: no cloud configured", "\"cyphernetes shell\"", false)
	checkPrompt(t, stdout, "\\033\\[32mcyphercloud »\\033\\[0m ", "\"cyphernetes shell\"")
}

func TestCyphernetesShellNoFlagHelper(t *testing.T) {
	if os.Getenv("TEST_SHELL_NO_FLAG") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "shell"}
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
	// newExecutor() always errors (see TestCyphernetesShellNoFlag).
	stdout, _ := runTestCommand(t, "TestCyphernetesShellNoColorFlagHelper", "TEST_SHELL_NO_COLOR", false)
	checkOutput(t, stdout, "Error creating executor: no cloud configured", "\"cyphernetes shell --no-color\"", false)
	checkPrompt(t, stdout, "cyphercloud » ", "\"cyphernetes shell --no-color\"")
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
	// newExecutor() always errors (see TestCyphernetesShellNoFlag), and the
	// query command's Run calls os.Exit(1) directly on that error — so this
	// subprocess legitimately exits non-zero.
	stdout, stderr := runTestCommand(t, "TestCyphernetesQueryQuietModeHelper", "TEST_CYPHERNETES_QUERY_QUIET_MODE", true)
	checkOutput(t, stdout, "Initializing relationships", "\"cyphernetes query 'match (p:pod) return p'\"", true)
	checkOutput(t, stderr, "no cloud configured", "\"cyphernetes query 'match (p:pod) return p'\"", false)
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
	checkOutput(t, stdout, "CypherCloud dev\nLicense: Apache 2.0\nSource: https://github.com/TrimTechBr/cyphercloud\n", "\"cyphercloud --version\"", false)
}

func TestCyphernetesVersionHelper(t *testing.T) {
	if os.Getenv("TEST_CYPHERNETES_VERSION") != "1" {
		return
	}
	os.Args = []string{"cyphernetes", "--version"}
	main()
}
