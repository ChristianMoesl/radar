package jira

import (
	"context"
	"encoding/json"
	"go.yaml.in/yaml/v3"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"radar/internal/config"
	"radar/internal/integration"
	"radar/internal/integration/contracttest"
	"radar/internal/linking"
	"radar/internal/protocol"
)

func TestInformationalIssueSourceRefContract(t *testing.T) {
	value := jiraIssueWithType("XYZ-7", "Epic", "Open")
	observation := informationalObservation(Config{BaseURL: "https://jira.example.test"}, value, issueMention{Key: "XYZ-7", TaskID: 42})
	contracttest.AssertValidSourceRefs(t, "jira", []protocol.SourceRef{observation.Ref})
}

func TestCollectFetchesUnassignedTitleReferenceAsInformational(t *testing.T) {
	var requests []searchRequest
	var requestsMu sync.Mutex
	server := jiraSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/search/jql" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var request searchRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		requestsMu.Lock()
		requests = append(requests, request)
		requestsMu.Unlock()
		if strings.HasPrefix(request.JQL, "key IN") {
			_ = json.NewEncoder(w).Encode(searchResponse{Issues: []issue{jiraIssueWithType("XYZ-7", "Epic", "Open")}})
			return
		}
		_ = json.NewEncoder(w).Encode(searchResponse{})
	})
	defer server.Close()
	configureJiraSource(t, server.URL, `{}`)

	result := NewSource().Collect(context.Background(), jiraCollectRequest([]protocol.Task{{ID: 42, Title: "Investigate xyz-7 rollout"}}))
	if !result.Complete || len(result.Observations) != 1 {
		t.Fatalf("result = %+v", result)
	}
	got := result.Observations[0]
	if got.TargetTaskID != 42 || got.Ref.Role != protocol.SourceRefRoleInformational || got.Ref.ID != "jira:mention:42:XYZ-7" {
		t.Fatalf("observation = %+v", got)
	}
	if got.Signal != "" || got.Ref.Signal != "" || got.Ref.CanonicalKey != "" || len(got.Ref.LinkingKeys) != 0 {
		t.Fatalf("informational authority leaked: %+v", got)
	}
	if got.Ref.Metadata["issue_type"] != "Epic" || got.Ref.EntityID != "jira:issue:XYZ-7" {
		t.Fatalf("reference = %+v", got.Ref)
	}
	requestsMu.Lock()
	defer requestsMu.Unlock()
	if len(requests) != 2 || !containsJQL(requests, `key IN ("XYZ-7")`) {
		t.Fatalf("requests = %+v", requests)
	}
}

func TestCollectMakesConfiguredTitleReferenceAuthoritative(t *testing.T) {
	server := jiraSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		var request searchRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(request.JQL, "key IN") {
			_ = json.NewEncoder(w).Encode(searchResponse{Issues: []issue{jiraIssueWithType("XYZ-7", " Service Request ", "In Progress")}})
			return
		}
		_ = json.NewEncoder(w).Encode(searchResponse{})
	})
	defer server.Close()
	configureJiraSource(t, server.URL, `{authoritative_issue_types: [service request]}`)

	result := NewSource().Collect(context.Background(), jiraCollectRequest([]protocol.Task{{ID: 3, Title: "XYZ-7 rollout"}}))
	if len(result.Observations) != 1 {
		t.Fatalf("observations = %+v", result.Observations)
	}
	got := result.Observations[0]
	if got.TargetTaskID != 3 || got.Ref.Role != protocol.SourceRefRoleAuthoritative || got.Signal != integration.SignalInProgress {
		t.Fatalf("observation = %+v", got)
	}
	if got.Ref.CanonicalKey != "jira:issue:XYZ-7" || len(got.Ref.LinkingKeys) != 1 || got.Ref.LinkingKeys[0] != "mark:XYZ-7" {
		t.Fatalf("linking = %+v", got.Ref)
	}
}

func TestCollectIncludesAssignedStoriesByDefault(t *testing.T) {
	server := jiraSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		var request searchRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		want := `assignee = currentUser() AND statusCategory != Done AND issuetype IN ("Story", "Task", "Bug", "Sub-task") ORDER BY updated DESC`
		if request.JQL != want {
			t.Errorf("JQL = %q, want %q", request.JQL, want)
		}
		_ = json.NewEncoder(w).Encode(searchResponse{Issues: []issue{jiraIssueWithType("ABC-123", "Story", "In Review")}})
	})
	defer server.Close()
	configureJiraSource(t, server.URL, `{}`)

	result := NewSource().Collect(context.Background(), jiraCollectRequest(nil))
	if !result.Complete || len(result.Observations) != 1 {
		t.Fatalf("result = %+v", result)
	}
	got := result.Observations[0]
	if got.Ref.Role != protocol.SourceRefRoleAuthoritative || got.Signal != integration.SignalInProgress || got.Ref.CanonicalKey != "jira:issue:ABC-123" {
		t.Fatalf("observation = %+v", got)
	}
}

