// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package updater

// isWinsockReset is always false outside Windows: there a reset or aborted connection is the errno that the generic check names.
func isWinsockReset(error) bool { return false }
