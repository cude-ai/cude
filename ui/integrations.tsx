import { ProviderAccounts, type AccountProps } from "./provider-accounts"
import { FeatureLayout, SectionNavigation } from "./feature-layout"
import { DevelopmentIntegrations, type DevelopmentProps } from "./development-integrations"
import { Subscriptions, type SubscriptionProps } from "./subscriptions"
import { integrationHref, type IntegrationPage } from "./route-params"

const pages = [
  { id: "ai", label: "AI" },
  { id: "subscriptions", label: "Subscriptions" },
  { id: "models", label: "Model access" },
  { id: "development", label: "Development" },
] as const

type Props = DevelopmentProps & {
  subscriptions: SubscriptionProps
  account: AccountProps
  page: IntegrationPage
  select: (page: IntegrationPage) => void
}

export function Integrations({ page, select, subscriptions, account, ...development }: Props) {
  return (
    <FeatureLayout
      id="integration-content"
      label="Integration pages"
      navigation={
        <SectionNavigation
          label="Integration pages"
          controls="integration-content"
          items={pages}
          current={page}
          select={select}
          href={integrationHref}
        />
      }
    >
      {page === "ai" ? (
        <Subscriptions {...subscriptions} />
      ) : page === "subscriptions" || page === "models" ? (
        <ProviderAccounts
          key={page}
          {...account}
          page={page}
          machines={subscriptions.machines}
          locked={subscriptions.locked}
        />
      ) : (
        <DevelopmentIntegrations {...development} />
      )}
    </FeatureLayout>
  )
}
