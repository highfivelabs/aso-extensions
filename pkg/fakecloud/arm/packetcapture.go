// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"regexp"
	"strings"
)

// Network Watcher packet captures (Microsoft.Network/networkWatchers/*/packetCaptures,
// API 2026-03-01; docs/plan.md f98), as far as the fake models them. Every
// rule is one the spec states:
//
//   - a capture has a target (required) that exists (404): a virtual
//     machine for targetType AzureVM (the default) or a scale set for
//     AzureVMSS (400);
//   - a scope (which scale set instances to capture) is for a scale set
//     target only (400);
//   - a capture has a storage location (required) with a storage account
//     (storageId), a file path or a local path (400), and a storage account
//     it names exists (404).
//
// Not modelled: the capture running (no packets, no file written, no
// queryStatus or stop), the Network Watcher agent on the target, the
// limits (bytes per packet, bytes per session, time limit) being applied,
// a second PUT of an existing capture (what Azure does with one is not
// stated; our kind PUTs once, docs/plan.md f98), and the error codes (the
// fake's own).
var (
	packetCapture = regexp.MustCompile(`(?i)/providers/microsoft\.network/networkwatchers/[^/]+/packetcaptures/[^/]+$`)
	pcVM          = regexp.MustCompile(`(?i)/providers/microsoft\.compute/virtualmachines/[^/]+$`)
	pcScaleSet    = regexp.MustCompile(`(?i)/providers/microsoft\.compute/virtualmachinescalesets/[^/]+$`)
	pcStorage     = regexp.MustCompile(`(?i)/providers/microsoft\.storage/storageaccounts/[^/]+$`)
)

// checkPacketCapture refuses a packet capture the rules above do not allow;
// code is "" when it is allowed or id is not a packet capture.
func (a *ARM) checkPacketCapture(id string, body map[string]any) (status int, code, message string) {
	if !packetCapture.MatchString(id) {
		return 0, "", ""
	}
	props, _ := body["properties"].(map[string]any)
	target, _ := props["target"].(string)
	if target == "" {
		return http.StatusBadRequest, "PacketCaptureTargetRequired", "A packet capture needs a target."
	}
	targetType, _ := props["targetType"].(string)
	switch {
	case targetType == "" || strings.EqualFold(targetType, "AzureVM"):
		if !pcVM.MatchString(target) {
			return http.StatusBadRequest, "InvalidPacketCaptureTarget", "A packet capture of targetType AzureVM targets a virtual machine, not " + target + "."
		}
		if _, ok := props["scope"]; ok {
			return http.StatusBadRequest, "InvalidPacketCaptureScope", "A scope is for a scale set target (targetType AzureVMSS) only."
		}
	case strings.EqualFold(targetType, "AzureVMSS"):
		if !pcScaleSet.MatchString(target) {
			return http.StatusBadRequest, "InvalidPacketCaptureTarget", "A packet capture of targetType AzureVMSS targets a scale set, not " + target + "."
		}
	default:
		return http.StatusBadRequest, "InvalidPacketCaptureTargetType", "A packet capture's targetType is AzureVM or AzureVMSS, not " + targetType + "."
	}
	if !a.exists(target) {
		return http.StatusNotFound, "ResourceNotFound", "The packet capture target " + target + " was not found."
	}
	loc, _ := props["storageLocation"].(map[string]any)
	storageID, _ := loc["storageId"].(string)
	filePath, _ := loc["filePath"].(string)
	localPath, _ := loc["localPath"].(string)
	if storageID == "" && filePath == "" && localPath == "" {
		return http.StatusBadRequest, "PacketCaptureStorageRequired", "A packet capture's storage location names a storage account (storageId), a file path or a local path."
	}
	if storageID != "" && (!pcStorage.MatchString(storageID) || !a.exists(storageID)) {
		return http.StatusNotFound, "ResourceNotFound", "The storage account " + storageID + " was not found."
	}
	return 0, "", ""
}
