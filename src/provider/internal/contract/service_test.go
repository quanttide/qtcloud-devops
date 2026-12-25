package contract

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
)

const sampleYAML = `# qtcloud-devops 契约配置
stages:
  build:
    command: cargo build --release
  test:
    command: cargo test
    threshold: 70
  release:
    changelog: CHANGELOG.md

platform:
  source_control: github
  pipeline: github_actions
  artifact_registry: github_releases

sources:
  version:
    type: cargo

scopes:
  cli:
    dir: src/cli
    language: rust
    framework: clap
    build_tool: cargo
    registry: crates
    test_threshold: 90
    ci_workflow: release-cli
  provider:
    dir: src/provider
    language: go
    framework: net/http
    build_tool: go
    registry: github_releases
    test_threshold: 80
    ci_workflow: provider-ci
  studio:
    dir: src/studio
    language: dart
    framework: flutter
    build_tool: flutter
    registry: pubdev
    ci_workflow: release-studio
  site:
    dir: src/site
    language: typescript
    framework: react
    build_tool: vite
    ci_workflow: deploy-site
`

// ═══════════════════════════════════════════════════════════════════════
// 纯函数：YAML 解析
// ═══════════════════════════════════════════════════════════════════════

func TestParseSample(t *testing.T) {
	c, err := Parse([]byte(sampleYAML))
	if err != nil {
		t.Fatalf("Parse 出错: %v", err)
	}
	if c.Stages.Build.Command != "cargo build --release" {
		t.Errorf("build.command = %q", c.Stages.Build.Command)
	}
	if c.Stages.Test.Command != "cargo test" || c.Stages.Test.Threshold != 70 {
		t.Errorf("test = %+v", c.Stages.Test)
	}
	if c.Stages.Release.Changelog != "CHANGELOG.md" {
		t.Errorf("release.changelog = %q", c.Stages.Release.Changelog)
	}
	if c.Platform.SourceControl != "github" || c.Platform.Pipeline != "github_actions" ||
		c.Platform.ArtifactRegistry != "github_releases" {
		t.Errorf("platform = %+v", c.Platform)
	}
	if c.Sources.Version.Type != "cargo" {
		t.Errorf("sources.version = %+v", c.Sources.Version)
	}
	if len(c.Scopes) != 4 {
		t.Fatalf("scopes 数 = %d, 期望 4", len(c.Scopes))
	}
	// scopes 映射转数组时保留声明顺序。
	wantNames := []string{"cli", "provider", "studio", "site"}
	for i, name := range wantNames {
		if c.Scopes[i].Name != name {
			t.Errorf("scopes[%d].name = %q, 期望 %q", i, c.Scopes[i].Name, name)
		}
	}
	provider := c.Scopes[1]
	if provider.Dir != "src/provider" || provider.Language != "go" ||
		provider.Framework != "net/http" || provider.BuildTool != "go" ||
		provider.Registry != "github_releases" || provider.CIWorkflow != "provider-ci" {
		t.Errorf("provider scope = %+v", provider)
	}
	if provider.TestThreshold == nil || *provider.TestThreshold != 80 {
		t.Errorf("provider.test_threshold = %v", provider.TestThreshold)
	}
	if c.Scopes[0].TestThreshold == nil || *c.Scopes[0].TestThreshold != 90 {
		t.Errorf("cli.test_threshold = %v", c.Scopes[0].TestThreshold)
	}
}

func TestParseEmptyScopes(t *testing.T) {
	c, err := Parse([]byte("stages:\n  test:\n    threshold: 80\n"))
	if err != nil {
		t.Fatalf("Parse 出错: %v", err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	scopes, ok := body["scopes"].([]any)
	if !ok || len(scopes) != 0 {
		t.Errorf("空 scopes 应序列化为 []，得到 %v", body["scopes"])
	}
}

func TestParseScopeReleaseOverride(t *testing.T) {
	y, err := Parse([]byte(`scopes:
  cli:
    dir: src/cli
    release:
      changelog: src/cli/CHANGELOG.md
      pre_publish:
        - cargo publish
`))
	if err != nil {
		t.Fatalf("Parse 出错: %v", err)
	}
	if len(y.Scopes) != 1 || y.Scopes[0].Release == nil {
		t.Fatalf("应解析出 scope 的 release 覆盖: %+v", y.Scopes)
	}
	rel := y.Scopes[0].Release
	if rel.Changelog != "src/cli/CHANGELOG.md" || len(rel.PrePublish) != 1 || rel.PrePublish[0] != "cargo publish" {
		t.Errorf("release = %+v", rel)
	}
}

func TestParseInvalidYAML(t *testing.T) {
	if _, err := Parse([]byte("scopes: [bad")); err == nil {
		t.Fatal("非法 YAML 应报错")
	}
}

// ═══════════════════════════════════════════════════════════════════════
// HTTP：GET /contract
// ═══════════════════════════════════════════════════════════════════════

func newTestService(t *testing.T, yaml string) (*Service, func()) {
	t.Helper()
	dir := t.TempDir()
	if yaml != "" {
		if err := os.WriteFile(filepath.Join(dir, DefaultKey), []byte(yaml), 0o644); err != nil {
			t.Fatalf("写契约文件失败: %v", err)
		}
	}
	st, err := storage.New(storage.Config{Driver: "file", Path: dir})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	return NewService(st, ""), func() { _ = st.Close() }
}

func doContractRequest(t *testing.T, s *Service, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	s.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestGetContract(t *testing.T) {
	s, cleanup := newTestService(t, sampleYAML)
	defer cleanup()

	rec := doContractRequest(t, s, http.MethodGet, "/contract")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /contract = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var c Contract
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if c.Stages.Test.Threshold != 70 || len(c.Scopes) != 4 {
		t.Errorf("契约 = %+v", c)
	}
	if c.Scopes[1].Name != "provider" || c.Scopes[1].CIWorkflow != "provider-ci" {
		t.Errorf("provider scope = %+v", c.Scopes[1])
	}
}

func TestGetContractNotFound(t *testing.T) {
	s, cleanup := newTestService(t, "")
	defer cleanup()

	rec := doContractRequest(t, s, http.MethodGet, "/contract")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /contract = %d, 期望 404（body: %s）", rec.Code, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != "not_found" {
		t.Errorf("404 响应 = %q", rec.Body.String())
	}
}

func TestGetContractInvalidContent(t *testing.T) {
	s, cleanup := newTestService(t, "scopes: [bad")
	defer cleanup()

	rec := doContractRequest(t, s, http.MethodGet, "/contract")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("GET /contract = %d, 期望 502（body: %s）", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, `"code":"contract_unavailable"`) {
		t.Errorf("502 响应 = %q", body)
	}
}

func TestContractMethodNotAllowed(t *testing.T) {
	s, cleanup := newTestService(t, sampleYAML)
	defer cleanup()

	if rec := doContractRequest(t, s, http.MethodPost, "/contract"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /contract = %d, 期望 405", rec.Code)
	}
}
