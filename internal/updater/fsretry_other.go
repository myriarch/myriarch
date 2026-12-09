// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package updater

// isTransientLockError is always false outside Windows: a failed rename or
// removal is reported at once, as before.
func isTransientLockError(error) bool { return false }
