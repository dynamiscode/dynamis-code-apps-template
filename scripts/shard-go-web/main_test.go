package main

import (
	"regexp"
	"strings"
	"testing"
)

const okSummary = "ok  \texample.com/dynamis-code/apps-template/internal/uiapi\t1.015s\n"

func TestShardPatterns(t *testing.T) {
	patterns, err := shardPatterns(strings.NewReader("TestRouter\nTestRoute\nTestÜber2\n" + okSummary))
	if err != nil {
		t.Fatal(err)
	}
	reordered, err := shardPatterns(strings.NewReader("TestÜber2\nTestRoute\nTestRouter\n" + okSummary))
	if err != nil || patterns != reordered {
		t.Fatalf("discovery order changed filters: %v, %v, error %v", patterns, reordered, err)
	}

	matched := make(map[string]int)
	for _, pattern := range patterns {
		filter := regexp.MustCompile(pattern)
		count := 0
		for _, name := range []string{"TestRoute", "TestRouter", "TestÜber2"} {
			if filter.MatchString(name) {
				matched[name]++
				count++
			}
		}
		if count == 0 {
			t.Fatalf("empty shard: %s", pattern)
		}
		for _, name := range []string{"Test", "TestRouterMore", "TestRouteNew", "PrefixTestRoute", "TestÜber25"} {
			if filter.MatchString(name) {
				t.Errorf("filter %s unexpectedly selects %s", pattern, name)
			}
		}
	}
	for _, name := range []string{"TestRoute", "TestRouter", "TestÜber2"} {
		if matched[name] != 1 {
			t.Errorf("%s matched %d shards, want 1", name, matched[name])
		}
	}
}

func TestShardPatternsRejectInvalidDiscovery(t *testing.T) {
	for _, tc := range []struct{ name, input string }{
		{"empty", ""},
		{"summary only", okSummary},
		{"one test", "TestFirst\n" + okSummary},
		{"missing summary", "TestFirst\nTestSecond\n"},
		{"unrelated package", "TestFirst\nTestSecond\nok  \texample.com/project/internal/other\t1.015s\n"},
		{"malformed name", "TestFirst\nTestSecond\nTest.*\n" + okSummary},
		{"not a test entry point", "TestFirst\nTestSecond\nTesthelper\n" + okSummary},
		{"subtest", "TestFirst\nTestSecond\nTestSecond/child\n" + okSummary},
		{"duplicate", "TestFirst\nTestSecond\nTestFirst\n" + okSummary},
		{"trailing output", "TestFirst\nTestSecond\n" + okSummary + "TestThird\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patterns, err := shardPatterns(strings.NewReader(tc.input))
			if err == nil || patterns != [2]string{} {
				t.Fatalf("got filters %q and error %v; want no filters and an error", patterns, err)
			}
		})
	}
}
