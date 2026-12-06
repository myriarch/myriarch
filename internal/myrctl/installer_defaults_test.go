// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package myrctl_test

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The installers send deployment.environment.name as a host attribute. Its default must be a value that the base blueprints of
// the GitOps template and of the quickstart accept (parameter `environment`, fromAttribute, with an enum): a host that was
// installed with the defaults has to get a configuration.
func installerEnvironmentDefaults(t *testing.T) (linux, windows string) {
	t.Helper()
	sh, err := os.ReadFile("../../deploy/scripts/install-linux.sh")
	require.NoError(t, err)
	m := regexp.MustCompile(`(?m)^ENVIRONMENT="([^"]*)"$`).FindSubmatch(sh)
	require.NotNil(t, m, "default of ENVIRONMENT in install-linux.sh")
	ps, err := os.ReadFile("../../deploy/scripts/install-windows.ps1")
	require.NoError(t, err)
	m2 := regexp.MustCompile(`(?m)^\s*\[string\]\$Environment = '([^']*)',$`).FindSubmatch(ps)
	require.NotNil(t, m2, "default of $Environment in install-windows.ps1")
	return string(m[1]), string(m2[1])
}

func TestInstallerEnvironmentDefaultsAgree(t *testing.T) {
	linux, windows := installerEnvironmentDefaults(t)
	assert.NotEmpty(t, linux)
	assert.Equal(t, linux, windows)
}

func TestHostFleetsRenderWithTheInstallerDefaults(t *testing.T) {
	env, _ := installerEnvironmentDefaults(t)
	// site.type datacenter is the start value of the "Add host" dialog; both repositories select it for hosts
	for _, dir := range []string{quickstartDir, "../../gitops-template/config"} {
		for _, osType := range []string{"linux", "windows"} {
			t.Run(dir+"/"+osType, func(t *testing.T) {
				code, out, errs := quickstartRun(t, "render", "--dir", dir,
					"--attr", "os.type="+osType, "--attr", "site.type=datacenter", "--attr", "site.id=first-host-01",
					"--attr", "host.name=first-host-01.example.com", "--attr", "deployment.environment.name="+env,
					"--output", "json")
				require.Equal(t, 0, code, out+errs)
				var got struct {
					Fleet  string `json:"fleet"`
					Config string `json:"config"`
					Issues []struct {
						Severity string `json:"severity"`
						Code     string `json:"code"`
						Message  string `json:"message"`
					} `json:"issues"`
				}
				require.NoError(t, json.Unmarshal([]byte(out), &got))
				assert.Equal(t, osType+"-hosts", got.Fleet)
				assert.NotEmpty(t, got.Config)
				for _, is := range got.Issues {
					assert.NotEqual(t, "error", is.Severity, "%s: %s", is.Code, is.Message)
				}
			})
		}
	}
}
