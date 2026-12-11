// What proxy mode adds to Claude Code's model picker, and the cache it drops
// when that changes.
package platform

import (
	"github.com/jonaskahn/relo/internal/adapters/codingclients"
	"github.com/jonaskahn/relo/internal/adapters/proxy"
	appintegration "github.com/jonaskahn/relo/internal/application/integration"
	"github.com/jonaskahn/relo/internal/catalog"
)

// proxyCatalogRows omits subscription duplicates from the additions to the native picker.
func proxyCatalogRows(models func() []appintegration.ModelRef, modelsCatalog *catalog.Catalog) func() []proxy.CatalogRow {
	return func() []proxy.CatalogRow {
		var snapshot *catalog.Snapshot
		if modelsCatalog != nil {
			snapshot, _ = modelsCatalog.Snapshot()
		}
		listed := models()
		rows := make([]proxy.CatalogRow, 0, len(listed))
		for _, model := range listed {
			if snapshot != nil {
				if target, found := snapshot.ResolveClientID(model.ID); found && target.GroupID == "" && snapshot.ClaudeSubscription(target.ProviderID) {
					continue
				}
			}
			ref := clientModelRefs([]appintegration.ModelRef{model})[0]
			row := proxy.CatalogRow{ID: codingclients.PickerID(ref), Name: codingclients.ConfigDisplayName(ref)}
			if model.ContextWindow != nil {
				row.ContextWindow = *model.ContextWindow
			}
			rows = append(rows, row)
		}
		return rows
	}
}
