package resources_test

import (
	"fmt"
	"testing"

	tfmock "github.com/fivetran/terraform-provider-fivetran/fivetran/tests/mock"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// secrets_list[].value is declared as an array, as the metadata API returns it.
const connectorSdkMetadataResponse = `{
	"id": "connector_sdk",
	"name": "Connector SDK",
	"config": {
		"type": "object",
		"properties": {
			"python_version": {"type": "string"},
			"secrets_list": {
				"type": "array",
				"items": {
					"type": "object",
					"properties": {
						"key": {"type": "string"},
						"value": {"type": "array", "items": {"type": "string", "format": "password"}}
					}
				}
			}
		}
	},
	"auth": {"type": "object", "properties": {}}
}`

// A string in secrets_list[].value is accepted for connector_sdk, sent to the API as a string and,
// when set in config_secrets, never stored in state.
func TestConnectionV2ConnectorSdkSecretsListMock(t *testing.T) {
	for _, attribute := range []string{"config", "config_secrets"} {
		t.Run(attribute, func(t *testing.T) {
			m := &configSecretsMock{service: "connector_sdk", metadataResponse: connectorSdkMetadataResponse}
			config := func(secret string, version int) string {
				secretsList := func(value string) string {
					return fmt.Sprintf(`secrets_list = [{ key = "api_key", value = %s }]`, value)
				}
				fields, secrets := secretsList(fmt.Sprintf("%q", secret)), ""
				if attribute == "config_secrets" {
					fields = ""
					secrets = fmt.Sprintf(`
  config_secrets = { %s }
  config_secrets_version = %d`, secretsList("ephemeral.testsecret_value.key.secret"), version)
				}
				return fmt.Sprintf(`
ephemeral "testsecret_value" "key" {
  value = %q
}

resource "fivetran_connection_v2" "test" {
  provider = fivetran-provider
  service = "connector_sdk"
  group_id = "group_id"
  destination_schema_names = "FIVETRAN_NAMING"
  config = {
    python_version = "3.11"
    %s
  }%s
}`, secret, fields, secrets)
			}
			checkSent := func(bodies *[]map[string]interface{}, want string) resource.TestCheckFunc {
				return func(s *terraform.State) error {
					tfmock.AssertEqual(t, len(*bodies), 1)
					sent := (*bodies)[0]["config"].(map[string]interface{})["secrets_list"].([]interface{})
					tfmock.AssertEqual(t, sent[0].(map[string]interface{})["value"], want)
					return nil
				}
			}
			checks := func(sent resource.TestCheckFunc, secret string) resource.TestCheckFunc {
				if attribute == "config" {
					return sent
				}
				return resource.ComposeAggregateTestCheckFunc(sent, checkSecretNotInState(secret))
			}

			resource.Test(t, resource.TestCase{
				TerraformVersionChecks:   configSecretsVersionChecks,
				PreCheck:                 func() { m.setup(t) },
				ProtoV6ProviderFactories: tfmock.ProtoV6ProviderFactoriesWithEphemeralSecret,
				Steps: []resource.TestStep{
					{Config: config("first-key", 1), Check: checks(checkSent(&m.postBodies, "first-key"), "first-key")},
					{Config: config("first-key", 1), PlanOnly: true},
					{Config: config("second-key", 2), Check: checks(checkSent(&m.patchBodies, "second-key"), "second-key")},
				},
			})
		})
	}
}
