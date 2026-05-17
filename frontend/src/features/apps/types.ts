export type Provider = "apple" | "google";

export interface App {
  slug:       string;
  name:       string;
  provider:   Provider;
  externalId: string;
}

export interface CreateAppInput {
  name:       string;
  externalId: string;
  provider:   Provider;
}

export interface ListAppsResponse {
  apps: App[];
}
