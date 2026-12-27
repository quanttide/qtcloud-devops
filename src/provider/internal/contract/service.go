package contract

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
)

// DefaultKey 是契约在持久层的默认对象键。
const DefaultKey = "contract.yaml"

// Service 读取并下发契约（quanttide-core storage 的对象面）。
type Service struct {
	st  storage.Storage
	key string
}

// NewService 构造服务；key 为空时用 DefaultKey。
func NewService(st storage.Storage, key string) *Service {
	key = strings.TrimPrefix(strings.TrimSpace(key), "/")
	if key == "" {
		key = DefaultKey
	}
	return &Service{st: st, key: key}
}

// Routes 返回契约路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET /contract
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-contract", Method: "GET", Path: "/contract", Handler: s.handleGet},
	}
}

// Register 在 mux 上挂载契约路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	c, err := s.Load()
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "契约不存在")
			return
		}
		writeError(w, http.StatusBadGateway, "contract_unavailable", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

// Load 从持久层读取契约原文并解析；每次请求都读（改契约 = 传对象，不发镜像）。
func (s *Service) Load() (*Contract, error) {
	raw, err := s.st.GetObject(s.key)
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

// Parse 解析契约 YAML：解析出结构、收集未知键路径（写入 Warnings）、校验枚举值。
func Parse(raw []byte) (*Contract, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("contract: 解析契约失败: %w", err)
	}
	c := Contract{Scopes: []Scope{}}
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("contract: 解析契约失败: %w", err)
	}
	if c.Scopes == nil {
		c.Scopes = []Scope{}
	}
	if warnings := unknownKeys(&doc); len(warnings) > 0 {
		c.Warnings = warnings
	}
	if err := validate(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// keySchema 描述契约允许的 YAML 键树：nil 叶子表示已到字段值，子映射继续下钻。
type keySchema map[string]any

var (
	triggerSchema      = keySchema{"status": nil}
	releaseStageSchema = keySchema{"changelog": nil, "pre_publish": nil, "trigger": triggerSchema}
	scopeSchema        = keySchema{
		"dir": nil, "language": nil, "framework": nil, "build_tool": nil, "registry": nil,
		"release": releaseStageSchema, "test_threshold": nil, "ci_workflow": nil,
	}
	contractSchema = keySchema{
		"stages": keySchema{
			"build":   keySchema{"command": nil},
			"test":    keySchema{"command": nil, "threshold": nil},
			"release": releaseStageSchema,
		},
		"platform": keySchema{"source_control": nil, "pipeline": nil, "artifact_registry": nil},
		"sources": keySchema{
			"version": keySchema{"type": nil, "path": nil},
			"release": keySchema{"type": nil},
		},
		"scopes": nil, // 键是动态 scope 名，按 scopeSchema 单独下钻
	}
)

// unknownKeys 收集 YAML 文档中未在契约结构中的键路径（点分路径，如 scopes.cli.relase）。
func unknownKeys(doc *yaml.Node) []string {
	node := doc
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil
		}
		node = node.Content[0]
	}
	var out []string
	walkMapping(node, contractSchema, "", &out)
	return out
}

func walkMapping(node *yaml.Node, schema keySchema, prefix string, out *[]string) {
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		if prefix == "" && key == "scopes" {
			walkScopes(node.Content[i+1], out)
			continue
		}
		sub, ok := schema[key]
		if !ok {
			*out = append(*out, path)
			continue
		}
		if subSchema, ok := sub.(keySchema); ok {
			walkMapping(node.Content[i+1], subSchema, path, out)
		}
	}
}

func walkScopes(node *yaml.Node, out *[]string) {
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		walkMapping(node.Content[i+1], scopeSchema, "scopes."+node.Content[i].Value, out)
	}
}

// validate 校验契约枚举值：非法枚举视为契约不可用（HTTP 502）；缺省值由消费方（CLI）解释。
func validate(c *Contract) error {
	if c.Sources.Release != nil {
		switch c.Sources.Release.Type {
		case "", ReleaseSourceTag, ReleaseSourceRelease:
		default:
			return fmt.Errorf("contract: sources.release.type 非法: %q（允许 tag / release）", c.Sources.Release.Type)
		}
	}
	if err := validateTrigger("stages.release.trigger.status", c.Stages.Release.Trigger); err != nil {
		return err
	}
	for _, sc := range c.Scopes {
		if sc.Release != nil {
			if err := validateTrigger("scopes."+sc.Name+".release.trigger.status", sc.Release.Trigger); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateTrigger(path string, trigger *ReleaseTrigger) error {
	if trigger == nil {
		return nil
	}
	switch trigger.Status {
	case "", TriggerStatusStaged, TriggerStatusPublished:
		return nil
	}
	return fmt.Errorf("contract: %s 非法: %q（允许 staged / published）", path, trigger.Status)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteError(w, httpx.Nested, status, code, message)
}
