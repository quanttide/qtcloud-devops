package registry

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/repo"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// 关联集合名（与各实体包中的 Collection 常量保持一致；registry 位于依赖底层，
// 不能反向导入这些包，故在此以字面量引用）。
const (
	collectionPlans        = "plans"
	collectionReleases     = "releases"
	collectionRevisions    = "revisions"
	collectionArtifacts    = "artifacts"
	collectionUseCases     = "use_cases"
	collectionDeployments  = "deployments"
	collectionDependencies = "dependencies"
	collectionAudits       = "audits"
)

// legacyDefaultRepo 是 release / audit 等记录缺省仓库名：
// 未声明 repo 的存量记录按它读取。
const legacyDefaultRepo = "qtcloud-devops"

// rawRecord 是跨集合同步 / 检查使用的通用 JSON 对象；用 RawMessage 保留其余字段原样。
type rawRecord = map[string]json.RawMessage

// blockerSet 收集关联记录阻碍项（去重后排序输出）。
type blockerSet struct {
	seen map[string]struct{}
}

func newBlockerSet() *blockerSet {
	return &blockerSet{seen: make(map[string]struct{})}
}

func (b *blockerSet) add(kind, id string) {
	entry := strings.TrimSpace(kind + " " + id)
	b.seen[entry] = struct{}{}
}

