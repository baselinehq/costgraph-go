# CostGraph Go management SDK

Use this Go module to manage tenants, FOCUS push and pull connections, AWS role connections, Google Cloud impersonation connections, and AI gateway connections through the CostGraph API. It also reads API-key identity, integration metadata, and the FOCUS billing-provider catalog.

This SDK covers selected management APIs, not the whole CostGraph API. Tenant administration, cloud settings, and full AI gateway readback require the accompanying backend Terraform management changes. Existing hosted or self-hosted deployments may not contain those changes yet.

## Configure the client

Pass the CostGraph API deployment URL and API key explicitly. The SDK does not load environment variables or saved CLI credentials and has no hosted default or fallback.

The URL is the deployment root, such as `https://api.costgraph.ai`, or a reverse-proxy prefix, such as `https://costgraph.example.com/backend`. Do not append `/api/v1`. Every SDK operation appends its API path under the supplied prefix. The URL must not contain user credentials, a query, or a fragment.

```go
client, err := costgraph.New(os.Getenv("COSTGRAPH_API_URL"), os.Getenv("COSTGRAPH_API_KEY"))
if err != nil {
    return err
}

identity, err := client.CurrentIdentity(ctx)
```

Import the package with `github.com/baselinehq/costgraph-go`. The client uses `X-API-Key`, a 30-second request timeout, and standard certificate verification. HTTP is supported for local test deployments. Supply a configured HTTP client with `costgraph.WithHTTPClient` when needed. The SDK copies that client and disables redirects so credentials do not follow a redirect to another endpoint.

The same client constructor supports self-hosted API roots and reverse proxies.

```go
selfHosted, err := costgraph.New("https://costgraph.internal.example.com", apiKey)
proxied, err := costgraph.New("https://platform.example.com/costgraph", apiKey)
```

Those clients call `/api/v1/...` and `/costgraph/api/v1/...` respectively. Use the API host rather than the dashboard host.

API keys are anchored to a tenant, and connection listing uses that tenant. Creating a push connection can omit `TenantID` to use the key's tenant. An organization owner can explicitly grant `organization:manage` for supported management operations in other tenants of the same organization. This does not turn normal tenant data queries into organization-wide queries. Identity organization fields are optional pointers because the API can omit them.

## Manage a push connection

The following calls create a billing account connection and read it back by its internal UUID.

```go
connection, err := client.CreatePushConnection(ctx, costgraph.CreatePushConnectionRequest{
    Provider:          "aws",
    ProviderAccountID: "billing-account-123",
    DisplayName:       "Production billing",
})
if err != nil {
    return err
}

connection, err = client.GetConnection(ctx, connection.ID)
```

`connection.ID` is the internal UUID used for lookup, rename, and deletion. `connection.ConnectionID` is the public `fpc_` identifier used when sending billing records. The SDK does not ingest those records in this initial slice.

Use `RenameConnection(ctx, id, name)` to update the display name. Provider, billing-account ID, and tenant changes are not update operations in this SDK. `DeleteConnection(ctx, id)` disconnects the integration and stops collection through that connection. It is a destructive action.

`ListIntegrationProviders` reads the FOCUS billing-provider catalog. It does not list every kind of CostGraph integration or establish that each provider has a supported managed Terraform resource.

## Connect a pull connection

A pull connection is a provider whose billing data CostGraph reads on a schedule, rather than one you send records to. The API verifies the credentials by reading a day of billing data before it stores them, so a successful call means the settings work.

```go
connected, err := client.ConnectFocusPullIntegration(ctx, costgraph.FocusPullConnectRequest{
    Provider: "stackit",
    TenantId: tenantID,
    Env: map[string]string{
        "STACKIT_SERVICE_ACCOUNT_KEY":  keyJSON,
        "STACKIT_CUSTOMER_ACCOUNT_ID":  customerID,
    },
})
if err != nil {
    return err
}
```

`Env` carries the provider's settings under the names `ListIntegrationProviders` reports for that provider. The API rejects keys the provider does not declare, so read the catalog rather than guessing. `ProviderAccountID` is optional: the API derives the billing account from the credentials and answers 400 when it cannot. `SubAccountID` narrows the connection to one project, account, or subscription inside the billing account.

