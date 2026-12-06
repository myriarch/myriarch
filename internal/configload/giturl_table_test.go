// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package configload

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestGitURLTable runs the table that the web UI uses for the dialog "Connect a repository"
// (web/src/pages/gitops/testdata/git-urls.json) against checkProductionGitURL. The dialog accepts only https URLs without
// credentials; "serverAccepts" marks the ssh forms that the server takes and the dialog does not offer. A change of the Go rule
// that the table does not follow fails here.
func TestGitURLTable(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "pages", "gitops", "testdata", "git-urls.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table []struct {
		URL           string `json:"url"`
		OK            bool   `json:"ok"`
		ServerAccepts bool   `json:"serverAccepts"`
	}
	if err := json.Unmarshal(b, &table); err != nil {
		t.Fatal(err)
	}
	if len(table) == 0 {
		t.Fatal("the table is empty")
	}
	for _, c := range table {
		want := c.OK || c.ServerAccepts
		if got := checkProductionGitURL(c.URL) == ""; got != want {
			t.Errorf("%q: the server accepts it = %v, the table says %v", c.URL, got, want)
		}
	}
}