func TestCollectDeduplicatesAssignedTitleReference(t *testing.T) {
	var requests []searchRequest
	var requestsMu sync.Mutex
	server := jiraSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		var request searchRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		requestsMu.Lock()
		requests = append(requests, request)
		requestsMu.Unlock()
		_ = json.NewEncoder(w).Encode(searchResponse{Issues: []issue{jiraIssueWithType("XYZ-7", "Task", "Open")}})
	})
	defer server.Close()
	configureJiraSource(t, server.URL, `{}`)

	result := NewSource().Collect(context.Background(), jiraCollectRequest([]protocol.Task{{ID: 5, Title: "XYZ-7 rollout"}}))
	if len(result.Observations) != 1 || result.Observations[0].TargetTaskID != 5 {
		t.Fatalf("observations = %+v", result.Observations)
	}
	requestsMu.Lock()
	defer requestsMu.Unlock()
	if len(requests) != 2 || !containsJQL(requests, `key IN ("XYZ-7")`) {
		t.Fatalf("requests = %+v, want assigned and batched title searches", requests)
	}
}

func TestCollectKeepsOtherReferencesAndPreviousMissingReference(t *testing.T) {
	server := jiraSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		var request searchRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(request.JQL, "key IN") {
			_ = json.NewEncoder(w).Encode(searchResponse{Issues: []issue{jiraIssueWithType("XYZ-2", "Epic", "Open")}})
			return
		}
		_ = json.NewEncoder(w).Encode(searchResponse{})
	})
	defer server.Close()
	configureJiraSource(t, server.URL, `{}`)
	previousRef := protocol.SourceRef{ID: "jira:mention:9:XYZ-1", EntityID: "jira:issue:XYZ-1", Source: "jira", Kind: "issue", Role: protocol.SourceRefRoleInformational, Title: "XYZ-1 Existing", Metadata: map[string]string{"key": "XYZ-1"}}
	previous := []protocol.Task{{ID: 9, Title: "Compare XYZ-1 and XYZ-2", SourceRefs: []protocol.SourceRef{previousRef}}}

	result := NewSource().Collect(context.Background(), jiraCollectRequest(previous))
	if result.Complete || result.SourceStatus.Status != "error" || !strings.Contains(result.SourceStatus.Detail, "1 issue references unavailable") {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Observations) != 2 {
		t.Fatalf("observations = %+v, want XYZ-2 and preserved XYZ-1", result.Observations)
	}
	ids := []string{result.Observations[0].Ref.ID, result.Observations[1].Ref.ID}
	if !contains(ids, "jira:mention:9:XYZ-1") || !contains(ids, "jira:mention:9:XYZ-2") {
		t.Fatalf("observation IDs = %+v", ids)
	}
}

func TestCollectBoundsTitleReferenceFetches(t *testing.T) {
	requestedKeys := make([]string, 0)
	server := jiraSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		var request searchRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(request.JQL, "key IN") {
			_ = json.NewEncoder(w).Encode(searchResponse{})
			return
		}
		for i := 1; i <= maxDiscoveredIssues; i++ {
			requestedKeys = append(requestedKeys, "XYZ-"+strconv.Itoa(i))
		}
		issues := make([]issue, 0, len(requestedKeys))
		for _, key := range requestedKeys {
			issues = append(issues, jiraIssueWithType(key, "Epic", "Open"))
		}
		_ = json.NewEncoder(w).Encode(searchResponse{Issues: issues})
	})
	defer server.Close()
	configureJiraSource(t, server.URL, `{authoritative_issue_types: []}`)
	titles := make([]string, 0, maxDiscoveredIssues+1)
	for i := 1; i <= maxDiscoveredIssues+1; i++ {
		titles = append(titles, "XYZ-"+strconv.Itoa(i))
	}

	result := NewSource().Collect(context.Background(), jiraCollectRequest([]protocol.Task{{ID: 1, Title: strings.Join(titles, " ")}}))
	if result.Complete || len(requestedKeys) != maxDiscoveredIssues || len(result.Observations) != maxDiscoveredIssues {
		t.Fatalf("requested=%d observations=%d result=%+v", len(requestedKeys), len(result.Observations), result)
	}
	if requestedKeys[0] != "XYZ-1" || requestedKeys[len(requestedKeys)-1] != "XYZ-50" || !strings.Contains(result.SourceStatus.Detail, "truncated") {
		t.Fatalf("request bounds/status = %+v / %+v", requestedKeys, result.SourceStatus)
	}
}

func TestDiscoverIssueMentionsUsesSourceTitlesAndStableOrder(t *testing.T) {
	tasks := []protocol.Task{{
		ID: 12, Title: "Compare XYZ-2 then XYZ-1",
		SourceRefs: []protocol.SourceRef{
			{Source: "jira", Kind: "issue", Title: "XYZ-99 Jira supplied"},
			{Source: "github", Kind: "pull_request", Title: "Also XYZ-3"},
		},
	}}
	mentions := discoverIssueMentions(tasks, linking.NewMarkMatcher([]string{"XYZ"}), false)
	keys := make([]string, 0, len(mentions))
	for _, mention := range mentions {
		keys = append(keys, mention.Key)
	}
	if !reflect.DeepEqual(keys, []string{"XYZ-2", "XYZ-1", "XYZ-3"}) {
		t.Fatalf("keys = %+v", keys)
	}
}