The response carries `ConnectionID`, the public `fpc_` identifier, and the provider slug. It does not carry the internal UUID, so call `ListConnections` and match on `ConnectionID` when you need one for `GetConnection`, `RenameConnection`, or `DeleteConnection`.

Pull connections have no settings update operation. Changing `Env`, `Provider`, `ProviderAccountID`, or `SubAccountID` means deleting the connection and creating another. Only the display name renames in place.

## Manage organization tenants

`ListTenants`, `GetTenant`, `CreateTenant`, `UpdateTenant`, and `DeleteTenant` take the organization UUID explicitly. The API key must include `organization:manage`, and the account that owns the key must remain an active organization owner. Existing keys do not gain this capability automatically. Read `CurrentIdentity` to identify the organization and granted permission scopes.

Tenant creation and updates accept a name. Names are trimmed by the API. The response includes the tenant and organization identity and its active state. Listing returns the complete active-tenant list without pagination. Deleting the default tenant or the tenant that owns the active API key is refused. These methods do not manage members, roles, or API keys.

## Manage cloud connections

`ConnectAWSIntegration` accepts an AWS role ARN and the FOCUS export's billing account, region, bucket, and prefix. `ConnectGoogleCloudIntegration` accepts a billing account and Google Cloud impersonation target and query project. Their corresponding Get and Update settings methods operate on the connection UUID. Connection creation returns both UUID and public ingestion ID.

This SDK does not accept AWS access keys or Google Cloud service-account key JSON. Cloud operations require an organization owner with the explicit `organization:manage` scope. CostGraph verifies billing-export access before creating or updating a connection. Existing AWS automation settings are preserved by the supported updates.

Update request fields are pointers. A nil field preserves its value; a non-nil pointer sends the supplied value, including `false`. A pointer to an empty AWS prefix clears the prefix. Required role, project, and target settings cannot be cleared. The same distinction applies to fields inside the optional role and impersonation update objects.

## Manage AI gateways

`CreateAIGatewayConnection` creates a gateway account using its tenant, gateway kind, and account identifier. The request can set model mappings, a cluster or host instance, and scrape overrides. `GetAIGatewaySettings` returns the saved collection and pricing settings. `UpdateAIGatewayConnection` changes these settings; use `RenameConnection` for its display name and `DeleteConnection` to disconnect it.

Gateway update maps are pointers so omission preserves the saved map. Point to an empty map to clear it. Empty cluster or instance strings detach that scope, and a zero scrape port clears the override. Nullable scrape values returned by the API mean the gateway registry defaults apply. Advanced attribution rules and custom metric bindings are outside this SDK slice and are preserved by its updates.

`SearchCatalogModels(ctx, query)` returns up to twenty models whose keys, display names, or aliases match the query. Use the returned `Key` as a model-map target. A matching alias is a search term rather than the canonical key persisted by CostGraph.

## Handle API errors

HTTP failures return `*costgraph.APIError`, with `StatusCode` and `Operation`. Its string contains only a safe operation name and HTTP status. It does not include arbitrary server messages, response bodies, credentials, or request URLs. Inspect the status with `errors.As`. A 404 establishes absence; authentication, permission, network, and server failures do not.

Cancellation remains detectable with `errors.Is(err, context.Canceled)`. Mutation methods accept successful JSON envelopes and `204 No Content`. The SDK does not retry writes automatically.

## Build and generate

Go 1.26 or later is required. The public API contract is reviewed and committed at `api/management.openapi.json`. It describes the subset exposed here, including API-key authentication and typed response envelopes. Generated HTTP and model code lives under `internal/api`; the public facade owns configuration and safe error handling.

```sh
make build
make lint
make check-generated
```

Run `make generate` after an intentional contract change. It uses oapi-codegen v2.9.0. Ordinary builds do not download a live API schema or regenerate files.

Build, vet, and generated-diff checks establish local compilation and reproducibility. Real resource lifecycle verification belongs to the Terraform provider acceptance scenario against an isolated CostGraph backend. Cloud account acceptance requires separately configured AWS and Google Cloud test accounts; it must not be reported as passed from compilation or mocked discovery alone.

## License

This project uses the [MIT License](LICENSE).
