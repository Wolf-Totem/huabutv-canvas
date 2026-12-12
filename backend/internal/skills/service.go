package skills

import (
	"context"
	"strings"
	"sync"

	"huabutv/backend/internal/repository"
)

const (
	defaultSkillBrandName   = "画布APP"
	builtinBrandPlaceholder = "{{brandName}}"
)

// Service 是技能域入口。组合根注入仓库、数据目录和后台循环，禁止 import internal/service。
type Service struct {
	repo          *repository.Repository
	dataDir       string
	runWorkerLoop func(func(context.Context)) bool
	brandName     func() string
}

func New(repo *repository.Repository, dataDir string, runWorkerLoop func(func(context.Context)) bool) *Service {
	if runWorkerLoop == nil {
		runWorkerLoop = func(func(context.Context)) bool { return false }
	}
	return &Service{repo: repo, dataDir: dataDir, runWorkerLoop: runWorkerLoop}
}

// WithBrandName 注入动态品牌名解析器；内置技能在渲染与同步时读取最新站点品牌，不写死。
func (s *Service) WithBrandName(resolver func() string) *Service {
	if s != nil {
		s.brandName = resolver
	}
	return s
}

func (s *Service) resolveBrandName() string {
	if s != nil && s.brandName != nil {
		if value := strings.TrimSpace(s.brandName()); value != "" {
			return value
		}
	}
	return defaultSkillBrandName
}

func (s *Service) renderBrandText(text string) string {
	if !strings.Contains(text, builtinBrandPlaceholder) {
		return text
	}
	return strings.ReplaceAll(text, builtinBrandPlaceholder, s.resolveBrandName())
}

func (s *Service) renderBuiltinSkillText(sourceType string, text string) string {
	if sourceType != "builtin" || text == "" {
		return text
	}
	brand := s.resolveBrandName()
	rendered := strings.ReplaceAll(text, builtinBrandPlaceholder, brand)
	if strings.Contains(rendered, "影策") {
		rendered = strings.ReplaceAll(rendered, "影策", brand)
	}
	return rendered
}

type builtinSkillTemplate struct {
	Name        string
	Description string
	Author      string
	Instruction string
}

var builtinSkillTemplates = sync.OnceValues(func() (map[string]builtinSkillTemplate, error) {
	packages, err := loadBuiltinSkillPackagesFromFS(builtinSkillFiles, nil)
	if err != nil {
		return nil, err
	}
	templates := make(map[string]builtinSkillTemplate, len(packages))
	for _, item := range packages {
		templates[item.skill.ID] = builtinSkillTemplate{
			Name:        item.skill.Name,
			Description: item.skill.Description,
			Author:      item.skill.AuthorName,
			Instruction: item.skill.Instruction,
		}
	}
	return templates, nil
})

func (s *Service) resolveBuiltinSkillDisplay(skillID, sourceType string, adminInfoEdited bool, name, description, author string) (string, string, string) {
	if sourceType != "builtin" {
		return name, description, author
	}
	if !adminInfoEdited {
		if templates, err := builtinSkillTemplates(); err == nil {
			if tmpl, ok := templates[skillID]; ok {
				name = s.renderBrandText(tmpl.Name)
				description = s.renderBrandText(tmpl.Description)
				if tmpl.Author != "" {
					author = s.renderBrandText(tmpl.Author)
				}
				return name, description, author
			}
		}
	}
	return s.renderBuiltinSkillText(sourceType, name), s.renderBuiltinSkillText(sourceType, description), s.renderBuiltinSkillText(sourceType, author)
}

func (s *Service) resolveBuiltinSkillInstruction(skillID, sourceType string, adminContentEdited bool, instruction string) string {
	if sourceType != "builtin" {
		return instruction
	}
	if !adminContentEdited {
		if templates, err := builtinSkillTemplates(); err == nil {
			if tmpl, ok := templates[skillID]; ok {
				return s.renderBrandText(tmpl.Instruction)
			}
		}
	}
	return s.renderBuiltinSkillText(sourceType, instruction)
}
