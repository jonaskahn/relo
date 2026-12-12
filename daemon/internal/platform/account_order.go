// Manual account routing resumes from the stored connection choice at startup.
package platform

import (
	"github.com/jonaskahn/relo/internal/account"
	"github.com/jonaskahn/relo/internal/catalog"
)

func restoreManualOrders(models *catalog.Catalog, pools *account.Manager) {
	snapshot, found := models.Snapshot()
	if !found {
		return
	}
	for _, provider := range snapshot.Providers {
		pools.GetPool(provider.ID).SetQuotaPolicy(provider.QuotaSwitchPercent, provider.QuotaSoftLimitAction)
		if provider.PoolStrategy == account.StrategyManualOrder {
			pools.GetPool(provider.ID).SetStrategy(&account.ManualOrderStrategy{})
		}
	}
}