func (b *blockerSet) list() []string {
	out := make([]string, 0, len(b.seen))
	for k := range b.seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func rawString(rec rawRecord, key string) string {
	raw, ok := rec[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

func rawSetString(rec rawRecord, key, value string) {
	b, _ := json.Marshal(value)
	rec[key] = b
}

func rawArray(rec rawRecord, key string) ([]rawRecord, error) {
	raw, ok := rec[key]
	if !ok || len(raw) == 0 {
		return nil, nil
	}
	var arr []rawRecord
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, err
	}
	return arr, nil
}

func rawSetArray(rec rawRecord, key string, arr []rawRecord) {
	b, _ := json.Marshal(arr)
	rec[key] = b
}

// rawRepoOr 读取记录的 repo 字段；缺省（存量记录）时返回 fallback。
func rawRepoOr(rec rawRecord, fallback string) string {
	if repoName := strings.TrimSpace(rawString(rec, "repo")); repoName != "" {
		return repoName
	}
	return fallback
}

// releaseScopeOf 推导 release 记录的 scope：显式 scope 优先，缺省按版本前缀 / 默认 scope 推导。
func releaseScopeOf(rec rawRecord, defaultScope string) string {
	if scope := strings.TrimSpace(rawString(rec, "scope")); scope != "" {
		return scope
	}
	return versiontag.ScopeOf(rawString(rec, "version"), defaultScope)
}

// rawCollection 构造跨集合检查 / 同步使用的通用集合仓储。
func (s *Service) rawCollection(name string) *repo.Collection[rawRecord] {
	return repo.NewCollection[rawRecord](s.st, name)
}

func (s *Service) listRaw(collection string) ([]rawRecord, error) {
	items, err := s.rawCollection(collection).List()
	if err != nil {
		return nil, err
	}
	out := make([]rawRecord, 0, len(items))
	for _, it := range items {
		out = append(out, *it)
	}
	return out, nil
}

// updateRaw 遍历集合并对命中的记录写回：mutate 返回 true 表示该记录发生变化。
func (s *Service) updateRaw(collection string, mutate func(rec rawRecord) (bool, error)) error {
	coll := s.rawCollection(collection)
	items, err := coll.List()
	if err != nil {
		return err
	}
	for _, it := range items {
		id := rawString(*it, "id")
		changed, err := mutate(*it)
		if err != nil {
			return err
		}
		if !changed {
			continue
		}
		if _, err := coll.Update(id, it); err != nil {
			return err
		}
	}
	return nil
}

// deleteRawWhere 删除集合中命中 predicate 的记录。
func (s *Service) deleteRawWhere(collection string, predicate func(rawRecord) bool) error {
	coll := s.rawCollection(collection)
	items, err := coll.List()
	if err != nil {
		return err
	}
	for _, it := range items {
		if !predicate(*it) {
			continue
		}
		if err := coll.Delete(rawString(*it, "id")); err != nil && !errors.Is(err, storage.ErrNotFound) {
			return err
		}
	}
	return nil
}

// repoBlockers 列出阻止删除 / 改名的仓库关联记录。
func (s *Service) repoBlockers(repoName string) ([]string, error) {
	blockers := newBlockerSet()

	scopes, err := s.scopes.List()
	if err != nil {
		return nil, err
	}
	for _, it := range scopes {
		if it.Repo == repoName {
			blockers.add("scope", it.Name)
		}
	}
	versions, err := s.versions.List()
	if err != nil {
		return nil, err
	}
	for _, it := range versions {
		if it.Repo == repoName {
			blockers.add("version", it.Scope+"/"+it.Version)
		}
	}
	releases, err := s.listRaw(collectionReleases)
	if err != nil {
		return nil, err
	}
	for _, rec := range releases {
		if rawRepoOr(rec, legacyDefaultRepo) == repoName {
			blockers.add("release", rawString(rec, "version"))
		}
	}
	for _, c := range []struct{ collection, label string }{
		{collectionPlans, "plan"},
		{collectionRevisions, "revision"},
		{collectionArtifacts, "artifact"},
		{collectionUseCases, "use-case"},
		{collectionDeployments, "deployment"},
	} {
		items, err := s.listRaw(c.collection)
		if err != nil {
			return nil, err
		}
		for _, rec := range items {
			if rawString(rec, "repo") == repoName {
				blockers.add(c.label, rawString(rec, "scope")+"/"+rawString(rec, "version"))
			}
		}
	}
	audits, err := s.listRaw(collectionAudits)
	if err != nil {
		return nil, err
	}
	for _, rec := range audits {
		if rawRepoOr(rec, legacyDefaultRepo) == repoName {
			blockers.add("audit", rawString(rec, "scope")+"/"+rawString(rec, "version"))
		}
	}
	dependencies, err := s.listRaw(collectionDependencies)
	if err != nil {
		return nil, err
	}
	for _, rec := range dependencies {
		if rawString(rec, "repo") == repoName {
			blockers.add("dependency", rawString(rec, "scope")+"/"+rawString(rec, "version"))
		}
		targets, err := rawArray(rec, "deps")
		if err != nil {
			return nil, err
		}
		for _, target := range targets {
			if rawString(target, "repo") == repoName {
				blockers.add("dependency target", rawString(target, "scope"))
			}
		}
	}
	return blockers.list(), nil
}

// scopeBlockers 列出阻止删除 scope 的关联记录（release / 账本证据 / 依赖 / 审计）。
func (s *Service) scopeBlockers(repoName, scopeName, defaultScope string) ([]string, error) {
	blockers := newBlockerSet()
	releases, err := s.listRaw(collectionReleases)
	if err != nil {
		return nil, err
	}
	for _, rec := range releases {
		if rawRepoOr(rec, legacyDefaultRepo) == repoName && releaseScopeOf(rec, defaultScope) == scopeName {
			blockers.add("release", rawString(rec, "version"))
		}
	}
	for _, c := range []struct{ collection, label string }{
		{collectionRevisions, "revision"},
		{collectionArtifacts, "artifact"},
		{collectionUseCases, "use-case"},
		{collectionDeployments, "deployment"},
		{collectionAudits, "audit"},
	} {
		items, err := s.listRaw(c.collection)
		if err != nil {
			return nil, err
		}
		for _, rec := range items {
			repoMatch := rawString(rec, "repo") == repoName
			if c.collection == collectionAudits && strings.TrimSpace(rawString(rec, "repo")) == "" {
				repoMatch = legacyDefaultRepo == repoName
			}
			if repoMatch && rawString(rec, "scope") == scopeName {
				blockers.add(c.label, rawString(rec, "version"))
			}
		}
	}
	dependencies, err := s.listRaw(collectionDependencies)
	if err != nil {
		return nil, err
	}
	for _, rec := range dependencies {
		if rawString(rec, "repo") == repoName && rawString(rec, "scope") == scopeName {
			blockers.add("dependency", rawString(rec, "version"))
		}
		targets, err := rawArray(rec, "deps")
		if err != nil {
			return nil, err
		}
		for _, target := range targets {
			if rawString(target, "repo") == repoName && rawString(target, "scope") == scopeName {
				blockers.add("dependency target",
					rawString(rec, "repo")+"/"+rawString(rec, "scope")+"/"+rawString(rec, "version"))
			}
		}
	}
	return blockers.list(), nil
}

// versionBlockers 列出阻止删除版本的关联记录。
func (s *Service) versionBlockers(repoName, scopeName, version, defaultScope string) ([]string, error) {
	blockers := newBlockerSet()
	releases, err := s.listRaw(collectionReleases)
	if err != nil {
		return nil, err
	}
	for _, rec := range releases {
		if rawRepoOr(rec, legacyDefaultRepo) != repoName {
			continue
		}
		if releaseScopeOf(rec, defaultScope) != scopeName {
			continue
		}
		if versiontag.Bare(rawString(rec, "version")) == version {
			blockers.add("release", rawString(rec, "version"))
		}
	}
	for _, c := range []struct{ collection, label string }{
		{collectionRevisions, "revision"},
		{collectionArtifacts, "artifact"},
		{collectionUseCases, "use-case"},
		{collectionDeployments, "deployment"},
		{collectionAudits, "audit"},
	} {
		items, err := s.listRaw(c.collection)
		if err != nil {
			return nil, err
		}
		for _, rec := range items {
			if rawString(rec, "repo") != repoName || rawString(rec, "scope") != scopeName {
				continue
			}
			if rawString(rec, "version") == version {
				blockers.add(c.label, version)
			}
		}
	}
	dependencies, err := s.listRaw(collectionDependencies)
	if err != nil {
		return nil, err
	}
	for _, rec := range dependencies {
		if rawString(rec, "repo") == repoName &&
			rawString(rec, "scope") == scopeName &&
			rawString(rec, "version") == version {
			blockers.add("dependency", version)
		}
		targets, err := rawArray(rec, "deps")
		if err != nil {
			return nil, err
		}
		for _, target := range targets {
			if rawString(target, "repo") == repoName &&
				rawString(target, "scope") == scopeName &&
				rawString(target, "version") == version {
				blockers.add("dependency target",
					rawString(rec, "repo")+"/"+rawString(rec, "scope")+"/"+rawString(rec, "version"))
			}
		}
	}
	return blockers.list(), nil
}

// syncRepoField 把简单集合中 repo == oldName 的记录改为 newName。
func (s *Service) syncRepoField(collection, oldName, newName string) error {
	return s.updateRaw(collection, func(rec rawRecord) (bool, error) {
		if rawString(rec, "repo") != oldName {
			return false, nil
		}
		rawSetString(rec, "repo", newName)
		return true, nil
	})
}

// syncRepoRename 把仓库改名后的 repo 引用同步到所有集合（含依赖目标）。
func (s *Service) syncRepoRename(oldName, newName string) error {
	for _, collection := range []string{
		CollectionScopes,
		CollectionVersions,
		collectionPlans,
		collectionRevisions,
		collectionArtifacts,
		collectionUseCases,
		collectionDeployments,
	} {
		if err := s.syncRepoField(collection, oldName, newName); err != nil {
			return err
		}
	}
	// release / audit 存量记录缺省 repo 按 legacyDefaultRepo 读取。
	for _, collection := range []string{collectionReleases, collectionAudits} {
		if err := s.updateRaw(collection, func(rec rawRecord) (bool, error) {
			if rawRepoOr(rec, legacyDefaultRepo) != oldName {
				return false, nil
			}
			rawSetString(rec, "repo", newName)
			return true, nil
		}); err != nil {
			return err
		}
	}
	return s.updateRaw(collectionDependencies, func(rec rawRecord) (bool, error) {
		changed := false
		if rawString(rec, "repo") == oldName {
			rawSetString(rec, "repo", newName)
			changed = true
		}
		targets, err := rawArray(rec, "deps")
		if err != nil {
			return false, err
		}
		targetChanged := false
		for _, target := range targets {
			if rawString(target, "repo") == oldName {
				rawSetString(target, "repo", newName)
				targetChanged = true
			}
		}
		if targetChanged {
			rawSetArray(rec, "deps", targets)
			changed = true
		}
		return changed, nil
	})
}

// syncScopeRename 把 scope 改名后的引用同步到 versions / plans / releases / 账本证据 /
// 依赖 / 审计；改名的是仓库默认 scope 时同步 repo.default_scope 与 release version 前缀。
func (s *Service) syncScopeRename(repoRec *Repo, oldScope, newScope string) error {
	repoName := repoRec.Name
	defaultScope := repoRec.DefaultScope
	newDefaultScope := defaultScope
	if oldScope == defaultScope {
		newDefaultScope = newScope
	}

	// versions / plans / artifacts / use_cases / deployments：top-level repo + scope。
	for _, collection := range []string{
		CollectionVersions,
		collectionPlans,
		collectionArtifacts,
		collectionUseCases,
		collectionDeployments,
	} {
		if err := s.updateRaw(collection, func(rec rawRecord) (bool, error) {
			if rawString(rec, "repo") != repoName || rawString(rec, "scope") != oldScope {
				return false, nil
			}
			rawSetString(rec, "scope", newScope)
			return true, nil
		}); err != nil {
			return err
		}
	}

	// 账本证据之一的 revision 还带有嵌套 scopes[].scope 对位。
	if err := s.updateRaw(collectionRevisions, func(rec rawRecord) (bool, error) {
		if rawString(rec, "repo") != repoName {
			return false, nil
		}
		changed := false
		if rawString(rec, "scope") == oldScope {
			rawSetString(rec, "scope", newScope)
			changed = true
		}
		refs, err := rawArray(rec, "scopes")
		if err != nil {
			return false, err
		}
		refChanged := false
		for _, ref := range refs {
			if rawString(ref, "scope") == oldScope {
				rawSetString(ref, "scope", newScope)
				refChanged = true
			}
		}
		if refChanged {
			rawSetArray(rec, "scopes", refs)
			changed = true
		}
		return changed, nil
	}); err != nil {
		return err
	}

	// release 记录同时带 scope 与 scope 前缀的 version，需要一起重写。
	if err := s.updateRaw(collectionReleases, func(rec rawRecord) (bool, error) {
		if rawRepoOr(rec, legacyDefaultRepo) != repoName {
			return false, nil
		}
		if releaseScopeOf(rec, defaultScope) != oldScope {
			return false, nil
		}
		rawSetString(rec, "scope", newScope)
		version := versiontag.ReleaseVersion(newScope, versiontag.Bare(rawString(rec, "version")), newDefaultScope)
		rawSetString(rec, "version", version)
		return true, nil
	}); err != nil {
		return err
	}

	// audit 存量记录缺省 repo 按 legacyDefaultRepo 读取。
	if err := s.updateRaw(collectionAudits, func(rec rawRecord) (bool, error) {
		repoMatch := rawString(rec, "repo") == repoName
		if strings.TrimSpace(rawString(rec, "repo")) == "" {
			repoMatch = legacyDefaultRepo == repoName
		}
		if !repoMatch || rawString(rec, "scope") != oldScope {
			return false, nil
		}
		rawSetString(rec, "scope", newScope)
		return true, nil
	}); err != nil {
		return err
	}

	// dependencies：源记录与依赖目标（可能来自其它 repo）的 scope 引用都要同步。
	if err := s.updateRaw(collectionDependencies, func(rec rawRecord) (bool, error) {
		changed := false
		if rawString(rec, "repo") == repoName && rawString(rec, "scope") == oldScope {
			rawSetString(rec, "scope", newScope)
			changed = true
		}
		targets, err := rawArray(rec, "deps")
		if err != nil {
			return false, err
		}
		targetChanged := false
		for _, target := range targets {
			if rawString(target, "repo") == repoName && rawString(target, "scope") == oldScope {
				rawSetString(target, "scope", newScope)
				targetChanged = true
			}
		}
		if targetChanged {
			rawSetArray(rec, "deps", targets)
			changed = true
		}
		return changed, nil
	}); err != nil {
		return err
	}

	if oldScope == defaultScope {
		repoRec.DefaultScope = newScope
		repoRec.UpdatedAt = s.now()
		if _, err := s.repos.Update(repoRec.ID, repoRec); err != nil {
			return err
		}
	}
	return nil
}

// deletePlansForScope 级联删除 scope 下全部版本规划。
func (s *Service) deletePlansForScope(repoName, scopeName string) error {
	return s.deleteRawWhere(collectionPlans, func(rec rawRecord) bool {
		return rawString(rec, "repo") == repoName && rawString(rec, "scope") == scopeName
	})
}

// deletePlanForVersion 级联删除指定版本的规划。
func (s *Service) deletePlanForVersion(repoName, scopeName, version string) error {
	return s.deleteRawWhere(collectionPlans, func(rec rawRecord) bool {
		return rawString(rec, "repo") == repoName &&
			rawString(rec, "scope") == scopeName &&
			rawString(rec, "version") == version
	})
}
