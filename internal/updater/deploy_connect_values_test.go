// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/myriarch/myriarch/internal/configload"
)

// The dialog "Connect a repository" of the web UI generates Helm values and a block of myriarchd.yaml. The vitest cases pin the
// output to the golden files in web/src/pages/gitops/testdata; these tests check that the same files are accepted by the
// values schema of the chart and by the loader of the server, so that the dialog cannot hand out a configuration that the
// product refuses.

const connectGoldenDir = "web/src/pages/gitops/testdata/"

var connectScenarios = []string{"github", "gitlab"}

func TestConnectHelmValuesMatchTheSchema(t *testing.T) {
	schema := loadChartSchema(t)
	for _, name := range connectScenarios {
		t.Run(name, func(t *testing.T) {
			values := yamlValues(t, repoFile(t, connectGoldenDir+name+".values.yaml"))
			assert.Empty(t, validateChartValues(t, schema, values))
			gitops := values["config"].(map[string]any)["gitops"].(map[string]any)
			assert.Equal(t, true, gitops["enabled"])
			assert.Equal(t, "/etc/myriarchd/secrets/git-token", gitops["auth"].(map[string]any)["tokenFile"])
		})
	}
}

// TestConnectServerBlockFitsTheComposeFile puts the generated block in place of the gitops block of the production file and loads
// the result in production mode without reading the secret files.
func TestConnectServerBlockFitsTheComposeFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Compose files configure a Linux container; Windows does not treat their /etc paths as absolute")
	}
	for _, name := range connectScenarios {
		t.Run(name, func(t *testing.T) {
			var file map[string]any
			require.NoError(t, yaml.Unmarshal(readDeploy(t, "compose/production/myriarchd.yaml"), &file))
			var block map[string]any
			require.NoError(t, yaml.Unmarshal(repoFile(t, connectGoldenDir+name+".myriarchd.yaml"), &block))
			require.Contains(t, block, "gitops")
			file["gitops"] = block["gitops"]
			out, err := yaml.Marshal(file)
			require.NoError(t, err)
			path := filepath.Join(t.TempDir(), "myriarchd.yaml")
			require.NoError(t, os.WriteFile(path, out, 0o600))

			cfg, _, err := configload.LoadWithOptions(path, configload.Options{SkipFiles: true})
			require.NoError(t, err)
			assert.True(t, cfg.GitOps.Enabled)
			assert.Equal(t, "/etc/myriarchd/secrets/git-token", cfg.GitOps.Auth.TokenFile)
			assert.NotEmpty(t, cfg.GitOps.RepoURL)
		})
	}
}
