import { FeatureLayout, SectionNavigation } from "./feature-layout"
import { DevelopmentIntegrations, type DevelopmentProps } from "./development-integrations"
import { Subscriptions, type SubscriptionProps } from "./subscriptions"
import { integrationHref, type IntegrationPage } from "./route-params"

const pages = [
  { id: "ai", label: "AI" },
  { id: "development", label: "Development" },
] as const

type Props = DevelopmentProps & {
  subscriptions: SubscriptionProps
  page: IntegrationPage
  select: (page: IntegrationPage) => void
}

export function Integrations({ page, select, subscriptions, ...development }: Props) {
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
      ) : (
        <DevelopmentIntegrations {...development} />
      )}
    </FeatureLayout>
  )
}
