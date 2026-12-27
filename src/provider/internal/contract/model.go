// Package contract 提供 qtcloud-devops 契约的读取与下发。
//
// 契约文件（原仓库 `.quanttide/devops/contract.yaml`）的正本在云端 OSS，
// provider 通过 quanttide-core 的 storage 对象面读取并解析为 JSON 下发；
// 改契约 = 传对象，不发镜像版本。
package contract

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// Contract 是 qtcloud-devops 契约，四维结构对齐 quanttide-devops toolkit：
// Stage（时序）/ Platform（载体）/ Source（事实源）/ Scope（边界）。
type Contract struct {
	Stages   Stages   `json:"stages" yaml:"stages"`
	Platform Platform `json:"platform" yaml:"platform"`
	Sources  Sources  `json:"sources" yaml:"sources"`
	Scopes   []Scope  `json:"scopes"`
	// Warnings 是解析时收集到的未知 YAML 键路径（如 stages.test.threshhold）；
	// 只经 GET /contract 返回，不对应 YAML 字段。
	Warnings []string `json:"warnings,omitempty" yaml:"-"`
}

// 契约枚举值（sources.release.type / stages.release.trigger.status）。
const (
	ReleaseSourceTag     = "tag"
	ReleaseSourceRelease = "release"
)

const (
	TriggerStatusStaged    = "staged"
	TriggerStatusPublished = "published"
)

// Stages 是生命周期阶段配置。
type Stages struct {
	Build   StageBuild   `json:"build" yaml:"build"`
	Test    StageTest    `json:"test" yaml:"test"`
	Release StageRelease `json:"release" yaml:"release"`
}

// StageBuild 是构建阶段配置。
type StageBuild struct {
	Command string `json:"command,omitempty" yaml:"command"`
}

// StageTest 是测试阶段配置。
type StageTest struct {
	Command   string  `json:"command,omitempty" yaml:"command"`
	Threshold float64 `json:"threshold" yaml:"threshold"`
}

// StageRelease 是发布阶段配置。
type StageRelease struct {
	Changelog  string          `json:"changelog,omitempty" yaml:"changelog"`
	PrePublish []string        `json:"pre_publish,omitempty" yaml:"pre_publish"`
	Trigger    *ReleaseTrigger `json:"trigger,omitempty" yaml:"trigger"`
}

// ReleaseTrigger 是发布阶段触发条件配置：发布记录处于指定状态时触发 CI
// （status: staged | published；缺省值由消费方解释）。
type ReleaseTrigger struct {
	Status string `json:"status,omitempty" yaml:"status"`
}

// Platform 是外部治理载体配置。
type Platform struct {
	SourceControl    string `json:"source_control,omitempty" yaml:"source_control"`
	Pipeline         string `json:"pipeline,omitempty" yaml:"pipeline"`
	ArtifactRegistry string `json:"artifact_registry,omitempty" yaml:"artifact_registry"`
}

// Sources 是事实源配置。
type Sources struct {
	Version VersionSource  `json:"version" yaml:"version"`
	Release *ReleaseSource `json:"release,omitempty" yaml:"release"`
}

// VersionSource 是版本号来源配置（YAML 键为 type）。
type VersionSource struct {
	Type string `json:"type,omitempty" yaml:"type"`
	Path string `json:"path,omitempty" yaml:"path"`
}

// ReleaseSource 是发布记录事实源配置：type 为 tag（以 Git tag 为准，默认）或
// release（以 provider 发布记录为准）。
type ReleaseSource struct {
	Type string `json:"type,omitempty" yaml:"type"`
}

// Scope 是一个作用域配置（YAML 中为 scopes.<name>）。
type Scope struct {
	Name          string        `json:"name"`
	Dir           string        `json:"dir" yaml:"dir"`
	Language      string        `json:"language,omitempty" yaml:"language"`
	Framework     string        `json:"framework,omitempty" yaml:"framework"`
	BuildTool     string        `json:"build_tool,omitempty" yaml:"build_tool"`
	Registry      string        `json:"registry,omitempty" yaml:"registry"`
	Release       *StageRelease `json:"release,omitempty" yaml:"release"`
	TestThreshold *float64      `json:"test_threshold,omitempty" yaml:"test_threshold"`
	CIWorkflow    string        `json:"ci_workflow,omitempty" yaml:"ci_workflow"`
}

// UnmarshalYAML 将 YAML 的 scopes 映射（name → 配置）转为有序数组，
// 与量潮契约模型的序列化形状一致（Scope 带 name 字段），并保留声明顺序。
func (c *Contract) UnmarshalYAML(value *yaml.Node) error {
	type rawContract struct {
		Stages   Stages    `yaml:"stages"`
		Platform Platform  `yaml:"platform"`
		Sources  Sources   `yaml:"sources"`
		Scopes   yaml.Node `yaml:"scopes"`
	}
	var raw rawContract
	if err := value.Decode(&raw); err != nil {
		return err
	}
	c.Stages = raw.Stages
	c.Platform = raw.Platform
	c.Sources = raw.Sources
	c.Scopes = []Scope{}
	if raw.Scopes.Kind == 0 {
		return nil
	}
	if raw.Scopes.Kind != yaml.MappingNode {
		return fmt.Errorf("contract: scopes 应为映射")
	}
	for i := 0; i+1 < len(raw.Scopes.Content); i += 2 {
		name := raw.Scopes.Content[i].Value
		var sc Scope
		if err := raw.Scopes.Content[i+1].Decode(&sc); err != nil {
			return fmt.Errorf("contract: 解析 scope %q 失败: %w", name, err)
		}
		sc.Name = name
		c.Scopes = append(c.Scopes, sc)
	}
	return nil
}
