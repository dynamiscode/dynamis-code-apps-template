package main

import (
	"bufio"
	"fmt"
	"go/token"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// One unit is a typical fixture setup (~6.5s). Keep only outliers from
// https://github.com/dynamiscode/dynamis-code-apps-template/actions/runs/50518580859.
var weights = map[string]int{
	"TestAssistantPreferencesAndConversationModelRequireCSRFAndForwardSelection": 2,
	"TestFileCopyPendingLimitAndUnknown":                                         3,
	"TestFileVersionRecoveryActions":                                             2,
	"TestFileVersionsUploadAndErrors":                                            5,
	"TestFilesListContextListsGatesAndQuery":                                     2,
	"TestFilesListUploadAndErrors":                                               3,
	"TestInventoryProblemStatus":                                                 0,
	"TestMutationRequiresExactOrigin":                                            0,
	"TestNativeFileVersionUploadRequiresFormCSRF":                                2,
	"TestOIDCBeginUnknownProviderFailsClosed":                                    0,
	"TestOIDCBeginWithoutRegistryFailsClosed":                                    0,
	"TestPermissionMatrixRoutesRegisteredInRootAndScaffold":                      0,
	"TestPostgresTableScopedAuthorization":                                       0,
	"TestServiceCredentialRequiredAndResponsesArePrivate":                        0,
	"TestSettingsLandingReportsAIFeatureWhenComposed":                            2,
	"TestTransactionSettingsUncomposedAndDisabled":                               2,
	"TestWorkspaceAISettingsErrorMappingAndUnavailableWhenOmitted":               2,
	"TestWorkspaceAISkillsOwnerOnlyExplicitSaveAndStale":                         2,
	"TestWorkspaceExportDownloadErrorsAndUnconfigured":                           4,
}

var summary = regexp.MustCompile(`^ok[ \t]+[^ \t]+/internal/uiapi[ \t]+[0-9]+\.[0-9]+s$`)

type testCase struct {
	name   string
	weight int
}

func shardPatterns(discovery io.Reader) ([2]string, error) {
	var patterns [2]string
	var tests []testCase
	seen := make(map[string]bool)
	complete := false
	scan := bufio.NewScanner(discovery)
	for scan.Scan() {
		name := scan.Text()
		if complete {
			return patterns, fmt.Errorf("unexpected output after UI API discovery summary")
		}
		if summary.MatchString(name) {
			complete = true
			continue
		}
		suffix, ok := strings.CutPrefix(name, "Test")
		first, _ := utf8.DecodeRuneInString(suffix)
		if !ok || !token.IsIdentifier(name) || unicode.IsLower(first) {
			return patterns, fmt.Errorf("invalid top-level test name on discovery line %d", len(tests)+1)
		}
		if seen[name] {
			return patterns, fmt.Errorf("duplicate discovered test %s", name)
		}
		seen[name] = true
		weight, known := weights[name]
		if !known {
			weight = 1
		}
		tests = append(tests, testCase{name: name, weight: weight})
	}
	if err := scan.Err(); err != nil {
		return patterns, fmt.Errorf("read UI API test discovery: %w", err)
	}
	if !complete || len(tests) < len(patterns) {
		return patterns, fmt.Errorf("UI API discovery must finish successfully and list at least two tests")
	}

	slices.SortFunc(tests, func(a, b testCase) int {
		if a.weight != b.weight {
			return b.weight - a.weight
		}
		return strings.Compare(a.name, b.name)
	})
	var names [2][]string
	load := [2]int{12, 0} // Shard 0 also runs the other web packages and tagged OIDC (~82s).
	for i, test := range tests {
		shard := 0
		if load[1] < load[0] {
			shard = 1
		}
		if i == len(tests)-1 && len(names[1-shard]) == 0 {
			shard = 1 - shard
		}
		names[shard] = append(names[shard], test.name)
		load[shard] += test.weight
	}
	for i, group := range names {
		// Match the whole top-level name without a slash filter, so subtests all run.
		patterns[i] = "^(" + strings.Join(group, "|") + ")$"
	}
	return patterns, nil
}

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "0" && os.Args[1] != "1") {
		fmt.Fprintln(os.Stderr, "usage: shard-go-web 0|1 < go-test-list")
		os.Exit(2)
	}
	patterns, err := shardPatterns(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(patterns[os.Args[1][0]-'0'])
}
