package mapplanner

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/maptemplate"
)

// NewPlannerChainByTemplateName は levels の絵 templateName でプランナーチェーンを作成する
func NewPlannerChainByTemplateName(templateName string, seed uint64) (*PlannerChain, error) {
	templateLoader, err := maptemplate.FacilityTemplates()
	if err != nil {
		return nil, fmt.Errorf("template registration error: %w", err)
	}

	template, _, resolvedMap, err := templateLoader.LoadTemplateByName(templateName, seed)
	if err != nil {
		return nil, fmt.Errorf("template load error: %w", err)
	}

	chain, err := NewTemplatePlannerChain(template, resolvedMap, seed)
	if err != nil {
		return nil, err
	}

	return chain, nil
}