func TestDiscoverIssueMentionsRespectsProviderOwnedReferences(t *testing.T) {
	task := protocol.Task{ID: 12, Title: "ABC-1 base issue", SourceRefs: []protocol.SourceRef{
		{Source: "github", Kind: "pull_request", Role: protocol.SourceRefRoleAuthoritative,
			Title: "ABC-1 base issue", LinkingKeys: []string{"mark:ABC-2", "mark:XYZ-9"},
			Metadata: map[string]string{"body": "ABC-1", "commit_marks": "ABC-1"}},
		{Source: "jira", Kind: "issue", Role: protocol.SourceRefRoleAuthoritative, Title: "ABC-99", LinkingKeys: []string{"mark:ABC-99"}},
	}}
	mentions := discoverIssueMentions([]protocol.Task{task}, linking.NewMarkMatcher([]string{"ABC"}), false)
	if !reflect.DeepEqual(mentions, []issueMention{{Key: "ABC-2", TaskID: 12, Order: 0, DiscoveryOnly: true}}) {
		t.Fatalf("provider's branch ownership was undone by display text: %+v", mentions)
	}
	// A body/commit-only mark is already part of the provider's facts. Jira can
	// fetch that exact issue on the next poll without searching arbitrary text.
	task.SourceRefs = task.SourceRefs[:1]
	task.SourceRefs[0].Title = "No issue in the title"
	task.SourceRefs[0].LinkingKeys = []string{"mark:ABC-3"}
	mentions = discoverIssueMentions([]protocol.Task{task}, linking.NewMarkMatcher([]string{"ABC"}), false)
	if len(mentions) != 1 || mentions[0].Key != "ABC-3" {
		t.Fatalf("lost body/commit discovery: %+v", mentions)
	}
}

func jiraSourceServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
}

func configureJiraSource(t *testing.T, apiURL, jiraYAML string) {
	t.Helper()
	installTWGFixture(t, apiURL)
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	path := filepath.Join(configHome, "radar", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	var user map[string]any
	if err := yaml.Unmarshal([]byte(jiraYAML), &user); err != nil {
		t.Fatal(err)
	}
	user["base_url"] = "https://jira.example.test"
	user["cloud_id"] = "cloud-fixture"
	user["profile"] = "radar"
	user["account_id"] = "fixture-account"
	data, _ := json.Marshal(map[string]any{"linking_mark_prefixes": []string{"XYZ"}, "jira": user})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func jiraCollectRequest(previous []protocol.Task) integration.CollectRequest {
	return integration.CollectRequest{
		Previous: previous, LinkingMarks: linking.NewMarkMatcher([]string{"XYZ"}),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func jiraIssueWithType(key, issueType, status string) issue {
	value := jiraIssueWithStatus(key, status)
	value.Fields.IssueType = &struct {
		Name string `json:"name"`
	}{Name: issueType}
	if strings.EqualFold(status, "Done") {
		value.Fields.Status.StatusCategory = &struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		}{Key: "done", Name: "Done"}
	}
	return value
}

func containsJQL(requests []searchRequest, want string) bool {
	for _, request := range requests {
		if request.JQL == want {
			return true
		}
	}
	return false
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestDiscoverFallbackWithoutSelectingThePRTask(t *testing.T) {
	previous := []protocol.Task{{ID: 8, SourceRefs: []protocol.SourceRef{{
		Source: "github", Role: protocol.SourceRefRoleAuthoritative,
		Branch: "ABC-1-work", LinkingKeys: []string{"mark:ABC-1"}, FallbackLinkTarget: "jira:issue:ABC-2",
	}}}}
	marks := linking.NewMarkMatcher([]string{"ABC"})
	want := []issueMention{{Key: "ABC-1", TaskID: 8, DiscoveryOnly: true}, {Key: "ABC-2", Order: 1}}
	if got := discoverIssueMentions(previous, marks, true); !reflect.DeepEqual(got, want) {
		t.Fatalf("fallback must be discoverable without targeting the PR task: %+v", got)
	}
	if got := discoverIssueMentions(previous, marks, false); !reflect.DeepEqual(got, []issueMention{{Key: "ABC-1", TaskID: 8, DiscoveryOnly: true}}) {
		t.Fatalf("disabled config still discovers an old fallback: %+v", got)
	} else {
		observation := authoritativeObservation(config.Default().Jira, Config{}, jiraIssueWithType("ABC-1", "Task", "Open"), got[0], marks)
		if observation.TargetTaskID != 0 {
			t.Fatal("cached GitHub mark selected a Jira owner before qualification")
		}
	}
}
