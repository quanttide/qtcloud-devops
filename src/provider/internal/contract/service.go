package contract

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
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

// Register 在 mux 上挂载契约路由（路径直挂，不带 /api 前缀）：
//
//	GET /contract
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /contract", s.handleGet)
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

// Parse 解析契约 YAML。
func Parse(raw []byte) (*Contract, error) {
	c := Contract{Scopes: []Scope{}}
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("contract: 解析契约失败: %w", err)
	}
	if c.Scopes == nil {
		c.Scopes = []Scope{}
	}
	return &c, nil
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteError(w, httpx.Nested, status, code, message)
}
