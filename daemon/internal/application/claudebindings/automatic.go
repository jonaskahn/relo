// Automatic mappings keep native Claude choices on matching subscription models.
package claudebindings

import (
	"strings"

	"github.com/jonaskahn/relo/internal/catalog"
)

func automaticTarget(snapshot *catalog.Snapshot, nativeID string) *TargetOption {
	if snapshot == nil || validID(NormalizeID(nativeID)) != nil {
		return nil
	}
	for _, host := range snapshot.Providers {
		if host.TemplateID != catalog.ClaudeSubscriptionTemplate {
			continue
		}
		for _, model := range snapshot.Models(host.ID) {
			if NormalizeID(model.UpstreamID) != NormalizeID(nativeID) && NormalizeID(model.ID) != NormalizeID(nativeID) {
				continue
			}
			if snapshot.ConfiguredSkipReason(model) != "" {
				continue
			}
			return &TargetOption{
				Target: Target{Kind: TargetModel, ProviderID: host.ID, ModelID: model.ID},
				Label:  labelOr(host.Label, host.ID) + " / " + labelOr(model.Name, model.ID),
			}
		}
	}
	return nil
}

func resolveAutomatic(document Document, snapshot *catalog.Snapshot, model string) Resolution {
	if !document.Automatic {
		return Resolution{}
	}
	target := automaticTarget(snapshot, model)
	if target == nil {
		return Resolution{}
	}
	var window *int64
	if catalog.HasMillionContextSuffix(strings.ToLower(model)) {
		million := int64(catalog.MillionContext)
		window = &million
	}
	return Resolution{
		Matched: true, Rewrite: catalog.AnthropicModelAlias(target.ProviderID, target.ModelID, window),
		Direction: DirectionReplace, OnFailure: OnFailureNone, Reason: ReasonAutomatic, Target: &target.Target,
	}
}
