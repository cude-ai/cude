# cude 0.12.0-preview.1 · Organization integrations and development pipelines

**Operator guide · v1.3 · 17 December 2026**

Each organization configures and connects its own integrations. Follow the [per-organization setup](organizations.md#provider-configuration) for additional workspaces. The owner chooses which provider resources to share. A project can use several of those resources together. Machines run development agents using their assigned model profiles.

**Development ends at verified merge and acceptance.** cude has no control or resource API operation for launching external builds, changing infrastructure, merging code or releasing software. Existing provider automation is outside this application.

## Get started

1. Run `cude hub install` with Docker and Compose v2 available. Keep the private dashboard link secret. Open it on the machine hosting the hub.
2. Connect a machine from **Machines → Connect machine**. Verify your AI CLI in the machine details. Assign global agents and configure their model order under **Agents**. A provider connection does not log in an AI CLI.
3. Open **Integrations → Development**. Choose **Connect** for a provider. The hub shows the provider-specific prerequisites, missing variable names and, for OAuth, the exact callback. Registration is a one-time operator step. You may prepare connections before pairing a machine.
4. Save only the configuration for your chosen providers in a private `~/.local/share/cude/hub/hub.env`. Restrict its file permissions. Run `cude hub restart` to pick up configuration changes, then open the new private dashboard link. This restarts the hub when the configuration changes. Native installations read process environment variables directly.
5. Connect in the same browser tab. Complete consent on the provider's domain. Infisical verifies the configured machine identity directly. Authentication alone shares zero resources with agents.
6. For Figma, add a file by link first. Filter by folder, group, owner or account. Select individual resources or all visible results, review the complete selection across groups, then choose **Save access**. Selecting a group captures its current visible members. Later additions require a new decision.
7. Open **Projects → New project** and choose an execution machine. Choose the connected resources relevant to this project and select **Use integrations**. No provider CLI or local scan is required. Keep Cude Runner and the hub on the same release.
8. Review the proposed workflow, select a saved revision, set the project name and goal and approve local setup. Adjust individual step assignments in **Manage team**. Use **Tasks** to plan work, review drafts, request changes or save a local version.

Docker defaults to `http://127.0.0.1:7411` in this preview. Native mode uses `http://127.0.0.1:7341`. Copy the callback from the instance you intend to use. For a registered HTTPS origin, set `CUDE_PUBLIC_URL` to the origin without a path. Configure a trusted reverse proxy separately and open the dashboard on that same origin. Use the exact callback shown by cude. Some registrations require HTTPS or a provider-specific loopback configuration. Never include a dashboard fragment or private key in a callback. Keep callback query parameters out of access logs.

## Connection setup by provider

### GitHub

Create a [GitHub App](https://github.com/settings/apps) with read-only repository Metadata permission. For merge verification, also grant read-only Pull requests permission. For repository tasks, add read-only Contents and approve the permission change for the installation. See [branches](https://docs.github.com/en/rest/branches/branches), [trees](https://docs.github.com/en/rest/git/trees) and [blobs](https://docs.github.com/en/rest/git/blobs). Leave unrelated permissions off. Disable webhooks for this integration. Configure the user authorization callback at `/oauth/github/callback` and install the app on selected repositories. The organization's owner may need to approve installation.

Configure `CUDE_GITHUB_CLIENT_ID` and `CUDE_GITHUB_CLIENT_SECRET`. Use the client ID from the app registration. cude uses a user authorization code with S256 PKCE and requests `offline_access` for renewable access. It lists installations and repositories available to both the user and that installation. The owner picker can include individual accounts as well as organizations. No classic `repo` scope, installation private key or Actions permission is needed.

[User authorization](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app) · [Installation repositories](https://docs.github.com/en/rest/apps/installations) · [Token renewal](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens)

### GitLab.com

Register a non-confidential OAuth application. Add `/oauth/gitlab/callback` and select `read_api`. Set `CUDE_GITLAB_CLIENT_ID` to its application ID. This client uses authorization code with S256 PKCE and no client secret. The read grant can cover more resources than the owner selects. cude lists member projects and groups them by namespace path, preserving nested subgroups. Repository tasks use the [branch](https://docs.gitlab.com/api/branches/) and [repository file](https://docs.gitlab.com/api/repository_files/) endpoints. Self-managed GitLab hosts are outside this connector.

[Applications and scopes](https://docs.gitlab.com/integration/oauth_provider/) · [PKCE flow](https://docs.gitlab.com/api/oauth2/) · [Project listing](https://docs.gitlab.com/api/projects/)

### Azure DevOps Services

Register a single-tenant Microsoft Entra web application. Use `/oauth/azure/callback`. Configure Azure DevOps delegated access for project listing. Use a dedicated registration and an account with limited project visibility. Review the actual consent carefully. The Azure DevOps project list documents `vso.project`. The hub requests the app's configured permissions through `499b84ac-1321-427f-aa17-267ca6975798/.default` plus `offline_access`. A broad delegated grant can exceed cude's use of the API.

Configure `CUDE_AZURE_TENANT_ID` with the directory GUID, `CUDE_AZURE_CLIENT_ID` with the application ID and `CUDE_AZURE_CLIENT_SECRET` with its secret value. Enter the organization name in cude before signing in. For `https://dev.azure.com/northwind` enter `northwind`. Only projects from that organization are listed.

[Entra authorization for Azure DevOps](https://learn.microsoft.com/en-us/azure/devops/integrate/get-started/authentication/entra-oauth?view=azure-devops) · [List projects](https://learn.microsoft.com/en-us/rest/api/azure/devops/core/projects/list?view=azure-devops-rest-7.1)

### Cloudflare

Create a server-side OAuth client in the Cloudflare dashboard using `client_secret_post`. Register `/oauth/cloudflare/callback`. Select the read permission for listing zones. Configure `CUDE_CLOUDFLARE_CLIENT_ID`, `CUDE_CLOUDFLARE_CLIENT_SECRET` and `CUDE_CLOUDFLARE_SCOPES`. Use the exact supported scope identifier from Cloudflare's OAuth scope list for Zone Read. A display label may differ from the scope ID. Avoid edit permissions. cude lists zones by account with the account identifier to distinguish duplicate names.

[Client registration and scope identifiers](https://developers.cloudflare.com/fundamentals/oauth/create-an-oauth-client/) · [OAuth endpoints](https://developers.cloudflare.com/fundamentals/oauth/integrate-with-cloudflare/) · [Zone list](https://developers.cloudflare.com/api/zones/methods/list/)

### Figma

1. Open **Integrations → Development → Figma → Connect**. Copy the full callback URL from this instance. Its path is `/oauth/figma/callback`. For example, an HTTPS hub at `https://hub.example.com` uses `https://hub.example.com/oauth/figma/callback`.
2. Register an app in [Figma](https://www.figma.com/developers/apps). Add that exact redirect URL and enable only `file_metadata:read`. Follow Figma's availability and publishing rules for the intended accounts. The hub uses the authorization code flow with S256 PKCE. It exchanges and renews tokens server-side.
3. Set `CUDE_FIGMA_CLIENT_ID` and `CUDE_FIGMA_CLIENT_SECRET` in the hub's private `hub.env`. Run `cude hub restart` and sign in from the dashboard. Do not copy client secrets or tokens into the dashboard or a runner.
4. Choose **Manage** and paste an HTTPS Figma file link. Select **Add file**. A link to a frame identifies its parent file. The browser sends the file key to the hub and discards URL parameters. The hub requests metadata from Figma, stores the key with encrypted integration data and assigns a random local identifier.
5. Check the names and folders, then choose **Review access → Save access**. Adding a file preselects it in the draft. Only saved choices can reach agents. Linked projects use their chosen subset. File and folder names can reach model providers. The connector does not send the original Figma key, link, thumbnails or editor details to runners. It never requests layers, comments, images or write access.
6. Use **Refresh** to check for changes. A failed refresh or a snapshot older than 24 hours pauses access. A renamed or moved file requires a new selection. If a link becomes inaccessible, remove it and refresh the remaining files. **Remove** forgets the local file and its grant. It leaves the original in Figma. Re-adding the same file creates a new local identifier. Reconnecting starts with an empty list.

This preview accepts up to ten linked files per connection. Each file requires a separate synchronous metadata lookup. Folder filters group results already added to cude. Public OAuth apps cannot use Figma's `folders:read` listing endpoints.

[OAuth configuration](https://developers.figma.com/docs/rest-api/oauth-apps/) · [File metadata](https://developers.figma.com/docs/rest-api/file-endpoints/) · [Folder availability](https://developers.figma.com/docs/rest-api/folders-endpoints/)

### Infisical Cloud

Create a machine identity, enable Universal Auth and give it metadata visibility only in the desired projects. Select `us` or `eu` using `CUDE_INFISICAL_REGION`. The default is `us`. Configure `CUDE_INFISICAL_CLIENT_ID` and `CUDE_INFISICAL_CLIENT_SECRET`. Choose **Verify machine identity**. This flow has no browser redirect. The hub authenticates the identity, lists projects and keeps project IDs, names and organization identifiers. It never requests secret values.

[Universal Auth](https://infisical.com/docs/documentation/platform/identities/universal-auth) · [List projects](https://infisical.com/docs/api-reference/endpoints/projects/list-projects)

## Development workflows

Use **Workflows** to choose a template or create an ordered list of analysis, drafting and review steps. Each step has its own output, assigned agent and priority condition. Every workflow includes an unconditional draft. A human accepts task suggestions, requests changes and decides whether to save the resulting module or patch locally.

Projects retain a workflow revision until an operator selects **Apply workflow**. Global agent specs, assignments and per-machine model order remain separate. The runner can switch on a recognized quota error and resume incomplete work. The task detail shows agent names, spec revisions and model output. Each runner processes one job at a time. Figma files contribute design metadata. They do not increase repository counts or trigger an infrastructure recommendation.

## Data handling and operational limits

- Provider access tokens and refresh tokens stay on the hub. An encrypted AES-GCM file and its separate random key file live on the **same private volume**. Treat volume access and backups as sensitive. The key protects a copied ciphertext file alone. It does not protect against a compromised host. Client registration secrets remain in the hub environment. Avoid printing Compose configuration or sharing diagnostic dumps.
- cude checks a short-lived state, a browser-bound HttpOnly cookie and a code verifier on OAuth callbacks. It rejects replay and configuration changes during consent. The client follows no provider redirects during server-side API requests. Resource requests use GET. The only provider POST requests are authentication exchanges. One connection per product is supported.
- The owner can inspect discovered metadata before sharing it. By default, agents receive selected metadata, including provider, resource key, group and name. These fields can reach the configured model providers. Connected projects keep a subset of organization references. Other projects can receive the current organization selection. Any member can explicitly select GitHub or GitLab source files for a [repository task](operator.md#repository-workspaces). These files can reach the assigned models and fallbacks. Review existing access before upgrading. No secret retrieval or provider writes are supported.
- The inventory is a snapshot. Refresh it in **Manage**. The hub excludes stale connections after 24 hours or a failed refresh. It renews expiring credentials on refresh when supported. Renamed or missing resources lose selection. A fresh sign-in resets the selection. Disconnect removes credentials from cude. Revoke independent provider-side grants in the provider console. To retire an Infisical identity, also remove its configuration from the hub.
- Previously delivered names and source excerpts may remain in project evidence, prompts or past drafts. Disconnecting cannot recall information already delivered. An access change invalidates pending metadata-bearing commands before the next runner poll. Submit the task again if the machine has not received it yet.
- Figma accepts ten files. Each other provider supports up to 100 selected resources. Paginated listings have a ten-page cap and a request-time budget. A partial response is labeled. Refresh does not preserve missing items. The CLI's optional **Explore locally** path still supports its own read-only local probes. **Ready to Use** provisions a local starter.
- This is a developer preview for a single trusted owner and trusted machines. Use separate installations if different teams require independent host administration. No live provider account, customer data or production credentials are included.

## Verification

The provider tests use synthetic responses for all six development products, including callback rejection, read-only request handling, encrypted persistence and selection checks. The Figma tests also cover input validation, expiry, refresh, renaming, removal and new resource identities. Real consent screens, external tenants and live account policy enforcement require a separately registered application and remain unverified.
