// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"regexp"
)

// Azure NetApp Files (Microsoft.NetApp, 2026-08-01; docs/plan.md f93), as
// far as the fake models it. Each rule is one the spec states:
//
//   - a capacity pool's size is in 1 TiB chunks (a multiple of
//     1099511627776 bytes, at least one) and it has a serviceLevel (400);
//   - a volume has a creationToken (its export path), a usageThreshold of
//     50 GiB to 100 TiB (a large volume, isLargeVolume, up to 2400 TiB) and
//     a subnetId (400), and the subnet exists (404);
//   - a backup names the volume it backs up (volumeResourceId, 400), which
//     exists (404).
//
// Not modelled: the subnet's delegation to Microsoft.NetApp/volumes, a
// pool's size covering its volumes, service levels' throughput, quotas,
// Active Directory joins, replication, snapshots being taken by a policy,
// backups being taken, a bucket's credentials (a POST), and the error
// codes (the fake's own).
var (
	netAppPool   = regexp.MustCompile(`(?i)/providers/microsoft\.netapp/netappaccounts/[^/]+/capacitypools/[^/]+$`)
	netAppVolume = regexp.MustCompile(`(?i)/providers/microsoft\.netapp/netappaccounts/[^/]+/capacitypools/[^/]+/volumes/[^/]+$`)
	netAppBackup = regexp.MustCompile(`(?i)/providers/microsoft\.netapp/netappaccounts/[^/]+/backupvaults/[^/]+/backups/[^/]+$`)
)

const tebibyte = 1 << 40

// checkNetApp refuses a pool, volume or backup the rules above do not
// allow; code is "" when it is allowed or id is none of them.
func (a *ARM) checkNetApp(id string, body map[string]any) (status int, code, message string) {
	props, _ := body["properties"].(map[string]any)
	bad := func(msg string) (int, string, string) { return http.StatusBadRequest, "InvalidParameter", msg }
	switch {
	case netAppPool.MatchString(id):
		size, _ := props["size"].(float64)
		if size < tebibyte || int64(size)%tebibyte != 0 {
			return bad("A capacity pool's size is a multiple of 1 TiB (1099511627776 bytes), at least one.")
		}
		if stringOf(props["serviceLevel"]) == "" {
			return bad("A capacity pool has a serviceLevel.")
		}
	case netAppVolume.MatchString(id):
		if stringOf(props["creationToken"]) == "" {
			return bad("A volume has a creationToken.")
		}
		quota, _ := props["usageThreshold"].(float64)
		most := float64(100 * tebibyte)
		if large, _ := props["isLargeVolume"].(bool); large {
			most = 2400 * tebibyte
		}
		if quota < 50*(1<<30) || quota > most {
			return bad("A volume's usageThreshold is 50 GiB to 100 TiB (a large volume's up to 2400 TiB).")
		}
		subnet := stringOf(props["subnetId"])
		if subnet == "" {
			return bad("A volume has a subnetId.")
		}
		if !a.exists(subnet) {
			return http.StatusNotFound, "SubnetNotFound", "The subnet " + subnet + " was not found."
		}
	case netAppBackup.MatchString(id):
		volume := stringOf(props["volumeResourceId"])
		if volume == "" {
			return bad("A backup names its volumeResourceId.")
		}
		if !a.exists(volume) {
			return http.StatusNotFound, "ResourceNotFound", "The volume " + volume + " was not found."
		}
	}
	return 0, "", ""
}
