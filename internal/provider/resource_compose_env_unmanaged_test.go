package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// fakeDokploy is the smallest stand-in for the Dokploy API the compose resource needs: it keeps
// one compose as a JSON object and lets the test change it behind Terraform's back, the way CI
// does when it writes IMAGE_TAG before a deployment.
type fakeDokploy struct {
	mu      sync.Mutex
	compose map[string]any
	updates []map[string]any
}

func (f *fakeDokploy) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		var body map[string]any
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &body); err != nil {
					t.Errorf("fake dokploy: invalid JSON body on %s: %v", r.URL.Path, err)
				}
			}
		}

		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "compose.create":
			f.compose = map[string]any{"composeId": "compose-1", "appName": "app-1"}
			for k, v := range body {
				f.compose[k] = v
			}
		case "compose.update":
			f.updates = append(f.updates, body)
			for k, v := range body {
				f.compose[k] = v
			}
		case "compose.delete":
			_ = json.NewEncoder(w).Encode(map[string]any{})
			return
		}
		// compose.one, and the replies to create/update, return the stored compose.
		_ = json.NewEncoder(w).Encode(f.compose)
	})
}

func (f *fakeDokploy) env() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, _ := f.compose["env"].(string)
	return s
}

func (f *fakeDokploy) setEnv(env string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.compose["env"] = env
}

func composeUnmanagedConfig(host, env, unmanaged string) string {
	unmanagedAttr := ""
	if unmanaged != "" {
		unmanagedAttr = fmt.Sprintf("env_unmanaged_keys = %s", unmanaged)
	}
	return fmt.Sprintf(`
provider "dokploy" {
  host    = %q
  api_key = "test"
}

resource "dokploy_compose" "test" {
  environment_id       = "env-1"
  name                 = "app"
  source_type          = "raw"
  compose_file_content = "services: {}"
  env                  = %q
  %s
}
`, host, env, unmanagedAttr)
}

func checkRemoteEnv(f *fakeDokploy, want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if got := f.env(); got != want {
			return fmt.Errorf("env in Dokploy = %q, want %q", got, want)
		}
		return nil
	}
}

// TestComposeEnvUnmanagedKeys runs the full Terraform lifecycle against the fake API: a key
// written outside Terraform survives an update of the env, stays out of the state, and causes
// no diff.
func TestComposeEnvUnmanagedKeys(t *testing.T) {
	fake := &fakeDokploy{}
	server := httptest.NewServer(fake.handler(t))
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: composeUnmanagedConfig(server.URL, "A=1", `["IMAGE_TAG"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("dokploy_compose.test", "env", "A=1"),
					checkRemoteEnv(fake, "A=1"),
				),
			},
			{
				// CI writes the tag, then someone changes a managed variable.
				PreConfig: func() { fake.setEnv("A=1\nIMAGE_TAG=sha-abc1234") },
				Config:    composeUnmanagedConfig(server.URL, "A=2", `["IMAGE_TAG"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("dokploy_compose.test", "env", "A=2"),
					checkRemoteEnv(fake, "A=2\nIMAGE_TAG=sha-abc1234"),
				),
			},
			{
				// Defining an unmanaged key in env is rejected at validation.
				Config:      composeUnmanagedConfig(server.URL, "A=2\nIMAGE_TAG=pinned", `["IMAGE_TAG"]`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Remove IMAGE_TAG from env`),
			},
			{
				// CI deploys a new tag: Terraform must see no change.
				PreConfig: func() { fake.setEnv("A=2\nIMAGE_TAG=sha-def5678") },
				Config:    composeUnmanagedConfig(server.URL, "A=2", `["IMAGE_TAG"]`),
				PlanOnly:  true,
			},
		},
	})
}

// TestComposeEnvWithoutUnmanagedKeys pins the behaviour env_unmanaged_keys exists to avoid: an
// update without it replaces the whole env and drops the key written outside Terraform.
func TestComposeEnvWithoutUnmanagedKeys(t *testing.T) {
	fake := &fakeDokploy{}
	server := httptest.NewServer(fake.handler(t))
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: composeUnmanagedConfig(server.URL, "A=1", "")},
			{
				PreConfig: func() { fake.setEnv("A=1\nIMAGE_TAG=sha-abc1234") },
				Config:    composeUnmanagedConfig(server.URL, "A=2", ""),
				Check:     checkRemoteEnv(fake, "A=2"),
			},
		},
	})
}
